package prompt

import (
	"fmt"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// AssembleHappyWanPrompt deterministically builds the HappyWan
// reference-to-video prompt from a v2.0 slim plan, strictly following
// contracts/provider/happywan-prompt-guide.md §3. The output is 100%
// parseable by web/src/features/prompt_studio/parser/happyWanPromptParser.ts.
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

	b.WriteString("[OVERVIEW]\n")
	b.WriteString(fmt.Sprintf("9:16 vertical short-form affiliate video (%ds total, %d shots, generate_audio enabled).\n", total, len(p.Shots)))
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
	b.WriteString("Character Lock: " + strings.TrimSpace(p.Character) + "\n")

	for _, s := range p.Shots {
		b.WriteString(fmt.Sprintf("\n[SHOT %d (%.1f–%.1fs)", s.Index, s.StartSec, s.EndSec))
		if tag := strings.TrimSpace(s.Tag); tag != "" {
			b.WriteString(" — " + tag)
		}
		b.WriteString("]\n")
		b.WriteString("- Action: " + strings.TrimSpace(s.Action) + "\n")
		b.WriteString("- Camera: " + strings.TrimSpace(s.Camera) + "\n")
		if dialogue := strings.TrimSpace(s.Dialogue); dialogue != "" {
			b.WriteString("- Dialogue: " + dialogue + "\n")
		}
		if audio := strings.TrimSpace(s.Audio); audio != "" {
			b.WriteString("- Audio: " + audio + "\n")
		}
	}

	b.WriteString("\n[OBJECT & PHYSICS LOCKS]\n")
	for _, item := range p.ObjectInventory {
		if item = strings.TrimSpace(item); item != "" {
			b.WriteString("- " + item + "\n")
		}
	}
	b.WriteString("- Obey real-world gravity, contact points, weight transfer, and hinge/liquid physics.\n")
	b.WriteString("- No spawning, duplicating, morphing, or teleporting objects; each shot's end state matches the next shot's start state.\n")
	b.WriteString("- Maintain identical character face, hair, wardrobe, and product geometry/colors across all shots.\n")

	b.WriteString("\n[ACTION-SPEECH LOCK]\n")
	b.WriteString("- Characters never speak while food, liquid, utensils, or objects cover the mouth.\n")
	b.WriteString("- Spoken dialogue language: natural Thai matching each shot's Dialogue line (synchronized native audio).\n")

	b.WriteString("\n[NEGATIVE PROMPT]\n")
	b.WriteString("- No on-frame subtitles, captions, UI overlays, watermarks, price tags, promo badges, or invented logos.\n")
	b.WriteString("- No extra unreferenced characters, distorted hands/limbs, floating objects, or wardrobe swaps.\n")

	return b.String()
}

// scenesFromShots mirrors v2.0 shots into legacy StoryboardScene values so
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
		audio := strings.TrimSpace(s.Audio)
		if audio == "" {
			audio = strings.TrimSpace(fallbackAudio)
		}
		scenes = append(scenes, domain.StoryboardScene{
			SceneID:         fmt.Sprintf("scene-%02d", s.Index),
			DurationSeconds: duration,
			Purpose:         strings.TrimSpace(s.Tag),
			VisualAction:    strings.TrimSpace(s.Action),
			Camera:          strings.TrimSpace(s.Camera),
			Voiceover:       strings.TrimSpace(s.Dialogue),
			OnScreenText:    "",
			R2VPrompt:       strings.TrimSpace(s.Action),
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

func floorHalfUp(v float64) float64 {
	return float64(int(v + 0.5))
}
