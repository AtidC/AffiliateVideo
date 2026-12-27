package prompt

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

const (
	// thaiSpeechCharsPerSecond matches web/src/features/prompt_studio/lint/promptLint.ts.
	thaiSpeechCharsPerSecond = 5.0
	minShotSeconds           = 2.0
	maxTotalSeconds          = 45.0
	maxPromptChars           = 25000
)

var imageTagRe = regexp.MustCompile(`(?i)@Image(\d+)`)

// SanitizePlan performs Backend Layer 1 auto-healing on a v2.0 plan before
// assembling the HappyWan videoPrompt and saving to D1:
//  1. Clamps out-of-range @ImageN tags and drops invalid referenceMappings.
//  2. Expands shot durations when Thai dialogue exceeds ~5 chars/sec, heals
//     timestamp gaps/overlaps into a contiguous timeline from 0.0s, scales down
//     proportionally if total exceeds 45s, and updates TargetDurationSec.
//
// Reference quota (1–49 product + 0–1 character = 50) is intentionally NOT
// checked here because /create and Higgsfield R2V already enforce it.
func SanitizePlan(p *domain.VideoPromptPlan) {
	if p == nil {
		return
	}
	if p.ReferenceCount > 0 {
		sanitizeImageTags(p)
	}
	if len(p.Shots) > 0 {
		sanitizeShotDurations(p)
	}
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
	for i := range p.Shots {
		p.Shots[i].Action = clamp(p.Shots[i].Action)
		p.Shots[i].Camera = clamp(p.Shots[i].Camera)
	}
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
		if !isSilentDialogue(s.Dialogue) {
			runes := utf8.RuneCountInString(strings.TrimSpace(s.Dialogue))
			needed := math.Ceil(float64(runes) / thaiSpeechCharsPerSecond)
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

// ClampVideoPromptLength trims the assembled videoPrompt cleanly at rune
// boundaries if it exceeds the HappyWan 25,000-character limit.
func ClampVideoPromptLength(prompt string) string {
	if utf8.RuneCountInString(prompt) <= maxPromptChars {
		return prompt
	}
	runes := []rune(prompt)
	return string(runes[:maxPromptChars])
}
