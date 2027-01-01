package prompt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

const (
	// thaiSpeechCharsPerSecond matches web/src/features/prompt_studio/lint/promptLint.ts.
	thaiSpeechCharsPerSecond = 11.0
	minShotSeconds           = 2.0
	maxTotalSeconds          = 45.0
	maxPromptChars           = 25000
)

var (
	imageTagRe = regexp.MustCompile(`(?i)@Image(\d+)`)
	videoTagRe = regexp.MustCompile(`(?i)@Video(\d+)`)
	audioTagRe = regexp.MustCompile(`(?i)@Audio(\d+)`)
)

// SanitizePlan performs Backend Layer 1 auto-healing on a v2.0 plan before
// assembling the HappyWan videoPrompt and saving to D1:
//  1. Enforces voiceMode=="none" (clears dialogue & line beats, drops @AudioN).
//  2. Clamps out-of-range @ImageN/@VideoN tags across mappings, characters,
//     inventory, shots, and beats.
//  3. Keeps @Video1..M and @Audio1..K mappings aligned with attached clips.
//  4. Syncs Character / Dialogue summaries from Characters / Beats.
//  5. Expands shot durations when Thai dialogue exceeds ~11 chars/sec, heals
//     timestamp gaps/overlaps into a contiguous timeline from 0.0s, scales down
//     proportionally if total exceeds 45s, and updates TargetDurationSec.
//
// Reference quota (1–49 product + 0–1 character = 50) is intentionally NOT
// checked here because /create and Higgsfield R2V already enforce it.
func SanitizePlan(p *domain.VideoPromptPlan) {
	if p == nil {
		return
	}
	vm := domain.NormalizeVoiceMode(p.VoiceMode)
	allSilent := domain.IsNoSpeech(p.ClipAudio) || (!domain.HasCastOrClipAudio(p.Cast, p.ClipAudio) && vm == domain.VoiceModeNone)
	if allSilent {
		enforceNoSpeech(p)
	}
	if strings.TrimSpace(p.Character) == "" {
		switch {
		case len(p.Characters) > 0:
			p.Character = summarizeCharacters(p.Characters)
		case len(p.Cast) > 0:
			p.Character = summarizeCast(p.Cast)
		case p.Stage == domain.PromptStageStoryboard:
			p.Character = "เน้นสินค้า / มือสาธิต (ไม่มีพิธีกรในจอ)"
		default:
			p.Character = "Product-focused / hands-only (no on-screen presenter)"
		}
	}
	if len(p.Cast) > 0 && len(p.Characters) > 0 {
		backfillCharacterRefsFromCast(p)
	}
	syncDialogueFromBeats(p)
	if p.ReferenceCount > 0 {
		sanitizeImageTags(p)
		populateDefaultImageMappings(p)
	}
	sanitizeVideoMappings(p)
	sanitizeAudioMappings(p)
	if len(p.Shots) > 0 {
		sanitizeShotDurations(p)
	}
}

func enforceNoSpeech(p *domain.VideoPromptPlan) {
	for i := range p.Shots {
		p.Shots[i].Dialogue = ""
		if len(p.Shots[i].Beats) > 0 {
			kept := make([]domain.ShotBeat, 0, len(p.Shots[i].Beats))
			for _, b := range p.Shots[i].Beats {
				if strings.EqualFold(strings.TrimSpace(b.Type), "line") {
					continue
				}
				kept = append(kept, b)
			}
			p.Shots[i].Beats = kept
		}
	}
	if strings.TrimSpace(p.VoiceDirection) == "" {
		if p.Stage == domain.PromptStageStoryboard {
			p.VoiceDirection = "ไม่มีเสียงคนพูด — เน้นเสียงประกอบจริง {SFX}, เสียงบรรยากาศ และดนตรีประกอบ"
		} else {
			p.VoiceDirection = "Strictly no human speech, voice-over, or narration — realistic {SFX}, ambience, and optional BGM only."
		}
	}
}

func summarizeCharacters(chars []domain.CharacterVoiceSpec) string {
	parts := make([]string, 0, len(chars))
	for _, c := range chars {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = strings.TrimSpace(c.Role)
		}
		desc := strings.TrimSpace(c.Appearance)
		if desc == "" {
			if c.OnScreen {
				desc = "on-screen character"
			} else {
				desc = "off-screen voice"
			}
		}
		if name != "" {
			parts = append(parts, name+": "+desc)
		} else {
			parts = append(parts, desc)
		}
	}
	return strings.Join(parts, " | ")
}

func summarizeCast(cast []domain.CastMemberSpec) string {
	parts := make([]string, 0, len(cast))
	for i, c := range cast {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = fmt.Sprintf("Character %d", i+1)
		}
		vs := strings.ToLower(strings.TrimSpace(c.VisualSource))
		if vs == "" {
			vs = domain.VisualSourceAI
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", name, vs))
	}
	return strings.Join(parts, " | ")
}

func backfillCharacterRefsFromCast(p *domain.VideoPromptPlan) {
	noSpeech := domain.IsNoSpeech(p.ClipAudio)
	castImgCount := domain.CountCastImageRefs(p.Cast)
	sceneImgCount := 0
	if strings.TrimSpace(p.SceneImageURL) != "" {
		sceneImgCount = 1
	}
	canAssignImages := p.ReferenceCount > 0 && !p.CompiledWithStoryboardGrid
	productCount := p.ReferenceCount - castImgCount - sceneImgCount
	if productCount < 0 {
		productCount = 0
	}

	// Build deterministic @ImageN / @AudioN maps matching orderedAudioRefs & cast order.
	castImgRefs := map[int]string{}
	if canAssignImages {
		nextImg := productCount + 1
		for i, c := range p.Cast {
			if strings.ToLower(strings.TrimSpace(c.VisualSource)) == domain.VisualSourceOffscreen {
				continue
			}
			if strings.TrimSpace(c.ImageURL) == "" {
				continue
			}
			castImgRefs[i] = fmt.Sprintf("@Image%d", nextImg)
			nextImg++
		}
	}

	castAudRefs := map[int]string{}
	narratorAudRef := ""
	if !noSpeech {
		nextAud := 1
		for i, c := range p.Cast {
			vs := strings.ToLower(strings.TrimSpace(c.VoiceSource))
			if vs == domain.VoiceSourceAI || strings.TrimSpace(c.AudioURL) == "" {
				continue
			}
			castAudRefs[i] = fmt.Sprintf("@Audio%d", nextAud)
			nextAud++
		}
		if p.ClipAudio != nil && p.ClipAudio.Narrator.Enabled {
			ns := strings.ToLower(strings.TrimSpace(p.ClipAudio.Narrator.Source))
			if ns != domain.VoiceSourceAI && strings.TrimSpace(p.ClipAudio.Narrator.AudioURL) != "" {
				narratorAudRef = fmt.Sprintf("@Audio%d", nextAud)
			}
		}
	}

	// Match characters to cast by normalized name first, else by index when aligned.
	castByName := map[string]int{}
	for i, c := range p.Cast {
		if key := strings.ToLower(strings.TrimSpace(c.Name)); key != "" {
			if _, exists := castByName[key]; !exists {
				castByName[key] = i
			}
		}
	}

	for i := range p.Characters {
		ch := &p.Characters[i]
		lowerName := strings.ToLower(strings.TrimSpace(ch.Name))
		if narratorAudRef != "" && !ch.OnScreen && strings.TrimSpace(ch.AudioRef) == "" &&
			(strings.Contains(lowerName, "ผู้บรรยาย") || strings.Contains(lowerName, "narrator")) {
			ch.AudioRef = narratorAudRef
		}

		castIdx := -1
		if lowerName != "" {
			if idx, ok := castByName[lowerName]; ok {
				castIdx = idx
			}
		}
		if castIdx == -1 && len(p.Characters) == len(p.Cast) {
			castIsOnScreen := strings.ToLower(strings.TrimSpace(p.Cast[i].VisualSource)) != domain.VisualSourceOffscreen
			if ch.OnScreen == castIsOnScreen {
				castIdx = i
			}
		}
		if castIdx == -1 {
			continue
		}

		if strings.TrimSpace(ch.ImageRef) == "" && ch.OnScreen {
			if ref, ok := castImgRefs[castIdx]; ok {
				ch.ImageRef = ref
			}
		}
		if strings.TrimSpace(ch.AudioRef) == "" && !noSpeech {
			if ref, ok := castAudRefs[castIdx]; ok {
				ch.AudioRef = ref
			}
		}
	}
}

func populateDefaultImageMappings(p *domain.VideoPromptPlan) {
	if p.ReferenceCount <= 0 || p.CompiledWithStoryboardGrid {
		return
	}
	castImgCount := domain.CountCastImageRefs(p.Cast)
	sceneImgCount := 0
	hasScene := strings.TrimSpace(p.SceneImageURL) != ""
	if hasScene {
		sceneImgCount = 1
	}
	productCount := p.ReferenceCount - castImgCount - sceneImgCount
	if productCount < 0 {
		productCount = 0
	}

	seen := map[string]bool{}
	for _, m := range p.ReferenceMappings {
		if match := imageTagRe.FindStringSubmatch(m.Code); len(match) == 2 {
			if n, err := strconv.Atoi(match[1]); err == nil && n >= 1 {
				seen["@Image"+strconv.Itoa(n)] = true
			}
		}
	}

	isThai := p.Stage == domain.PromptStageStoryboard
	for i := 0; i < productCount; i++ {
		code := "@Image" + strconv.Itoa(i+1)
		if seen[code] {
			continue
		}
		editMode := ""
		if i < len(p.ProductImageEdits) {
			editMode = strings.ToLower(strings.TrimSpace(p.ProductImageEdits[i]))
		}
		if isThai {
			ignore := "ป้ายราคา ข้อความโปรโมชั่น ลายน้ำ และพื้นหลังร้าน (เว้นแต่บรีฟสั่งให้คงไว้)"
			switch editMode {
			case domain.ProductImageEditCropHead:
				ignore += ", ส่วนขอบบนที่ครอปไว้เพื่อกันใบหน้า/ทรงผมนางแบบหลุด"
			case domain.ProductImageEditBlurFace:
				ignore += ", ใบหน้านางแบบที่เบลอไว้ในรูปสินค้า"
			}
			p.ReferenceMappings = append(p.ReferenceMappings, domain.ReferenceMapping{
				Code:   code,
				Role:   fmt.Sprintf("รูปสินค้าอ้างอิง #%d", i+1),
				Retain: "รูปทรง สี เนื้อวัสดุ ลวดลาย และโลโก้จริงของสินค้า",
				Ignore: ignore,
			})
		} else {
			ignore := "Promo badges, price tags, watermarks, overlays, and store background (unless brief asks to keep it)"
			switch editMode {
			case domain.ProductImageEditCropHead:
				ignore += ", intentionally cropped top/head region on the product photo"
			case domain.ProductImageEditBlurFace:
				ignore += ", intentionally blurred model face region on the product photo"
			}
			p.ReferenceMappings = append(p.ReferenceMappings, domain.ReferenceMapping{
				Code:   code,
				Role:   fmt.Sprintf("Product reference #%d", i+1),
				Retain: "Exact product shape, color, material texture, pattern, and authentic logo",
				Ignore: ignore,
			})
		}
		seen[code] = true
	}

	if hasScene {
		sceneCode := "@Image" + strconv.Itoa(productCount+castImgCount+1)
		if !seen[sceneCode] {
			if isThai {
				p.ReferenceMappings = append(p.ReferenceMappings, domain.ReferenceMapping{
					Code:   sceneCode,
					Role:   "รูปฉาก/สถานที่อ้างอิง",
					Retain: "บรรยากาศ สถานที่ แสง โทนสี และองค์ประกอบฉากหลังหลักตลอดทุกช็อต",
					Ignore: "บุคคลหรือสินค้าอื่นที่ไม่เกี่ยวข้องในรูปฉาก",
				})
			} else {
				p.ReferenceMappings = append(p.ReferenceMappings, domain.ReferenceMapping{
					Code:   sceneCode,
					Role:   "Scene / environment reference",
					Retain: "Primary setting, architecture, lighting mood, color palette, and background across all shots",
					Ignore: "Any unrelated people or products visible in the scene photo",
				})
			}
		}
	}
}

// syncDialogueFromBeats mirrors line beats into s.Dialogue strictly for
// backward compatibility with legacy consumers and tests.
// Invariant: assembler.go MUST ignore s.Dialogue (and all other flat shot
// fields) whenever len(s.Beats) > 0 so assembled prompts never duplicate lines.
func syncDialogueFromBeats(p *domain.VideoPromptPlan) {
	if domain.IsNoSpeech(p.ClipAudio) ||
		(!domain.HasCastOrClipAudio(p.Cast, p.ClipAudio) && domain.NormalizeVoiceMode(p.VoiceMode) == domain.VoiceModeNone) {
		return
	}
	for i := range p.Shots {
		if strings.TrimSpace(p.Shots[i].Dialogue) != "" || len(p.Shots[i].Beats) == 0 {
			continue
		}
		var lines []string
		for _, b := range p.Shots[i].Beats {
			if !strings.EqualFold(strings.TrimSpace(b.Type), "line") {
				continue
			}
			txt := strings.TrimSpace(b.Text)
			if txt == "" {
				continue
			}
			lines = append(lines, formatBeatLine(b))
		}
		if len(lines) > 0 {
			p.Shots[i].Dialogue = strings.Join(lines, " | ")
		}
	}
}

func formatBeatLine(b domain.ShotBeat) string {
	speaker := strings.TrimSpace(b.Speaker)
	delivery := strings.TrimSpace(b.Delivery)
	mode := strings.ToLower(strings.TrimSpace(b.Mode))
	txt := strings.TrimSpace(b.Text)
	if !strings.HasPrefix(txt, `"`) && !strings.HasPrefix(txt, "“") {
		txt = `"` + txt + `"`
	}
	if speaker == "" {
		switch mode {
		case "vo":
			speaker = "Narrator"
		case "offscreen":
			speaker = "Off-screen"
		default:
			return txt
		}
	}
	lowerDelivery := strings.ToLower(delivery)
	lowerSpeaker := strings.ToLower(speaker)
	var quals []string
	switch mode {
	case domain.BeatModeInnerMonologue:
		if !strings.Contains(lowerDelivery, "inner") && !strings.Contains(delivery, "เสียงในใจ") {
			quals = append(quals, "inner monologue, no lip-sync")
		}
	case domain.BeatModeVO:
		if !strings.Contains(lowerDelivery, "vo") && !strings.Contains(lowerSpeaker, "vo") && !strings.Contains(delivery, "บรรยาย") {
			quals = append(quals, "VO, over visuals")
		}
	case domain.BeatModeOffscreen:
		if !strings.Contains(lowerDelivery, "off-screen") && !strings.Contains(lowerDelivery, "offscreen") &&
			!strings.Contains(lowerSpeaker, "off-screen") && !strings.Contains(lowerSpeaker, "offscreen") &&
			!strings.Contains(speaker, "หลังกล้อง") {
			quals = append(quals, "off-screen")
		}
	}
	if delivery != "" {
		quals = append(quals, delivery)
	}
	if len(quals) > 0 {
		return speaker + " (" + strings.Join(quals, ", ") + "): " + txt
	}
	return speaker + ": " + txt
}

func formatMMSSPrompt(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec + 0.5)
	return strconv.Itoa(total/60/10) + strconv.Itoa((total/60)%10) + ":" + strconv.Itoa((total%60)/10) + strconv.Itoa((total%60)%10)
}

func videoPurposeLabels(purpose string) (th, en string) {
	switch strings.TrimSpace(purpose) {
	case "demo_action":
		return "ท่าทาง/การสาธิตการใช้งานสินค้า", "product demo action & hand movement"
	case "camera_motion":
		return "มุมกล้องและการเคลื่อนไหวกล้อง", "camera movement & framing choreography"
	case "pacing_transition":
		return "จังหวะการตัดต่อและ Transition", "editing pacing & transitions"
	case "lighting_style":
		return "โทนสี แสง และสไตล์ภาพ", "lighting, color palette & visual style"
	default:
		return "ลักษณะอื่นตามรายละเอียดผู้ใช้", "custom reference element"
	}
}

func sanitizeVideoMappings(p *domain.VideoPromptPlan) {
	maxVideo := len(p.VideoReferences)
	seen := map[string]bool{}
	filtered := make([]domain.ReferenceMapping, 0, len(p.ReferenceMappings)+maxVideo)
	for _, m := range p.ReferenceMappings {
		if match := videoTagRe.FindStringSubmatch(m.Code); len(match) == 2 {
			n, err := strconv.Atoi(match[1])
			if err != nil || n < 1 || n > maxVideo {
				continue
			}
			m.Code = "@Video" + strconv.Itoa(n)
			if seen[m.Code] {
				continue
			}
			seen[m.Code] = true
		}
		filtered = append(filtered, m)
	}
	for i, vr := range p.VideoReferences {
		code := "@Video" + strconv.Itoa(i+1)
		if seen[code] {
			continue
		}
		rangeStr := "ทั้งคลิป"
		rangeEN := "full clip"
		if vr.EndSec > vr.StartSec {
			r := formatMMSSPrompt(vr.StartSec) + "–" + formatMMSSPrompt(vr.EndSec)
			rangeStr = r
			rangeEN = r
		}
		thPurpose, enPurpose := videoPurposeLabels(vr.Purpose)
		note := strings.TrimSpace(vr.Note)
		if p.Stage == domain.PromptStageStoryboard {
			retain := "อ้างอิง" + thPurpose + " จากช่วง " + rangeStr
			if note != "" {
				retain += " (" + note + ")"
			}
			filtered = append(filtered, domain.ReferenceMapping{
				Code:   code,
				Role:   "วิดีโออ้างอิง (" + rangeStr + ")",
				Retain: retain,
				Ignore: "สินค้าเดิม คนเดิม ข้อความบนจอ และเสียงต้นฉบับใน " + code,
			})
		} else {
			retain := "Inherit ONLY " + enPurpose + " from segment " + rangeEN
			if note != "" {
				retain += " (" + note + ")"
			}
			filtered = append(filtered, domain.ReferenceMapping{
				Code:   code,
				Role:   "Reference video (" + rangeEN + ")",
				Retain: retain,
				Ignore: "Original product, person, on-screen text, and original audio in " + code,
			})
		}
	}
	p.ReferenceMappings = filtered

	if maxVideo > 0 {
		clampVideo := func(s string) string {
			return videoTagRe.ReplaceAllStringFunc(s, func(raw string) string {
				match := videoTagRe.FindStringSubmatch(raw)
				if len(match) != 2 {
					return raw
				}
				n, err := strconv.Atoi(match[1])
				if err != nil || n < 1 || n > maxVideo {
					return "@Video1"
				}
				return raw
			})
		}
		for i := range p.Shots {
			p.Shots[i].Action = clampVideo(p.Shots[i].Action)
			p.Shots[i].Camera = clampVideo(p.Shots[i].Camera)
			for j := range p.Shots[i].Beats {
				p.Shots[i].Beats[j].Text = clampVideo(p.Shots[i].Beats[j].Text)
			}
		}
	}
}

type audioSlot struct {
	code     string
	roleTH   string
	roleEN   string
	retainTH string
	retainEN string
	ignoreTH string
	ignoreEN string
	lockEN   string
}

// orderedAudioRefs returns the exact @Audio1..K slots matching the audio_urls
// order submitted to Higgsfield. When v2.4 cast[] or clipAudio is present:
// - If clipAudio.noSpeech is true, cast and narrator speech audios are dropped
//   while bgm.audioUrl (when mode=="bgm_reference") is kept as @Audio1.
// - Otherwise order is deterministically: cast[] audios -> narrator -> bgm.
func orderedAudioRefs(p domain.VideoPromptPlan) []audioSlot {
	if domain.HasCastOrClipAudio(p.Cast, p.ClipAudio) {
		var slots []audioSlot
		nextIdx := 1
		if !domain.IsNoSpeech(p.ClipAudio) {
			for i, c := range p.Cast {
				vs := strings.ToLower(strings.TrimSpace(c.VoiceSource))
				if vs == domain.VoiceSourceAI || strings.TrimSpace(c.AudioURL) == "" {
					continue
				}
				visSrc := strings.ToLower(strings.TrimSpace(c.VisualSource))
				name := strings.TrimSpace(c.Name)
				if name == "" {
					name = fmt.Sprintf("Character %d", i+1)
				}
				code := fmt.Sprintf("@Audio%d", nextIdx)
				nextIdx++
				if vs == domain.VoiceSourceVocalTrack {
					lockDetail := "replicate exact spoken words and delivery; lip-sync when on camera, no lip-sync during off-screen or inner monologue beats"
					if visSrc == domain.VisualSourceOffscreen {
						lockDetail = "replicate exact spoken words and delivery from behind the camera, NO face on screen"
					}
					slots = append(slots, audioSlot{
						code:     code,
						roleTH:   "ไฟล์เสียงพูดตรง ๆ ของ " + name,
						roleEN:   name + "'s direct vocal track",
						retainTH: "คำพูด จังหวะ และน้ำเสียงทั้งหมดจาก " + code + " เพื่อใช้โดยตรง",
						retainEN: "Exact spoken words, timing, and delivery from " + code,
						ignoreTH: "เสียงรบกวนพื้นหลังที่ไม่เกี่ยวข้อง (ถ้ามี)",
						ignoreEN: "Unrelated background noise if present",
						lockEN:   fmt.Sprintf("- Vocal track lock (%s): When %s speaks, use the audio track from %s directly (%s).", code, name, code, lockDetail),
					})
				} else {
					extra := ""
					if visSrc == domain.VisualSourceOffscreen {
						extra = " Apply only to the off-screen speaker behind the camera (NO face on screen)."
					}
					slots = append(slots, audioSlot{
						code:     code,
						roleTH:   "เสียงอ้างอิงเนื้อเสียงของ " + name,
						roleEN:   name + "'s voice timbre reference",
						retainTH: "เนื้อเสียง เอกลักษณ์โทนเสียง และความอบอุ่นของเสียงจาก " + code,
						retainEN: "Voice timbre, pitch, and vocal character from " + code,
						ignoreTH: "คำพูดเดิมและเสียงรบกวนพื้นหลังในไฟล์เสียงต้นฉบับ",
						ignoreEN: "Original spoken words and any background noise in the source clip",
						lockEN:   fmt.Sprintf("- Voice timbre lock (%s): Use %s for %s's voice timbre only (ignore original words/noise).%s", code, code, name, extra),
					})
				}
			}
			if p.ClipAudio != nil && p.ClipAudio.Narrator.Enabled {
				ns := strings.ToLower(strings.TrimSpace(p.ClipAudio.Narrator.Source))
				if ns != domain.VoiceSourceAI && strings.TrimSpace(p.ClipAudio.Narrator.AudioURL) != "" {
					code := fmt.Sprintf("@Audio%d", nextIdx)
					nextIdx++
					if ns == domain.VoiceSourceVocalTrack {
						slots = append(slots, audioSlot{
							code:     code,
							roleTH:   "ไฟล์เสียงพูดตรง ๆ ของผู้บรรยาย (Narrator VO)",
							roleEN:   "Narrator VO direct vocal track",
							retainTH: "คำพูด จังหวะ และน้ำเสียงของผู้บรรยายทั้งหมดจาก " + code,
							retainEN: "Exact spoken words, timing, and delivery from " + code + " for Narrator VO",
							ignoreTH: "เสียงรบกวนพื้นหลังที่ไม่เกี่ยวข้อง (ถ้ามี)",
							ignoreEN: "Unrelated background noise if present",
							lockEN:   fmt.Sprintf("- Vocal track lock (%s): When Narrator VO speaks, use the audio track from %s directly (replicate exact spoken words and delivery; on-screen characters keep mouths closed during VO).", code, code),
						})
					} else {
						slots = append(slots, audioSlot{
							code:     code,
							roleTH:   "เสียงอ้างอิงผู้บรรยาย (Narrator VO)",
							roleEN:   "Narrator VO voice timbre reference",
							retainTH: "เนื้อเสียง เอกลักษณ์โทนเสียง และความอบอุ่นของเสียงผู้บรรยายจาก " + code,
							retainEN: "Voice timbre, pitch, and vocal character from " + code,
							ignoreTH: "คำพูดเดิมและเสียงรบกวนพื้นหลังในไฟล์เสียงต้นฉบับ",
							ignoreEN: "Original spoken words and any background noise in the source clip",
							lockEN:   fmt.Sprintf("- Voice timbre lock (%s): Use %s for Narrator VO's voice timbre only (ignore original words/noise; on-screen characters keep mouths closed during VO).", code, code),
						})
					}
				}
			}
		}
		if domain.BGMUsesReference(p.ClipAudio) {
			code := fmt.Sprintf("@Audio%d", nextIdx)
			slots = append(slots, audioSlot{
				code:     code,
				roleTH:   "เพลงประกอบ (BGM) ตลอดคลิป",
				roleEN:   "Background music (BGM) reference",
				retainTH: "ทำนอง จังหวะ และบรรยากาศเพลงจาก " + code + " เป็น BGM ตลอดคลิป",
				retainEN: "Music track from " + code + " used as BGM throughout the clip",
				ignoreTH: "ไม่ให้กลบเสียงพูดหรือเสียงประกอบ {SFX}",
				ignoreEN: "Do not overpower spoken dialogue or {SFX}",
				lockEN:   fmt.Sprintf("- BGM lock (%s): Use %s as BGM throughout the clip (matched to clip duration and mixed beneath dialogue).", code, code),
			})
		}
		return slots
	}

	vm := domain.NormalizeVoiceMode(p.VoiceMode)
	if vm == domain.VoiceModeNone {
		return nil
	}
	hasPrimary := strings.TrimSpace(p.VoiceAudioURL) != ""
	hasSecondary := strings.TrimSpace(p.SecondaryVoiceAudioURL) != ""
	slots := make([]audioSlot, 0, 2)
	if hasPrimary {
		roleTH := "เสียงอ้างอิงตัวละคร"
		roleEN := "Speaker 1 (main character) voice reference"
		lockEN := "- Voice timbre lock (@Audio1): apply @Audio1 ONLY to the main character / Speaker 1; retain only its voice timbre and vocal character, ignore its original spoken words and background noise."
		switch vm {
		case domain.VoiceModeNarrator:
			roleTH = "เสียงอ้างอิงผู้บรรยาย (Narrator VO)"
			roleEN = "Off-screen narrator voice-over reference"
			lockEN = "- Voice timbre lock (@Audio1): @Audio1 is the off-screen narrator studio voice-over reference; retain only its voice timbre and vocal character, ignore its original spoken words and background noise."
		case domain.VoiceModeOffscreenPerson:
			roleTH = "เสียงอ้างอิงคนหลังกล้อง (Off-Screen Person)"
			roleEN = "Off-screen person (behind-camera speaker) voice reference"
			lockEN = "- Voice timbre lock (@Audio1): apply @Audio1 ONLY to the off-screen speaker behind the camera, NEVER to the on-screen character; retain only its voice timbre and vocal character, ignore its original spoken words and background noise."
		default:
			if hasSecondary {
				lockEN += " Do NOT apply @Audio1 to Speaker 2."
			}
		}
		slots = append(slots, audioSlot{code: "@Audio1", roleTH: roleTH, roleEN: roleEN, lockEN: lockEN})
	}
	if hasSecondary {
		code := "@Audio1"
		if hasPrimary {
			code = "@Audio2"
		}
		if vm == domain.VoiceModeOffscreenPerson {
			slots = append(slots, audioSlot{
				code:   code,
				roleTH: "เสียงอ้างอิงตัวละครในจอ",
				roleEN: "On-screen character speaking voice reference",
				lockEN: "- Voice timbre lock (" + code + "): apply " + code + " ONLY to the on-screen character, NEVER to the off-screen speaker behind the camera; retain only its voice timbre and vocal character, ignore its original spoken words and background noise.",
			})
		} else {
			slots = append(slots, audioSlot{
				code:   code,
				roleTH: "เสียงอ้างอิงคนดู / ผู้พูดคนที่ 2 (Off-Screen)",
				roleEN: "Speaker 2 (off-screen viewer / second speaker) voice reference",
				lockEN: "- Voice timbre lock (" + code + "): apply " + code + " ONLY to Speaker 2 (off-screen viewer / second speaker), NEVER to the main character; retain only its voice timbre and vocal character, ignore its original spoken words and background noise.",
			})
		}
	}
	return slots
}

var speakerPrefixRe = regexp.MustCompile(`^\s*(\[[^\]]{1,40}\]|[^:"“”]{1,40})\s*:\s*(.*)$`)
var speakerTurnSplitRe = regexp.MustCompile(`(?:\r?\n|\s+\|\s+|\s+/\s+)`)

// looksLikeSpeakerLabel returns true when a colon prefix resembles a speaker
// tag (e.g. "[Viewer, off-screen]", "คนดู (หลังกล้อง)", "ตัวละครหลัก", "Host").
func looksLikeSpeakerLabel(label string) bool {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 40 {
		return false
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		return true
	}
	// Match screenplay delivery syntax: "Name (delivery cue)" (e.g. "Mai (smiling)").
	if openIdx := strings.Index(trimmed, "("); openIdx > 0 && strings.HasSuffix(trimmed, ")") {
		return true
	}
	lower := strings.ToLower(trimmed)
	for _, kw := range []string{
		"speaker", "host", "viewer", "narrator", "voice", "presenter", "cameraman", "friend", "customer", "off-screen", "offscreen",
		"คนดู", "ผู้ชม", "ตัวละคร", "ผู้พูด", "ผู้บรรยาย", "ตากล้อง", "เพื่อน", "พิธีกร", "คนขาย", "แอดมิน", "ลูกค้า", "เสียง", "หลังกล้อง", "ในจอ",
	} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

// stripSpeakerLabels removes speaker-attribution prefixes (e.g.
// `คนดู (หลังกล้อง):`, `[Viewer, off-screen]:`) from dialogue lines so
// duration math and Thai pacing lint count only actual spoken words.
func stripSpeakerLabels(dialogue string) string {
	parts := speakerTurnSplitRe.Split(dialogue, -1)
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if match := speakerPrefixRe.FindStringSubmatch(trimmed); len(match) == 3 && looksLikeSpeakerLabel(match[1]) {
			trimmed = strings.TrimSpace(match[2])
		}
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return strings.Join(cleaned, " ")
}

func hasSpeakerLabels(dialogue string) bool {
	parts := speakerTurnSplitRe.Split(dialogue, -1)
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if match := speakerPrefixRe.FindStringSubmatch(trimmed); len(match) == 3 && looksLikeSpeakerLabel(match[1]) {
			return true
		}
	}
	return false
}

func sanitizeAudioMappings(p *domain.VideoPromptPlan) {
	slots := orderedAudioRefs(*p)
	maxAudio := len(slots)
	seen := map[string]bool{}
	filtered := make([]domain.ReferenceMapping, 0, len(p.ReferenceMappings)+maxAudio)
	for _, m := range p.ReferenceMappings {
		if match := audioTagRe.FindStringSubmatch(m.Code); len(match) == 2 {
			n, err := strconv.Atoi(match[1])
			if err != nil || n < 1 || n > maxAudio {
				continue
			}
			m.Code = "@Audio" + strconv.Itoa(n)
			if seen[m.Code] {
				continue
			}
			seen[m.Code] = true
		}
		filtered = append(filtered, m)
	}
	for _, slot := range slots {
		if seen[slot.code] {
			continue
		}
		if p.Stage == domain.PromptStageStoryboard {
			retain := slot.retainTH
			if retain == "" {
				retain = "เนื้อเสียง เอกลักษณ์โทนเสียง และความอบอุ่นของเสียงจาก " + slot.code
			}
			ignore := slot.ignoreTH
			if ignore == "" {
				ignore = "คำพูดเดิมและเสียงรบกวนพื้นหลังในไฟล์เสียงต้นฉบับ"
			}
			filtered = append(filtered, domain.ReferenceMapping{
				Code:   slot.code,
				Role:   slot.roleTH,
				Retain: retain,
				Ignore: ignore,
			})
		} else {
			retain := slot.retainEN
			if retain == "" {
				retain = "Speaker's voice timbre, pitch, and vocal character from " + slot.code
			}
			ignore := slot.ignoreEN
			if ignore == "" {
				ignore = "Original spoken words and any background noise in the source clip"
			}
			filtered = append(filtered, domain.ReferenceMapping{
				Code:   slot.code,
				Role:   slot.roleEN,
				Retain: retain,
				Ignore: ignore,
			})
		}
	}
	p.ReferenceMappings = filtered
}

func sanitizeImageTags(p *domain.VideoPromptPlan) {
	maxRef := p.ReferenceCount
	filtered := make([]domain.ReferenceMapping, 0, len(p.ReferenceMappings))
	for _, m := range p.ReferenceMappings {
		if match := imageTagRe.FindStringSubmatch(m.Code); len(match) == 2 {
			n, err := strconv.Atoi(match[1])
			if err != nil || n < 1 || n > maxRef {
				continue
			}
		}
		filtered = append(filtered, m)
	}
	p.ReferenceMappings = filtered

	clamp := func(s string) string {
		return imageTagRe.ReplaceAllStringFunc(s, func(raw string) string {
			match := imageTagRe.FindStringSubmatch(raw)
			if len(match) != 2 {
				return raw
			}
			n, err := strconv.Atoi(match[1])
			if err != nil || n < 1 || n > maxRef {
				return "@Image1"
			}
			return raw
		})
	}
	for i := range p.ObjectInventory {
		p.ObjectInventory[i] = clamp(p.ObjectInventory[i])
	}
	for i := range p.Characters {
		p.Characters[i].Appearance = clamp(p.Characters[i].Appearance)
		if p.Characters[i].ImageRef != "" {
			p.Characters[i].ImageRef = clamp(p.Characters[i].ImageRef)
		}
	}
	for i := range p.Shots {
		p.Shots[i].Action = clamp(p.Shots[i].Action)
		p.Shots[i].Camera = clamp(p.Shots[i].Camera)
		for j := range p.Shots[i].Beats {
			p.Shots[i].Beats[j].Text = clamp(p.Shots[i].Beats[j].Text)
		}
	}
}

func countSpokenChars(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.Is(unicode.Mn, r) {
			continue
		}
		n++
	}
	return n
}

func isSilentDialogue(dialogue string) bool {
	trimmed := strings.TrimSpace(dialogue)
	return trimmed == "" ||
		strings.HasPrefix(trimmed, "(เงียบ") ||
		strings.EqualFold(trimmed, "none")
}

func sanitizeShotDurations(p *domain.VideoPromptPlan) {
	durations := make([]float64, len(p.Shots))
	total := 0.0
	for i, s := range p.Shots {
		dur := s.EndSec - s.StartSec
		if dur < minShotSeconds {
			dur = minShotSeconds
		}
		chars := 0
		if len(s.Beats) > 0 {
			for _, beat := range s.Beats {
				if strings.EqualFold(strings.TrimSpace(beat.Type), domain.BeatTypeLine) {
					chars += countSpokenChars(beat.Text)
				}
			}
		} else if !isSilentDialogue(s.Dialogue) {
			chars = countSpokenChars(stripSpeakerLabels(s.Dialogue))
		}
		if chars > 0 {
			needed := math.Ceil(float64(chars) / thaiSpeechCharsPerSecond)
			if needed > dur {
				dur = needed
			}
		}
		durations[i] = dur
		total += dur
	}

	if total > maxTotalSeconds {
		scale := maxTotalSeconds / total
		canEnforceMin := float64(len(p.Shots))*minShotSeconds <= maxTotalSeconds
		scaledSum := 0.0
		for i := range durations {
			d := math.Floor(durations[i]*scale*10) / 10
			if canEnforceMin && d < minShotSeconds {
				d = minShotSeconds
			}
			durations[i] = d
			scaledSum += d
		}
		// Adjust the last shot so the total fits exactly within maxTotalSeconds.
		diff := maxTotalSeconds - scaledSum
		last := durations[len(durations)-1] + diff
		if canEnforceMin && last < minShotSeconds {
			// Pull excess from the longest earlier shots until last meets minShotSeconds.
			deficit := minShotSeconds - last
			last = minShotSeconds
			for deficit > 0.001 {
				longest := -1
				for i := 0; i < len(durations)-1; i++ {
					if durations[i] > minShotSeconds && (longest == -1 || durations[i] > durations[longest]) {
						longest = i
					}
				}
				if longest == -1 {
					break
				}
				take := math.Min(deficit, durations[longest]-minShotSeconds)
				durations[longest] = math.Round((durations[longest]-take)*10) / 10
				deficit -= take
			}
		}
		durations[len(durations)-1] = math.Round(last*10) / 10
	}

	cursor := 0.0
	for i := range p.Shots {
		p.Shots[i].Index = i + 1
		p.Shots[i].StartSec = math.Round(cursor*10) / 10
		cursor = math.Round((cursor+durations[i])*10) / 10
		p.Shots[i].EndSec = cursor
	}

	totalInt := int(math.Round(cursor))
	if totalInt > p.TargetDurationSec || p.TargetDurationSec < 2 {
		if totalInt < 2 {
			totalInt = 2
		}
		if totalInt > int(maxTotalSeconds) {
			totalInt = int(maxTotalSeconds)
		}
		p.TargetDurationSec = totalInt
	}
}

// EnforceCastTraitMappings deterministically enforces each cast member's
// selected referenceTraits (face, hair, body) and excludes original clothing
// on the character reference image inside ReferenceMappings.
// It is called after SanitizePlan in Generate, Refine, and Compile — never on
// manual EditComponent("reference_mapping") saves so user edits stay intact.
var (
	traitFaceRe    = regexp.MustCompile(`(?i)(ใบหน้า|โครงหน้า|face|facial)`)
	traitHairRe    = regexp.MustCompile(`(?i)(ทรงผม|เส้นผม|สีผม|ผม|hair)`)
	traitBodyRe    = regexp.MustCompile(`(?i)(รูปร่าง|สัดส่วน|หุ่น|body|proportion|build|physique)`)
	traitClothesRe = regexp.MustCompile(`(?i)(เสื้อ|ชุด|กางเกง|กระโปรง|cloth|outfit|wardrobe|shirt|jeans|dress|attire)`)
)

func appendClause(base, clause string) string {
	b := strings.TrimSpace(base)
	c := strings.TrimSpace(clause)
	if c == "" {
		return b
	}
	if b == "" {
		return c
	}
	return b + ", " + c
}

func EnforceCastTraitMappings(p *domain.VideoPromptPlan) {
	if p == nil || len(p.Cast) == 0 {
		return
	}
	castImgCount := domain.CountCastImageRefs(p.Cast)
	if castImgCount == 0 {
		return
	}
	sceneImgCount := 0
	if strings.TrimSpace(p.SceneImageURL) != "" {
		sceneImgCount = 1
	}
	productCount := p.ReferenceCount - castImgCount - sceneImgCount
	if productCount < 0 {
		return
	}
	isEnglish := p.Stage == domain.PromptStageCompiled

	type traitSpec struct {
		id           string
		re           *regexp.Regexp
		retainTH     string
		retainEN     string
		ignoreTH     string
		ignoreEN     string
	}
	specs := []traitSpec{
		{
			id:       domain.ReferenceTraitFace,
			re:       traitFaceRe,
			retainTH: "ใบหน้าและโครงหน้า",
			retainEN: "facial structure and identity",
			ignoreTH: "ใบหน้าเดิมในรูปตัวละคร",
			ignoreEN: "original face in character reference",
		},
		{
			id:       domain.ReferenceTraitHair,
			re:       traitHairRe,
			retainTH: "ทรงผมและสีผม",
			retainEN: "hairstyle and hair color",
			ignoreTH: "ทรงผมเดิมในรูปตัวละคร",
			ignoreEN: "original hairstyle in character reference",
		},
		{
			id:       domain.ReferenceTraitBody,
			re:       traitBodyRe,
			retainTH: "รูปร่างและสัดส่วนจริง",
			retainEN: "real body shape and proportions",
			ignoreTH: "รูปร่างเดิมในรูปตัวละคร",
			ignoreEN: "original body shape in character reference",
		},
	}

	nextIdx := productCount + 1
	for _, c := range p.Cast {
		if strings.ToLower(strings.TrimSpace(c.VisualSource)) == domain.VisualSourceOffscreen {
			continue
		}
		if strings.TrimSpace(c.ImageURL) == "" {
			continue
		}
		code := fmt.Sprintf("@Image%d", nextIdx)
		nextIdx++

		mappingIdx := -1
		for i := range p.ReferenceMappings {
			if strings.EqualFold(strings.TrimSpace(p.ReferenceMappings[i].Code), code) {
				mappingIdx = i
				break
			}
		}
		if mappingIdx == -1 {
			role := "ภาพอ้างอิงตัวละคร"
			if isEnglish {
				role = "Character reference"
			}
			p.ReferenceMappings = append(p.ReferenceMappings, domain.ReferenceMapping{
				Code: code,
				Role: role,
			})
			mappingIdx = len(p.ReferenceMappings) - 1
		}

		selectedSet := map[string]bool{}
		if len(c.ReferenceTraits) == 0 {
			selectedSet[domain.ReferenceTraitFace] = true
			selectedSet[domain.ReferenceTraitHair] = true
			selectedSet[domain.ReferenceTraitBody] = true
		} else {
			for _, raw := range c.ReferenceTraits {
				switch strings.ToLower(strings.TrimSpace(raw)) {
				case domain.ReferenceTraitFace:
					selectedSet[domain.ReferenceTraitFace] = true
				case domain.ReferenceTraitHair:
					selectedSet[domain.ReferenceTraitHair] = true
				case domain.ReferenceTraitBody:
					selectedSet[domain.ReferenceTraitBody] = true
				}
			}
			if len(selectedSet) == 0 {
				selectedSet[domain.ReferenceTraitFace] = true
				selectedSet[domain.ReferenceTraitHair] = true
				selectedSet[domain.ReferenceTraitBody] = true
			}
		}

		entry := &p.ReferenceMappings[mappingIdx]
		for _, spec := range specs {
			if selectedSet[spec.id] {
				if !spec.re.MatchString(entry.Retain) {
					if isEnglish {
						entry.Retain = appendClause(entry.Retain, spec.retainEN)
					} else {
						entry.Retain = appendClause(entry.Retain, spec.retainTH)
					}
				}
			} else {
				if !spec.re.MatchString(entry.Ignore) {
					if isEnglish {
						entry.Ignore = appendClause(entry.Ignore, spec.ignoreEN)
					} else {
						entry.Ignore = appendClause(entry.Ignore, spec.ignoreTH)
					}
				}
			}
		}
		if !traitClothesRe.MatchString(entry.Ignore) {
			if isEnglish {
				entry.Ignore = appendClause(entry.Ignore, "original outfit/clothing on the character reference")
			} else {
				entry.Ignore = appendClause(entry.Ignore, "เสื้อผ้าเดิมในรูปตัวละคร")
			}
		}
	}
}

// ClampVideoPromptLength trims the assembled videoPrompt cleanly at rune
// boundaries if it exceeds the HappyWan 25,000-character limit.
func ClampVideoPromptLength(prompt string) string {
	if utf8.RuneCountInString(prompt) <= maxPromptChars {
		return prompt
	}
	runes := []rune(prompt)
	return string(runes[:maxPromptChars])
}
