package prompt

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/image"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

const (
	// MaxGridProductImages caps product reference images forwarded into the
	// Storyboard Shot Grid call to keep image-edit latency low.
	MaxGridProductImages   = 3
	maxGridPanelDescRunes  = 160
	minGridPanelDescRunes  = 70
	maxGridStyleFieldRunes = 150
	maxGridPromptRunes     = 1800
)

// GridLayout defines the panel arrangement and output canvas ratio for a
// multi-panel Storyboard Shot Grid matching len(plan.Shots).
type GridLayout struct {
	Panels         int
	Cols           int
	Rows           int
	AspectRatio    string
	LayoutDesc     string
	PositionLabels []string
}

// ComputeGridLayout returns a balanced left-to-right, top-to-bottom grid
// layout for the requested number of shots (clamped to 1..9).
func ComputeGridLayout(shotCount int) GridLayout {
	n := shotCount
	if n < 1 {
		n = 1
	}
	if n > 9 {
		n = 9
	}
	switch n {
	case 1:
		return GridLayout{
			Panels:         1,
			Cols:           1,
			Rows:           1,
			AspectRatio:    "9:16",
			LayoutDesc:     "single full-bleed vertical 9:16 keyframe (no grid dividers)",
			PositionLabels: []string{"full frame"},
		}
	case 2:
		return GridLayout{
			Panels:         2,
			Cols:           2,
			Rows:           1,
			AspectRatio:    "4:3",
			LayoutDesc:     "2x1 horizontal strip (2 columns, 1 row), side by side",
			PositionLabels: []string{"left", "right"},
		}
	case 3:
		return GridLayout{
			Panels:         3,
			Cols:           3,
			Rows:           1,
			AspectRatio:    "16:9",
			LayoutDesc:     "3x1 horizontal strip (3 columns, 1 row), left to right",
			PositionLabels: []string{"left", "center", "right"},
		}
	case 4:
		return GridLayout{
			Panels:         4,
			Cols:           4,
			Rows:           1,
			AspectRatio:    "16:9",
			LayoutDesc:     "4x1 horizontal strip (4 columns, 1 row), left to right",
			PositionLabels: []string{"1st (far-left)", "2nd (mid-left)", "3rd (mid-right)", "4th (far-right)"},
		}
	case 5:
		return GridLayout{
			Panels:         5,
			Cols:           3,
			Rows:           2,
			AspectRatio:    "4:3",
			LayoutDesc:     "2-row horizontal storyboard grid: 3 panels on the top row (left to right) and 2 wider centered panels on the bottom row (left to right)",
			PositionLabels: []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-right"},
		}
	case 6:
		return GridLayout{
			Panels:         6,
			Cols:           3,
			Rows:           2,
			AspectRatio:    "4:3",
			LayoutDesc:     "3x2 horizontal grid (3 columns, 2 rows), left to right then top to bottom",
			PositionLabels: []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"},
		}
	case 7:
		return GridLayout{
			Panels:         7,
			Cols:           4,
			Rows:           2,
			AspectRatio:    "4:3",
			LayoutDesc:     "2-row storyboard grid: 4 panels on the top row (left to right) and 3 centered panels on the bottom row (left to right)",
			PositionLabels: []string{"top-row 1st", "top-row 2nd", "top-row 3rd", "top-row 4th", "bottom-row 1st", "bottom-row 2nd", "bottom-row 3rd"},
		}
	case 8:
		return GridLayout{
			Panels:         8,
			Cols:           4,
			Rows:           2,
			AspectRatio:    "4:3",
			LayoutDesc:     "4x2 grid (4 columns, 2 rows), left to right then top to bottom",
			PositionLabels: []string{"top-row 1st", "top-row 2nd", "top-row 3rd", "top-row 4th", "bottom-row 1st", "bottom-row 2nd", "bottom-row 3rd", "bottom-row 4th"},
		}
	default: // 9
		return GridLayout{
			Panels:         9,
			Cols:           3,
			Rows:           3,
			AspectRatio:    "4:3",
			LayoutDesc:     "3x3 horizontal grid (3 columns, 3 rows), left to right then top to bottom",
			PositionLabels: []string{"row 1 left", "row 1 center", "row 1 right", "row 2 left", "row 2 center", "row 2 right", "row 3 left", "row 3 center", "row 3 right"},
		}
	}
}

var (
	sfxBraceRe       = regexp.MustCompile(`\{[^}]*\}`)
	imageCodeRe      = regexp.MustCompile(`@Image(\d+)`)
	audioPrefixRe    = regexp.MustCompile(`(?i)^(audio|music|bgm|sfx|sound|voiceover|voice-over|เสียง|เพลง|ดนตรี)\s*:`)
	audioKeywordRe   = regexp.MustCompile(`(?i)(เพลง|เสียงปิ๊ง|เสียงดนตรี|ดนตรี|เสียงประกอบ|ไม่มีเสียง|เงียบ|\bbgm\b|\bsfx\b|sound\s*effect|voice\s*-?\s*over|\bmusic\b|\baudio\b|\bsilence\b|beat\s*drop)`)
	visualKeywordRe  = regexp.MustCompile(`(?i)(shot|camera|close-?up|wide|medium|full\s*body|frame|framing|angle|zoom|pan|tilt|handheld|selfie|walk|turn|smile|hold|wear|look|stand|sit|dance|pose|hand|face|hair|fabric|garment|product|cut|reveal|point|show|move|step|เดิน|หมุน|ยิ้ม|ถือ|ใส่|มอง|ยืน|นั่ง|เต้น|โพส|กล้อง|ช็อต|มุม|ซูม|แพน|โชว์|ชี้|จับ|หัน|ขยับ|ก้าว|ใบหน้า|ผม|ผ้า|สินค้า|ชุด)`)
)

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	cut := max - 1
	if cut < 1 {
		cut = 1
	}
	// Avoid chopping mid-word when a space appears close to the limit.
	for i := cut; i > cut-30 && i > 0; i-- {
		if runes[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(runes[:cut]), " ,;:-") + "…"
}

func isAudioOnlyBeat(text string) bool {
	cleaned := strings.TrimSpace(text)
	if cleaned == "" {
		return true
	}
	if audioPrefixRe.MatchString(cleaned) && !visualKeywordRe.MatchString(cleaned) {
		return true
	}
	return audioKeywordRe.MatchString(cleaned) && !visualKeywordRe.MatchString(cleaned)
}

type charGridEntry struct {
	name   string
	url    string
	traits []string
}

func collectCharacterRefs(plan domain.VideoPromptPlan, fallbackCharURL string) []charGridEntry {
	var chars []charGridEntry
	for _, c := range plan.Cast {
		if strings.ToLower(strings.TrimSpace(c.VisualSource)) == domain.VisualSourceOffscreen {
			continue
		}
		u := strings.TrimSpace(c.ImageURL)
		if u == "" {
			continue
		}
		traits := make([]string, 0, len(c.ReferenceTraits))
		for _, t := range c.ReferenceTraits {
			lt := strings.ToLower(strings.TrimSpace(t))
			if lt == domain.ReferenceTraitFace || lt == domain.ReferenceTraitHair || lt == domain.ReferenceTraitBody {
				traits = append(traits, lt)
			}
		}
		if len(traits) == 0 {
			traits = []string{domain.ReferenceTraitFace, domain.ReferenceTraitHair, domain.ReferenceTraitBody}
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = fmt.Sprintf("Character %d", len(chars)+1)
		}
		chars = append(chars, charGridEntry{name: name, url: u, traits: traits})
	}
	if len(chars) == 0 {
		if u := strings.TrimSpace(fallbackCharURL); u != "" {
			chars = append(chars, charGridEntry{
				name:   "Main Character",
				url:    u,
				traits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitHair, domain.ReferenceTraitBody},
			})
		}
	}
	return chars
}

func traitPhrase(traits []string) string {
	parts := make([]string, 0, len(traits))
	for _, t := range traits {
		switch t {
		case domain.ReferenceTraitFace:
			parts = append(parts, "exact face")
		case domain.ReferenceTraitHair:
			parts = append(parts, "hairstyle and hair color")
		case domain.ReferenceTraitBody:
			parts = append(parts, "natural physique and proportions")
		}
	}
	if len(parts) == 0 {
		return "exact face, hairstyle, and natural physique and proportions"
	}
	return strings.Join(parts, ", ")
}

func remapImageCodes(text string, mapping map[int]int, fallbackCode string) string {
	if len(mapping) == 0 || !strings.Contains(text, "@Image") {
		return text
	}
	return imageCodeRe.ReplaceAllStringFunc(text, func(match string) string {
		sub := imageCodeRe.FindStringSubmatch(match)
		if len(sub) != 2 {
			return match
		}
		orig, err := strconv.Atoi(sub[1])
		if err != nil {
			return match
		}
		if mapped, ok := mapping[orig]; ok {
			return fmt.Sprintf("@Image%d", mapped)
		}
		if fallbackCode != "" {
			return fallbackCode
		}
		return match
	})
}

func extractShotVisualForGrid(shot domain.PromptShot) string {
	var parts []string
	if len(shot.Beats) > 0 {
		hasLine := false
		for _, b := range shot.Beats {
			bt := strings.ToLower(strings.TrimSpace(b.Type))
			switch bt {
			case domain.BeatTypeDirection, domain.BeatTypeAction:
				cleaned := strings.TrimSpace(sfxBraceRe.ReplaceAllString(b.Text, ""))
				cleaned = strings.Join(strings.Fields(cleaned), " ")
				if cleaned != "" && !isAudioOnlyBeat(cleaned) {
					parts = append(parts, cleaned)
				}
			case domain.BeatTypeLine:
				// Never put spoken dialogue text in the image prompt so Muse
				// never draws speech bubbles or Thai captions on the grid.
				if !hasLine && strings.TrimSpace(b.Text) != "" {
					mode := strings.ToLower(strings.TrimSpace(b.Mode))
					if mode == domain.BeatModeSynced || mode == "" {
						parts = append(parts, "Character speaks warmly toward the camera with a natural expression.")
						hasLine = true
					}
				}
			}
		}
	} else {
		if cam := strings.TrimSpace(shot.Camera); cam != "" {
			parts = append(parts, "Camera: "+cam)
		}
		if act := strings.TrimSpace(sfxBraceRe.ReplaceAllString(shot.Action, "")); act != "" && !isAudioOnlyBeat(act) {
			parts = append(parts, act)
		}
		if strings.TrimSpace(shot.Dialogue) != "" {
			parts = append(parts, "Character speaks naturally toward the camera.")
		}
	}
	return truncateRunes(strings.Join(parts, " "), maxGridPanelDescRunes)
}

// BuildStoryboardGridRequest converts a Stage 1 VideoPromptPlan plus product
// and character reference image URLs into a Higgsfield image.GridRequest.
// Character reference slots are always reserved first against the 10-image cap.
func BuildStoryboardGridRequest(plan domain.VideoPromptPlan, productImages []string, characterImageURL string) image.GridRequest {
	rawProducts := make([]string, 0, len(productImages))
	for _, u := range productImages {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			rawProducts = append(rawProducts, trimmed)
		}
	}
	chars := collectCharacterRefs(plan, characterImageURL)
	if len(chars) > image.MaxReferenceImages {
		chars = chars[:image.MaxReferenceImages]
	}

	sceneURL := strings.TrimSpace(plan.SceneImageURL)
	sceneDesc := strings.TrimSpace(plan.SceneDescription)
	hasSceneImg := sceneURL != "" && len(chars) < image.MaxReferenceImages

	sceneSlots := 0
	if hasSceneImg {
		sceneSlots = 1
	}
	maxProducts := image.MaxReferenceImages - len(chars) - sceneSlots
	if maxProducts > MaxGridProductImages {
		maxProducts = MaxGridProductImages
	}
	if maxProducts < 0 {
		maxProducts = 0
	}
	keptProducts := rawProducts
	if len(keptProducts) > maxProducts {
		keptProducts = keptProducts[:maxProducts]
	}

	imageURLs := make([]string, 0, len(keptProducts)+len(chars)+sceneSlots)
	imageURLs = append(imageURLs, keptProducts...)
	for _, c := range chars {
		imageURLs = append(imageURLs, c.url)
	}
	sceneIdx := 0
	if hasSceneImg {
		imageURLs = append(imageURLs, sceneURL)
		sceneIdx = len(imageURLs)
	}

	// Build remapper if any product images were truncated against the 10-image cap
	// so character and scene @Image indices stay aligned with the submitted imageURLs slice.
	origProdCount := len(rawProducts)
	keptProdCount := len(keptProducts)
	codeMap := map[int]int{}
	for i := 1; i <= keptProdCount; i++ {
		codeMap[i] = i
	}
	for i := range chars {
		codeMap[origProdCount+i+1] = keptProdCount + i + 1
	}
	if hasSceneImg {
		codeMap[origProdCount+len(chars)+1] = sceneIdx
	}
	fallbackProductCode := ""
	if keptProdCount > 0 {
		fallbackProductCode = "@Image1"
	}

	shots := plan.Shots
	layout := ComputeGridLayout(len(shots))
	if len(shots) > layout.Panels {
		shots = shots[:layout.Panels]
	}

	var header strings.Builder
	if layout.Panels == 1 {
		header.WriteString("Single photorealistic 9:16 storyboard keyframe. ")
	} else {
		header.WriteString(fmt.Sprintf("%d-panel photorealistic storyboard grid (%s), thin clean white borders. ", layout.Panels, layout.LayoutDesc))
	}
	header.WriteString("NO text, numbers, labels, captions, speech bubbles, watermarks, logos, or badges.\n\n")

	if len(chars) > 0 {
		header.WriteString("STRICT CHARACTER & PROPORTIONS LOCK:\n")
		for i, c := range chars {
			code := fmt.Sprintf("@Image%d", keptProdCount+i+1)
			header.WriteString(fmt.Sprintf("- %s (%s): keep %s across all %d panels.\n",
				c.name, code, traitPhrase(c.traits), layout.Panels))
		}
		header.WriteString("- Keep natural proportions over any catalog model. IGNORE the original background/setting of the character reference photo.\n\n")
	}

	if keptProdCount > 0 {
		prodRange := "@Image1"
		if keptProdCount > 1 {
			prodRange = fmt.Sprintf("@Image1–@Image%d", keptProdCount)
		}
		header.WriteString("STRICT PRODUCT-ONLY EXTRACTION:\n")
		header.WriteString(fmt.Sprintf("- Extract ONLY the product (shape, cut, fabric, color, pattern) from %s.\n", prodRange))
		header.WriteString("- IGNORE model face/hair/body/pose, store background, studio backdrop, text, or price tags.\n")
		if len(chars) > 0 {
			header.WriteString("- Fit naturally with modest, tasteful everyday styling on the character.\n")
		}
		header.WriteString("\n")
	}

	header.WriteString("STRICT SCENE & ENVIRONMENT LOCK:\n")
	switch {
	case hasSceneImg:
		header.WriteString(fmt.Sprintf("- Set ALL %d panels in the exact background shown in @Image%d.\n", layout.Panels, sceneIdx))
		header.WriteString(fmt.Sprintf("- Ignore product/character backgrounds and unrelated people/items in @Image%d.\n", sceneIdx))
		if sceneDesc != "" {
			header.WriteString("- Additional scene direction: " + truncateRunes(sceneDesc, maxGridStyleFieldRunes) + "\n")
		}
	case sceneDesc != "":
		header.WriteString("- Place ALL panels strictly in this requested scene/setting: " + truncateRunes(sceneDesc, maxGridStyleFieldRunes) + "\n")
		header.WriteString("- Ignore store background or studio backdrop.\n")
	default:
		header.WriteString("- Fresh believable setting matching visual direction; DO NOT copy the original store background or studio backdrop from the product or character photos.\n")
	}
	header.WriteString("\n")

	var styleBlock strings.Builder
	styleBlock.WriteString("STYLE:\n")
	if visual := strings.TrimSpace(plan.Visual); visual != "" {
		styleBlock.WriteString("- Visual: " + truncateRunes(remapImageCodes(visual, codeMap, fallbackProductCode), maxGridStyleFieldRunes) + "\n")
	}
	if overview := strings.TrimSpace(plan.Overview); overview != "" {
		styleBlock.WriteString("- Context: " + truncateRunes(remapImageCodes(overview, codeMap, fallbackProductCode), maxGridStyleFieldRunes) + "\n")
	}
	if cam := strings.TrimSpace(plan.CameraGrammar); cam != "" {
		styleBlock.WriteString("- Camera: " + truncateRunes(remapImageCodes(cam, codeMap, fallbackProductCode), maxGridStyleFieldRunes) + "\n")
	}
	styleBlock.WriteString("- Modest smartphone UGC look; consistent lighting, outfit, hair, and setting.\n\n")

	panelHeader := "PANELS (LEFT-TO-RIGHT, TOP-TO-BOTTOM):\n"
	panelDescs := make([]string, len(shots))
	for i, shot := range shots {
		desc := extractShotVisualForGrid(shot)
		desc = remapImageCodes(desc, codeMap, fallbackProductCode)
		if desc == "" {
			desc = "Vertical framing showing character with product."
		}
		panelDescs[i] = desc
	}

	buildPanels := func(perPanelMax int) string {
		var pb strings.Builder
		pb.WriteString(panelHeader)
		for i, shot := range shots {
			posLabel := fmt.Sprintf("panel %d", i+1)
			if i < len(layout.PositionLabels) {
				posLabel = layout.PositionLabels[i]
			}
			pb.WriteString(fmt.Sprintf("- Panel %d (%s, %.1f–%.1fs): %s\n",
				i+1, posLabel, shot.StartSec, shot.EndSec, truncateRunes(panelDescs[i], perPanelMax)))
		}
		return pb.String()
	}

	assembled := header.String() + styleBlock.String() + buildPanels(maxGridPanelDescRunes)
	if utf8.RuneCountInString(assembled) > maxGridPromptRunes && len(shots) > 0 {
		// Fit panels cleanly by trimming per-panel descriptions before hard-capping.
		baseRunes := utf8.RuneCountInString(header.String()) + utf8.RuneCountInString(styleBlock.String()) + utf8.RuneCountInString(panelHeader)
		overheadPerPanel := 42
		budget := (maxGridPromptRunes-baseRunes)/len(shots) - overheadPerPanel
		if budget < minGridPanelDescRunes {
			budget = minGridPanelDescRunes
		}
		assembled = header.String() + styleBlock.String() + buildPanels(budget)
	}
	if utf8.RuneCountInString(assembled) > maxGridPromptRunes {
		// Drop optional Overview/Camera lines first if still over cap.
		var compactStyle strings.Builder
		compactStyle.WriteString("STYLE:\n")
		if visual := strings.TrimSpace(plan.Visual); visual != "" {
			compactStyle.WriteString("- Visual: " + truncateRunes(remapImageCodes(visual, codeMap, fallbackProductCode), 100) + "\n")
		}
		compactStyle.WriteString("- Consistent lighting, outfit, and setting.\n\n")
		baseRunes := utf8.RuneCountInString(header.String()) + utf8.RuneCountInString(compactStyle.String()) + utf8.RuneCountInString(panelHeader)
		budget := minGridPanelDescRunes
		if len(shots) > 0 {
			if b := (maxGridPromptRunes-baseRunes)/len(shots) - 42; b > 0 && b < budget {
				budget = b
			}
			if budget < 24 {
				budget = 24
			}
		}
		assembled = header.String() + compactStyle.String() + buildPanels(budget)
	}
	if utf8.RuneCountInString(assembled) > maxGridPromptRunes && len(shots) > 0 {
		// Last-resort compact panel lines so all panels remain present within maxGridPromptRunes.
		baseRunes := utf8.RuneCountInString(header.String()) + utf8.RuneCountInString(panelHeader)
		budget := (maxGridPromptRunes-baseRunes)/len(shots) - 38
		if budget < 18 {
			budget = 18
		}
		assembled = header.String() + buildPanels(budget)
	}
	assembled = truncateRunes(strings.TrimSpace(assembled), maxGridPromptRunes)

	return image.GridRequest{
		Prompt:      assembled,
		ImageURLs:   imageURLs,
		AspectRatio: layout.AspectRatio,
	}
}

// enforceStoryboardGridMapping replaces all @Image* reference mappings with a
// single canonical @Image1 Storyboard Shot Grid mapping and normalizes any stray
// @Image2+ citations inside characters, inventory, and shot beats back to @Image1,
// while preserving @Video* and @Audio* references untouched.
func enforceStoryboardGridMapping(p *domain.VideoPromptPlan) {
	if p == nil {
		return
	}
	n := len(p.Shots)
	if n <= 0 {
		n = 1
	}
	kept := make([]domain.ReferenceMapping, 0, len(p.ReferenceMappings)+1)
	gridEntry := domain.ReferenceMapping{
		Code:   "@Image1",
		Role:   fmt.Sprintf("%d-panel storyboard shot grid (Shots 1–%d, left to right, top to bottom)", n, n),
		Retain: "Exact character face, hairstyle, real body proportions, wardrobe, product appearance, lighting, setting, and panel-by-panel framing",
		Ignore: "Panel divider lines and borders — never render split-screen frames or grid lines in the output video",
	}
	kept = append(kept, gridEntry)
	for _, m := range p.ReferenceMappings {
		code := strings.TrimSpace(m.Code)
		if strings.HasPrefix(strings.ToLower(code), "@image") {
			continue
		}
		kept = append(kept, m)
	}
	p.ReferenceMappings = kept

	replaceToGrid := func(s string) string {
		if !strings.Contains(s, "@Image") {
			return s
		}
		return imageCodeRe.ReplaceAllString(s, "@Image1")
	}
	for i := range p.Characters {
		if strings.TrimSpace(p.Characters[i].ImageRef) != "" {
			p.Characters[i].ImageRef = "@Image1"
		}
	}
	for i := range p.ObjectInventory {
		p.ObjectInventory[i] = replaceToGrid(p.ObjectInventory[i])
	}
	for i := range p.Shots {
		for j := range p.Shots[i].Beats {
			p.Shots[i].Beats[j].Text = replaceToGrid(p.Shots[i].Beats[j].Text)
		}
	}
}
