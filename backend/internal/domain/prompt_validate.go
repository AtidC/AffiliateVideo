package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var sceneIDPattern = regexp.MustCompile(`^scene-[0-9]{2}$`)

// Validate checks the creative plan against its schema version's rules.
// v2.0 is the HappyWan-native slim shape; v1.4 keeps the legacy rules so old
// plans stored in D1 continue to load and validate cleanly.
func (p VideoPromptPlan) Validate() error {
	if p.SchemaVersion == PromptPlanSchemaVersion {
		return p.validateV2()
	}
	if p.SchemaVersion == LegacyPromptPlanSchemaVersion {
		return p.validateLegacy()
	}
	return fmt.Errorf("schemaVersion must be %q or %q", PromptPlanSchemaVersion, LegacyPromptPlanSchemaVersion)
}

func (p VideoPromptPlan) validateV2() error {
	if strings.TrimSpace(p.ProjectID) == "" {
		return errors.New("projectId is required")
	}
	if p.Revision < 1 {
		return errors.New("revision must be >= 1")
	}
	if p.Status != "draft" && p.Status != "approved" {
		return fmt.Errorf("status must be draft or approved, got %q", p.Status)
	}
	if strings.TrimSpace(p.Overview) == "" && strings.TrimSpace(p.Concept) == "" {
		return errors.New("overview is required")
	}
	if strings.TrimSpace(p.Visual) == "" {
		return errors.New("visualDirection is required")
	}
	if strings.TrimSpace(p.Character) == "" {
		return errors.New("character is required")
	}
	if strings.TrimSpace(p.VideoPrompt) == "" {
		return errors.New("videoPrompt is required")
	}
	if len(p.Shots) < 1 {
		return errors.New("at least one shot is required")
	}
	for i, s := range p.Shots {
		if s.Index < 1 {
			return fmt.Errorf("shots[%d].index must be >= 1", i)
		}
		if s.StartSec < 0 {
			return fmt.Errorf("shots[%d].startSec must be >= 0", i)
		}
		if s.EndSec <= s.StartSec {
			return fmt.Errorf("shots[%d].endSec must be greater than startSec", i)
		}
		if len(s.Beats) >= 1 {
			for j, b := range s.Beats {
				bt := strings.ToLower(strings.TrimSpace(b.Type))
				switch bt {
				case BeatTypeDirection, BeatTypeLine, BeatTypeAction, BeatTypeSFX:
				default:
					return fmt.Errorf("shots[%d].beats[%d].type must be direction, line, action, or sfx", i, j)
				}
				if strings.TrimSpace(b.Text) == "" {
					return fmt.Errorf("shots[%d].beats[%d].text is required", i, j)
				}
				if mode := strings.ToLower(strings.TrimSpace(b.Mode)); mode != "" {
					switch mode {
					case BeatModeSynced, BeatModeOffscreen, BeatModeVO, BeatModeInnerMonologue:
					default:
						return fmt.Errorf("shots[%d].beats[%d].mode must be synced, offscreen, vo, or inner_monologue", i, j)
					}
				}
			}
		} else {
			if strings.TrimSpace(s.Action) == "" {
				return fmt.Errorf("shots[%d].action is required", i)
			}
			if strings.TrimSpace(s.Camera) == "" {
				return fmt.Errorf("shots[%d].camera is required", i)
			}
		}
	}
	return nil
}

func (p VideoPromptPlan) validateLegacy() error {
	if strings.TrimSpace(p.ProjectID) == "" {
		return errors.New("projectId is required")
	}
	if p.Revision < 1 {
		return errors.New("revision must be >= 1")
	}
	required := map[string]string{
		"audience":        p.Audience,
		"concept":         p.Concept,
		"character":       p.Character,
		"visualDirection": p.Visual,
		"hook":            p.Hook,
		"script":          p.Script,
		"audio":           p.Audio,
		"cta":             p.CTA,
		"rationale":       p.Rationale,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if p.Status != "draft" && p.Status != "approved" {
		return fmt.Errorf("status must be draft or approved, got %q", p.Status)
	}
	if strings.TrimSpace(p.VideoPrompt) == "" {
		return errors.New("videoPrompt is required")
	}
	if len(p.Scenes) == 0 {
		return errors.New("at least one scene is required")
	}
	seen := map[string]bool{}
	for i, s := range p.Scenes {
		if !sceneIDPattern.MatchString(s.SceneID) {
			return fmt.Errorf("scenes[%d].sceneId must match scene-NN", i)
		}
		if seen[s.SceneID] {
			return fmt.Errorf("duplicate sceneId %q", s.SceneID)
		}
		seen[s.SceneID] = true
		if s.DurationSeconds < 2 || s.DurationSeconds > 45 {
			return fmt.Errorf("%s durationSeconds must be 2-45", s.SceneID)
		}
		for name, value := range map[string]string{
			"purpose":      s.Purpose,
			"visualAction": s.VisualAction,
			"camera":       s.Camera,
			"voiceover":    s.Voiceover,
			"onScreenText": s.OnScreenText,
			"r2vPrompt":    s.R2VPrompt,
		} {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%s.%s is required", s.SceneID, name)
			}
		}
	}
	return nil
}
