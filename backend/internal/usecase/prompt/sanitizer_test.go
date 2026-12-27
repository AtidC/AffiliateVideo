package prompt

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestSanitizePlanExpandsShotForThaiDialogue(t *testing.T) {
	// Exactly 50 Thai characters -> needs ceil(50/5) = 10s.
	dialogue50 := strings.Repeat("ก", 50)
	if utf8.RuneCountInString(dialogue50) != 50 {
		t.Fatalf("rune count = %d, want 50", utf8.RuneCountInString(dialogue50))
	}
	plan := domain.VideoPromptPlan{
		SchemaVersion:     domain.PromptPlanSchemaVersion,
		Overview:          "Morning routine demo.",
		Visual:            "Warm bedroom daylight",
		Character:         "Young Thai woman",
		TargetDurationSec: 11,
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 6, Tag: "HOOK", Action: "Picks up bottle", Camera: "MCU", Dialogue: dialogue50},
			{Index: 2, StartSec: 6, EndSec: 11, Tag: "DEMO", Action: "Applies drop", Camera: "CU", Dialogue: "ดีมาก"},
		},
	}

	SanitizePlan(&plan)

	if plan.Shots[0].StartSec != 0 || plan.Shots[0].EndSec != 10 {
		t.Fatalf("shot 1 range = %.1f–%.1f, want 0.0–10.0", plan.Shots[0].StartSec, plan.Shots[0].EndSec)
	}
	if plan.Shots[1].StartSec != 10 || plan.Shots[1].EndSec != 15 {
		t.Fatalf("shot 2 range = %.1f–%.1f, want 10.0–15.0", plan.Shots[1].StartSec, plan.Shots[1].EndSec)
	}
	if plan.TargetDurationSec != 15 {
		t.Fatalf("TargetDurationSec = %d, want 15", plan.TargetDurationSec)
	}

	assembled := AssembleHappyWanPrompt(plan)
	if !strings.Contains(assembled, "[SHOT 1 (0.0–10.0s) — HOOK]") {
		t.Fatalf("assembled prompt missing expanded shot 1:\n%s", assembled)
	}
	if !strings.Contains(assembled, "[SHOT 2 (10.0–15.0s) — DEMO]") {
		t.Fatalf("assembled prompt missing shifted shot 2:\n%s", assembled)
	}
}

func TestSanitizePlanCapsTotalAt45Seconds(t *testing.T) {
	longDialogue := strings.Repeat("ข", 80) // 16s each * 5 = 80s -> scaled to 45s.
	shots := make([]domain.PromptShot, 5)
	for i := range shots {
		shots[i] = domain.PromptShot{
			Index:    i + 1,
			StartSec: float64(i * 5),
			EndSec:   float64((i + 1) * 5),
			Action:   "action",
			Camera:   "camera",
			Dialogue: longDialogue,
		}
	}
	plan := domain.VideoPromptPlan{
		TargetDurationSec: 25,
		Shots:             shots,
	}

	SanitizePlan(&plan)

	lastEnd := plan.Shots[len(plan.Shots)-1].EndSec
	if lastEnd > 45.0 || math.Abs(lastEnd-45.0) > 0.11 {
		t.Fatalf("lastEnd = %.2f, want ~45.0 (<= 45.0)", lastEnd)
	}
	if plan.TargetDurationSec != 45 {
		t.Fatalf("TargetDurationSec = %d, want 45", plan.TargetDurationSec)
	}
	for i, s := range plan.Shots {
		if s.EndSec-s.StartSec < minShotSeconds-0.01 {
			t.Fatalf("shot %d duration %.2f < %.2f", i+1, s.EndSec-s.StartSec, minShotSeconds)
		}
		if i > 0 && math.Abs(s.StartSec-plan.Shots[i-1].EndSec) > 0.001 {
			t.Fatalf("gap between shot %d (%.1f) and shot %d (%.1f)", i, plan.Shots[i-1].EndSec, i+1, s.StartSec)
		}
	}
}

func TestSanitizePlanHealsTimestampGapsAndOverlaps(t *testing.T) {
	plan := domain.VideoPromptPlan{
		TargetDurationSec: 7,
		Shots: []domain.PromptShot{
			{Index: 3, StartSec: 0, EndSec: 4, Action: "a", Camera: "c"},
			{Index: 9, StartSec: 7, EndSec: 10, Action: "b", Camera: "c"},
		},
	}

	SanitizePlan(&plan)

	if plan.Shots[0].Index != 1 || plan.Shots[0].StartSec != 0 || plan.Shots[0].EndSec != 4 {
		t.Fatalf("shot 1 = %+v", plan.Shots[0])
	}
	if plan.Shots[1].Index != 2 || plan.Shots[1].StartSec != 4 || plan.Shots[1].EndSec != 7 {
		t.Fatalf("shot 2 = %+v", plan.Shots[1])
	}
}

func TestSanitizePlanClampsImageTags(t *testing.T) {
	plan := domain.VideoPromptPlan{
		ReferenceCount: 2,
		ReferenceMappings: []domain.ReferenceMapping{
			{Code: "@Image1", Retain: "front"},
			{Code: "@Image2", Retain: "side"},
			{Code: "@Image5", Retain: "phantom"},
		},
		ObjectInventory: []string{
			"1x bottle (@Image2)",
			"1x cap (@Image5)",
		},
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 5, Action: "Shows @Image1, @Image2, and @Image5", Camera: "Tracks @Image9"},
		},
	}

	SanitizePlan(&plan)

	if len(plan.ReferenceMappings) != 2 {
		t.Fatalf("ReferenceMappings = %+v, want 2 entries", plan.ReferenceMappings)
	}
	if plan.ObjectInventory[0] != "1x bottle (@Image2)" || plan.ObjectInventory[1] != "1x cap (@Image1)" {
		t.Fatalf("ObjectInventory = %+v", plan.ObjectInventory)
	}
	if plan.Shots[0].Action != "Shows @Image1, @Image2, and @Image1" {
		t.Fatalf("Action = %q", plan.Shots[0].Action)
	}
	if plan.Shots[0].Camera != "Tracks @Image1" {
		t.Fatalf("Camera = %q", plan.Shots[0].Camera)
	}
}

func TestSanitizePlanDoesNotExpandSilentShots(t *testing.T) {
	plan := domain.VideoPromptPlan{
		TargetDurationSec: 12,
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 4, Action: "a", Camera: "c", Dialogue: ""},
			{Index: 2, StartSec: 4, EndSec: 8, Action: "b", Camera: "c", Dialogue: "(เงียบ — ไม่มีบทพูด)"},
			{Index: 3, StartSec: 8, EndSec: 12, Action: "c", Camera: "c", Dialogue: "none"},
		},
	}

	SanitizePlan(&plan)

	for i, s := range plan.Shots {
		if s.EndSec-s.StartSec != 4 {
			t.Fatalf("silent shot %d expanded to %.1f–%.1f", i+1, s.StartSec, s.EndSec)
		}
	}
}

func TestClampVideoPromptLength(t *testing.T) {
	long := strings.Repeat("ก", 25050)
	clamped := ClampVideoPromptLength(long)
	if utf8.RuneCountInString(clamped) != maxPromptChars {
		t.Fatalf("clamped rune len = %d, want %d", utf8.RuneCountInString(clamped), maxPromptChars)
	}
}
