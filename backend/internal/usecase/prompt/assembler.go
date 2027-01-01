package prompt

import (
	"fmt"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// AssembleHappyWanPrompt deterministically builds the HappyWan
// reference-to-video prompt from a v2.0/v2.1 slim plan, strictly following
// contracts/provider/happywan-prompt-guide.md. The output keeps the 6 section
// headers parseable by happyWanPromptParser.ts while emitting screenplay-style
// Characters & Voices and chronological shot beats.
func AssembleHappyWanPrompt(p domain.VideoPromptPlan) string {
	var b strings.Builder

	overview := strings.TrimSpace(p.Overview)
	if overview == "" {
		overview = strings.TrimSpace(p.Concept)
	}
	total := p.TargetDurationSec
	if total <= 0 {
		total = totalPlanSeconds(p)
	}
	arch := domain.ResolveArchetype(p.PresetID, p.Archetype)
	useCast := domain.HasCastOrClipAudio(p.Cast, p.ClipAudio)
	vm := domain.NormalizeVoiceMode(p.VoiceMode)
	if useCast && strings.TrimSpace(p.VoiceMode) == "" {
		vm = domain.DeriveVoiceModeFromCast(p.Cast, p.ClipAudio)
	}
	allSilent := domain.IsNoSpeech(p.ClipAudio) || (!useCast && vm == domain.VoiceModeNone)
	audioSlots := orderedAudioRefs(p)

	videoKind := "affiliate"
	switch arch {
	case domain.ArchetypeDialogueSkit, domain.ArchetypeNarratedStory:
		videoKind = "story"
	case domain.ArchetypeVisualRhythm:
		videoKind = "lifestyle"
	}

	b.WriteString("[OVERVIEW]\n")
	b.WriteString(fmt.Sprintf("9:16 vertical short-form %s video (%ds total, %d shots, generate_audio enabled).\n", videoKind, total, len(p.Shots)))
	if p.CompiledWithStoryboardGrid && strings.TrimSpace(p.StoryboardGridURL) != "" && len(p.Shots) > 0 {
		n := len(p.Shots)
		b.WriteString(fmt.Sprintf("Use the %d-panel storyboard grid in @Image1 as keyframes, corresponding to Shots 1–%d from left to right, top to bottom. Strictly follow each panel's visuals, character face, real body proportions, outfit, product details, and framing; animate smoothly between panels and never render grid borders or split-screen dividers in the video.\n", n, n))
	}
	b.WriteString(overview + "\n")

	b.WriteString("\n[REFERENCE MAPPING]\n")
	for _, m := range p.ReferenceMappings {
		b.WriteString(fmt.Sprintf("- %s:\n", m.Code))
		if role := strings.TrimSpace(m.Role); role != "" {
			b.WriteString("  Role: " + role + "\n")
		}
		b.WriteString("  Retain: " + strings.TrimSpace(m.Retain) + "\n")
		if ignore := strings.TrimSpace(m.Ignore); ignore != "" {
			b.WriteString("  Ignore: " + ignore + "\n")
		}
	}

	b.WriteString("\n[OVERALL SETUP]\n")
	b.WriteString(strings.TrimSpace(p.Visual) + "\n")
	if len(p.Characters) > 0 {
		b.WriteString("Characters & Voices:\n")
		for idx, c := range p.Characters {
			name := strings.TrimSpace(c.Name)
			if name == "" {
				name = fmt.Sprintf("Character %d", idx+1)
			}
			var meta []string
			if c.OnScreen {
				meta = append(meta, "on-screen")
			} else {
				meta = append(meta, "off-screen")
			}
			if role := strings.TrimSpace(c.Role); role != "" {
				meta = append(meta, role)
			}
			if img := strings.TrimSpace(c.ImageRef); img != "" {
				meta = append(meta, "image ref: "+img)
			}
			if aud := strings.TrimSpace(c.AudioRef); aud != "" && len(audioSlots) > 0 {
				meta = append(meta, "voice ref: "+aud)
			}
			line := fmt.Sprintf("- Character %d | %s (%s):", idx+1, name, strings.Join(meta, ", "))
			if app := strings.TrimSpace(c.Appearance); app != "" {
				line += " " + app
			}
			if voice := strings.TrimSpace(c.Voice); voice != "" && !allSilent {
				line += " Voice: " + voice
			}
			b.WriteString(line + "\n")
		}
	} else {
		b.WriteString("Character Lock: " + strings.TrimSpace(p.Character) + "\n")
	}
	if voiceDir := strings.TrimSpace(p.VoiceDirection); voiceDir != "" {
		b.WriteString("Voice Direction: " + voiceDir + "\n")
	}
	if perf := strings.TrimSpace(p.PerformanceDirection); perf != "" {
		b.WriteString("Performance Direction: " + perf + "\n")
	}
	if camGram := strings.TrimSpace(p.CameraGrammar); camGram != "" {
		b.WriteString("Camera Grammar: " + camGram + "\n")
	}
	if soundPol := strings.TrimSpace(p.SoundPolicy); soundPol != "" {
		b.WriteString("Sound Policy: " + soundPol + "\n")
	}

	for _, s := range p.Shots {
		tag := strings.TrimSpace(s.Tag)
		if p.Stage == domain.PromptStageCompiled && isMarketingShotTag(tag) {
			tag = ""
		}
		b.WriteString(fmt.Sprintf("\n[SHOT %d (%.1f–%.1fs)", s.Index, s.StartSec, s.EndSec))
		if tag != "" {
			b.WriteString(" — " + tag)
		}
		b.WriteString("]\n")
		// Invariant: when len(s.Beats) > 0, Beats is the canonical v2.5 shot body.
		// Emit ONLY chronological beats[] and intentionally ignore flat legacy fields
		// (s.Action, s.Camera, s.Dialogue, s.Audio), even if syncDialogueFromBeats
		// populated s.Dialogue for backward compatibility with legacy consumers.
		if len(s.Beats) > 0 {
			for _, beat := range s.Beats {
				bt := strings.ToLower(strings.TrimSpace(beat.Type))
				txt := strings.TrimSpace(beat.Text)
				if txt == "" {
					continue
				}
				switch bt {
				case domain.BeatTypeDirection, domain.BeatTypeAction:
					b.WriteString("- " + txt + "\n")
				case domain.BeatTypeSFX:
					if strings.HasPrefix(txt, "{") && strings.HasSuffix(txt, "}") {
						b.WriteString("- " + txt + "\n")
					} else {
						b.WriteString("- {" + txt + "}\n")
					}
				case domain.BeatTypeLine:
					if !allSilent {
						b.WriteString("- " + formatBeatLine(beat) + "\n")
					}
				}
			}
		} else {
			// Legacy fallback for plans without beats[].
			b.WriteString("- Action: " + strings.TrimSpace(s.Action) + "\n")
			b.WriteString("- Camera: " + strings.TrimSpace(s.Camera) + "\n")
			if !allSilent {
				if dialogue := strings.TrimSpace(s.Dialogue); dialogue != "" {
					b.WriteString("- Dialogue: " + dialogue + "\n")
				}
			}
			if audio := strings.TrimSpace(s.Audio); audio != "" {
				b.WriteString("- Audio: " + audio + "\n")
			}
		}
	}

	if ending := strings.TrimSpace(p.Ending); ending != "" {
		b.WriteString("\nEnding: " + ending + "\n")
	}

	b.WriteString("\n[OBJECT & PHYSICS LOCKS]\n")
	for _, item := range p.ObjectInventory {
		if item = strings.TrimSpace(item); item != "" {
			b.WriteString("- " + item + "\n")
		}
	}
	for i, vr := range p.VideoReferences {
		code := fmt.Sprintf("@Video%d", i+1)
		rangeEN := "full clip"
		if vr.EndSec > vr.StartSec {
			rangeEN = formatMMSSPrompt(vr.StartSec) + "–" + formatMMSSPrompt(vr.EndSec)
		}
		_, enPurpose := videoPurposeLabels(vr.Purpose)
		b.WriteString(fmt.Sprintf("- Video reference lock (%s, %s): inherit ONLY the requested %s from the %s segment of %s; keep the actual product strictly from @Image1..N and ignore %s's original product, person, text overlays, and original audio.\n", code, rangeEN, enPurpose, rangeEN, code, code))
	}
	b.WriteString("- Obey real-world gravity, contact points, weight transfer, and hinge/liquid physics.\n")
	b.WriteString("- Only objects and variants declared in the inventory appear; avoid accidental spawning, morphing, or teleporting outside intentional transitions or split-screen/multi-view cuts.\n")
	b.WriteString("- Maintain identical character face, hair, wardrobe, and product geometry/colors across all shots.\n")

	b.WriteString("\n[ACTION-SPEECH LOCK]\n")
	if allSilent {
		b.WriteString("- Strictly NO human speech, NO voice-over, NO narration, NO whispering, and NO lip movement anywhere in the video.\n")
		b.WriteString("- Audio consists ONLY of realistic {SFX}/foley, natural ambience, and subtle BGM matching Sound Policy.\n")
	} else {
		switch vm {
		case domain.VoiceModeNarrator:
			b.WriteString("- Spoken dialogue is studio-style off-screen Thai voice-over (VO) narration (natural Bangkok accent — do not read Thai lines with Chinese or English intonation) synchronized to the visuals; any on-screen character keeps mouth closed and never lip-syncs or speaks on camera.\n")
		case domain.VoiceModeOffscreenPerson:
			b.WriteString("- Off-screen lines come from a real candid speaker behind the camera with natural in-room acoustics (not a studio announcer) — do not invent a face or body on screen for the off-screen speaker.\n")
			b.WriteString("- Spoken dialogue language: natural Thai with a natural Bangkok accent (do not read Thai lines with Chinese or English intonation); on-screen character lines (if any) lip-sync cleanly with unobstructed mouths.\n")
		default:
			b.WriteString("- Characters never speak while food, liquid, utensils, or objects cover the mouth.\n")
			b.WriteString("- Spoken dialogue language: natural Thai with a natural Bangkok accent (do not read Thai lines with Chinese or English intonation) matching each shot's Dialogue/Beat lines (synchronized native audio).\n")
		}
		if p.ClipAudio != nil && p.ClipAudio.Narrator.Enabled && vm != domain.VoiceModeNarrator {
			b.WriteString("- Narrator VO lock: Narrator voice-over lines are off-screen studio VO; on-screen characters keep mouths closed during VO lines.\n")
		}
		if useCast && len(p.Cast) > 0 {
			hasOnScreen := false
			for _, c := range p.Cast {
				if strings.ToLower(strings.TrimSpace(c.VisualSource)) != domain.VisualSourceOffscreen {
					hasOnScreen = true
					break
				}
			}
			if hasOnScreen {
				b.WriteString("- Flexible per-shot speech mode: on-screen characters may switch naturally between on-screen synced dialogue, off-screen voice during product close-ups, inner monologue (NO lip-sync), and silent reaction beats per shot as scripted.\n")
			}
		}
	}
	for i, c := range p.Cast {
		if strings.ToLower(strings.TrimSpace(c.VisualSource)) != domain.VisualSourceOffscreen {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = fmt.Sprintf("Character %d", i+1)
		}
		b.WriteString(fmt.Sprintf("- Off-screen identity lock (%s): never show %s's face or body on frame.\n", name, name))
	}
	if !allSilent && hasMultipleSpeakers(p) {
		b.WriteString("- Multi-speaker separation: keep each speaker's voice timbre, pitch, and delivery clearly distinct and consistent across every shot as defined in Characters & Voices / Voice Direction; off-screen speaker lines are heard from behind the camera with no invented face on screen.\n")
	}
	if len(audioSlots) > 0 {
		for _, slot := range audioSlots {
			b.WriteString(slot.lockEN + "\n")
		}
	} else if !allSilent && !useCast {
		for _, m := range p.ReferenceMappings {
			if strings.EqualFold(strings.TrimSpace(m.Code), "@Audio1") {
				b.WriteString("- Voice timbre lock (@Audio1): @Audio1 is the speaking voice reference; retain only its voice timbre and vocal character, ignore its original spoken words and background noise.\n")
				break
			}
		}
	}

	b.WriteString("\n[NEGATIVE PROMPT]\n")
	b.WriteString("- No on-frame subtitles, captions, UI overlays, watermarks, price tags, promo badges, or invented logos.\n")
	b.WriteString("- No extra unreferenced characters, distorted hands/limbs, floating objects, or wardrobe swaps.\n")
	if allSilent {
		b.WriteString("- No spoken words, no human voice, no narration, no voice-over, no lip movement or talking.\n")
	} else if vm == domain.VoiceModeNarrator {
		b.WriteString("- No on-camera talking or lip-syncing.\n")
	}
	if domain.BGMDisallowsMusic(p.ClipAudio) || (!domain.BGMUsesReference(p.ClipAudio) && soundDisallowsMusic(p.SoundPolicy)) {
		b.WriteString("- No background music or score.\n")
	}

	return b.String()
}

func isMarketingShotTag(tag string) bool {
	switch strings.ToUpper(strings.TrimSpace(tag)) {
	case "HOOK", "PROOF", "CTA", "PRODUCT", "INTRO", "OUTRO", "SELL", "BENEFIT", "SETUP":
		return true
	default:
		return false
	}
}

func soundDisallowsMusic(soundPolicy string) bool {
	lower := strings.ToLower(soundPolicy)
	return strings.Contains(lower, "no music") ||
		strings.Contains(lower, "no bgm") ||
		strings.Contains(lower, "no background music") ||
		strings.Contains(lower, "ไม่มีเพลง") ||
		strings.Contains(lower, "ไม่ใส่เพลง")
}

// scenesFromShots mirrors v2.0/v2.5 shots into legacy StoryboardScene values so
// plan.Scenes stays populated for totalPlanSeconds, legacy UI paths, and D1.
// Each scene duration is rounded to an integer clamped to [2..45].
func scenesFromShots(shots []domain.PromptShot, fallbackAudio string) []domain.StoryboardScene {
	scenes := make([]domain.StoryboardScene, 0, len(shots))
	for _, s := range shots {
		duration := int(roundHalfUp(s.EndSec - s.StartSec))
		if duration < 2 {
			duration = 2
		}
		if duration > 45 {
			duration = 45
		}
		visualAction := strings.TrimSpace(s.Action)
		voiceover := strings.TrimSpace(s.Dialogue)
		if len(s.Beats) > 0 {
			var dirParts, lineParts []string
			for _, beat := range s.Beats {
				bt := strings.ToLower(strings.TrimSpace(beat.Type))
				txt := strings.TrimSpace(beat.Text)
				if txt == "" {
					continue
				}
				switch bt {
				case domain.BeatTypeDirection, domain.BeatTypeAction:
					dirParts = append(dirParts, txt)
				case domain.BeatTypeSFX:
					if strings.HasPrefix(txt, "{") && strings.HasSuffix(txt, "}") {
						dirParts = append(dirParts, txt)
					} else {
						dirParts = append(dirParts, "{"+txt+"}")
					}
				case domain.BeatTypeLine:
					lineParts = append(lineParts, formatBeatLine(beat))
				}
			}
			if len(dirParts) > 0 {
				visualAction = strings.Join(dirParts, " ")
			}
			if len(lineParts) > 0 {
				voiceover = strings.Join(lineParts, " | ")
			}
		}
		scenes = append(scenes, domain.StoryboardScene{
			SceneID:         fmt.Sprintf("scene-%02d", s.Index),
			DurationSeconds: duration,
			Purpose:         strings.TrimSpace(s.Tag),
			VisualAction:    visualAction,
			Camera:          strings.TrimSpace(s.Camera),
			Voiceover:       voiceover,
			OnScreenText:    "",
			R2VPrompt:       visualAction,
		})
	}
	return scenes
}

func roundHalfUp(v float64) float64 {
	if v < 0 {
		return -floorHalfUp(-v)
	}
	return floorHalfUp(v)
}

func hasMultipleSpeakers(p domain.VideoPromptPlan) bool {
	if len(p.Characters) >= 2 {
		return true
	}
	if strings.TrimSpace(p.VoiceAudioURL) != "" && strings.TrimSpace(p.SecondaryVoiceAudioURL) != "" {
		return true
	}
	vd := strings.ToLower(p.VoiceDirection)
	if strings.Contains(vd, "speaker 2") || strings.Contains(vd, "2)") || strings.Contains(vd, "คนที่ 2") {
		return true
	}
	for _, s := range p.Shots {
		if hasSpeakerLabels(s.Dialogue) {
			return true
		}
		speakers := map[string]bool{}
		for _, b := range s.Beats {
			if strings.EqualFold(strings.TrimSpace(b.Type), "line") && strings.TrimSpace(b.Speaker) != "" {
				speakers[strings.ToLower(strings.TrimSpace(b.Speaker))] = true
			}
		}
		if len(speakers) >= 2 {
			return true
		}
	}
	return false
}

func floorHalfUp(v float64) float64 {
	return float64(int(v + 0.5))
}
