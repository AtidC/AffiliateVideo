package prompt

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestSanitizePlanExpandsShotForThaiDialogue(t *testing.T) {
	// Exactly 110 Thai characters -> needs ceil(110/11) = 10s.
	dialogue110 := strings.Repeat("ก", 110)
	if utf8.RuneCountInString(dialogue110) != 110 {
		t.Fatalf("rune count = %d, want 110", utf8.RuneCountInString(dialogue110))
	}
	plan := domain.VideoPromptPlan{
		SchemaVersion:     domain.PromptPlanSchemaVersion,
		Overview:          "Morning routine demo.",
		Visual:            "Warm bedroom daylight",
		Character:         "Young Thai woman",
		TargetDurationSec: 11,
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 6, Tag: "HOOK", Action: "Picks up bottle", Camera: "MCU", Dialogue: dialogue110},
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
	longDialogue := strings.Repeat("ข", 165) // 15s each * 5 = 75s -> scaled to 45s.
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

func TestSanitizePlanIgnoresThaiCombiningMarksAndPunctuation(t *testing.T) {
	plan := domain.VideoPromptPlan{
		TargetDurationSec: 15,
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 4, Action: "a", Camera: "c", Dialogue: "โห๊ะ! เสื้อตัวนี้ปาดไหล่แล้วโบว์ลายทางนี่คือปังมาก"},
			{Index: 2, StartSec: 4, EndSec: 8, Action: "b", Camera: "c", Dialogue: "เนื้อผ้านุ่มยืดหยุ่น ทรงเข้ารูปเก็บเอวเป๊ะมาก"},
			{Index: 3, StartSec: 8, EndSec: 12, Action: "c", Camera: "c", Dialogue: "ใส่คู่กระโปรงสั้นคือปัง ลุคคาเฟ่ Y2K คนทักเพียบ"},
			{Index: 4, StartSec: 12, EndSec: 15, Action: "d", Camera: "c", Dialogue: "พร้อมส่งของมีน้อย รีบกดตะกร้าเลยนะ"},
		},
	}

	SanitizePlan(&plan)

	if plan.TargetDurationSec != 15 {
		t.Fatalf("TargetDurationSec = %d, want 15 (combining marks must not inflate duration)", plan.TargetDurationSec)
	}
	lastEnd := plan.Shots[len(plan.Shots)-1].EndSec
	if lastEnd != 15 {
		t.Fatalf("lastEnd = %.1f, want 15.0", lastEnd)
	}
}

func TestSanitizePlanStripsSpeakerLabelsForPacing(t *testing.T) {
	// Actual spoken Thai chars without speaker tags are ~36 chars -> fits comfortably in 5s at 11 chars/s.
	plan := domain.VideoPromptPlan{
		TargetDurationSec: 5,
		Shots: []domain.PromptShot{
			{
				Index:    1,
				StartSec: 0,
				EndSec:   5,
				Action:   "Host reacts to off-screen question",
				Camera:   "MCU",
				Dialogue: `คนดู (หลังกล้อง): "เสื้อตัวนี้ผ้านุ่มจริงป่ะ?" / ตัวละครหลัก: "นุ่มมากแก ใส่สบายเลย"`,
			},
		},
	}

	SanitizePlan(&plan)

	if plan.TargetDurationSec != 5 || plan.Shots[0].EndSec != 5 {
		t.Fatalf("speaker labels inflated duration: target=%d end=%.1f", plan.TargetDurationSec, plan.Shots[0].EndSec)
	}
}

func TestSanitizeAudioMappingsAndMultiSpeakerLocks(t *testing.T) {
	t.Run("2 speakers with 0 audio refs emits separation lock and no @Audio tags", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:  domain.PromptPlanSchemaVersion,
			Stage:          domain.PromptStageCompiled,
			VoiceDirection: "Speaker 1 [Host, on-screen]: bright female voice; Speaker 2 [Viewer, off-screen]: casual male voice",
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Audio1", Retain: "phantom"},
			},
			Shots: []domain.PromptShot{
				{Index: 1, StartSec: 0, EndSec: 5, Action: "a", Camera: "c", Dialogue: `[Viewer, off-screen]: "ผ้านุ่มไหม?" | [Host, on-screen]: "นุ่มมาก"`},
			},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 0 {
			t.Fatalf("expected phantom @Audio1 dropped, got %+v", p.ReferenceMappings)
		}
		out := AssembleHappyWanPrompt(p)
		if !strings.Contains(out, "Multi-speaker separation:") {
			t.Fatalf("missing multi-speaker separation lock:\n%s", out)
		}
		if strings.Contains(out, "@Audio1") {
			t.Fatalf("unexpected @Audio1 in output:\n%s", out)
		}
	})

	t.Run("2 speakers with primary and secondary audio refs binds @Audio1 and @Audio2 separately", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:          domain.PromptPlanSchemaVersion,
			Stage:                  domain.PromptStageCompiled,
			VoiceAudioURL:          "https://cdn.example.com/host.wav",
			SecondaryVoiceAudioURL: "https://cdn.example.com/viewer.wav",
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Audio3", Retain: "extra"},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "a", Camera: "c"}},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 2 || p.ReferenceMappings[0].Code != "@Audio1" || p.ReferenceMappings[1].Code != "@Audio2" {
			t.Fatalf("mappings = %+v", p.ReferenceMappings)
		}
		out := AssembleHappyWanPrompt(p)
		if !strings.Contains(out, "Voice timbre lock (@Audio1):") || !strings.Contains(out, "Voice timbre lock (@Audio2):") {
			t.Fatalf("missing @Audio1/@Audio2 locks:\n%s", out)
		}
	})

	t.Run("secondary voice alone maps to @Audio1", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:          domain.PromptPlanSchemaVersion,
			Stage:                  domain.PromptStageCompiled,
			SecondaryVoiceAudioURL: "https://cdn.example.com/viewer.wav",
			Shots:                  []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "a", Camera: "c"}},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 1 || p.ReferenceMappings[0].Code != "@Audio1" {
			t.Fatalf("expected secondary alone to map to @Audio1, got %+v", p.ReferenceMappings)
		}
		out := AssembleHappyWanPrompt(p)
		if !strings.Contains(out, "NEVER to the main character") {
			t.Fatalf("expected Speaker 2 lock on @Audio1:\n%s", out)
		}
	})
}

func TestPreserveThaiDialogue(t *testing.T) {
	orig := `คนดู (หลังกล้อง): "ผ้านุ่มจริงป่ะ?" / ตัวละครหลัก: "นุ่มมากแก ใส่สบายสุด ๆ"`
	compiledOK := `[Viewer, off-screen]: "ผ้านุ่มจริงป่ะ?" | [Host, on-screen]: "นุ่มมากแก ใส่สบายสุด ๆ"`
	if got := preserveThaiDialogue(orig, compiledOK); got != compiledOK {
		t.Fatalf("expected compiled English tags preserved, got %q", got)
	}
	compiledChanged := `[Viewer, off-screen]: "Is it soft?" | [Host, on-screen]: "So soft!"`
	if got := preserveThaiDialogue(orig, compiledChanged); got != orig {
		t.Fatalf("expected fallback to orig when Thai altered, got %q", got)
	}
	singleOrig := "เสื้อตัวนี้ผ้านุ่มมาก"
	if got := preserveThaiDialogue(singleOrig, "This shirt is soft"); got != singleOrig {
		t.Fatalf("single speaker must always preserve orig, got %q", got)
	}
}

func TestSanitizeVideoMappingsAndLocks(t *testing.T) {
	t.Run("drops phantom @Video1 when no video references exist", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageCompiled,
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Video1", Retain: "phantom"},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "a", Camera: "c"}},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 0 {
			t.Fatalf("expected phantom @Video1 dropped, got %+v", p.ReferenceMappings)
		}
	})

	t.Run("injects missing @Video1 with timeline range and emits lock", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageCompiled,
			VideoReferences: []domain.VideoReference{
				{URL: "https://cdn.example.com/ref.mp4", StartSec: 5, EndSec: 10, Purpose: "demo_action", Note: "pouring fries"},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "Follow @Video1 and @Video4", Camera: "MCU"}},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 1 || p.ReferenceMappings[0].Code != "@Video1" {
			t.Fatalf("mappings = %+v", p.ReferenceMappings)
		}
		if !strings.Contains(p.ReferenceMappings[0].Retain, "00:05–00:10") {
			t.Fatalf("retain missing timeline range: %q", p.ReferenceMappings[0].Retain)
		}
		if p.Shots[0].Action != "Follow @Video1 and @Video1" {
			t.Fatalf("out-of-range @Video4 not clamped: %q", p.Shots[0].Action)
		}
		out := AssembleHappyWanPrompt(p)
		if !strings.Contains(out, "Video reference lock (@Video1, 00:05–00:10):") {
			t.Fatalf("missing video lock in assembled prompt:\n%s", out)
		}
	})
}

func TestVoiceModeNoneStripsDialogueBeatsAndAudio(t *testing.T) {
	p := domain.VideoPromptPlan{
		SchemaVersion: domain.PromptPlanSchemaVersion,
		Stage:         domain.PromptStageCompiled,
		VoiceMode:     domain.VoiceModeNone,
		VoiceAudioURL: "https://cdn.example.com/voice.wav",
		SoundPolicy:   "Realistic foley only, no background music.",
		ReferenceMappings: []domain.ReferenceMapping{
			{Code: "@Audio1", Retain: "should be dropped"},
		},
		Shots: []domain.PromptShot{
			{
				Index: 1, StartSec: 0, EndSec: 4, Tag: "HOOK",
				Action: "Hands pour coffee into ceramic cup", Camera: "Macro close-up",
				Dialogue: "เผลอใส่บทพูดมา",
				Beats: []domain.ShotBeat{
					{Type: "action", Text: "Hands lift pot"},
					{Type: "line", Speaker: "Host", Mode: "synced", Text: "ต้องถูกลบ"},
					{Type: "sfx", Text: "steady pour into ceramic cup"},
				},
			},
		},
	}
	SanitizePlan(&p)
	if p.Shots[0].Dialogue != "" {
		t.Fatalf("expected empty dialogue, got %q", p.Shots[0].Dialogue)
	}
	if len(p.Shots[0].Beats) != 2 {
		t.Fatalf("expected line beat stripped, got %+v", p.Shots[0].Beats)
	}
	if len(p.ReferenceMappings) != 0 {
		t.Fatalf("expected @Audio1 dropped in none mode, got %+v", p.ReferenceMappings)
	}
	out := AssembleHappyWanPrompt(p)
	for _, want := range []string{
		"Strictly NO human speech",
		"No spoken words, no human voice",
		"No background music or score.",
		"{steady pour into ceramic cup}",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("assembled none-mode prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "— HOOK") {
		t.Fatalf("compiled shot header should strip marketing tag HOOK:\n%s", out)
	}
}

func TestScreenplayCharactersBeatsAndVoiceLocks(t *testing.T) {
	p := domain.VideoPromptPlan{
		SchemaVersion:        domain.PromptPlanSchemaVersion,
		Stage:                domain.PromptStageCompiled,
		PresetID:             "skit-convert",
		Archetype:            domain.ArchetypeDialogueSkit,
		VoiceMode:            domain.VoiceModeOffscreenPerson,
		VoiceAudioURL:        "https://cdn.example.com/behind.wav",
		SecondaryVoiceAudioURL: "https://cdn.example.com/host.wav",
		PerformanceDirection: "Casual, natural, no announcer style.",
		CameraGrammar:        "Single room, keep 180-degree axis.",
		Ending:               "Hold on Mai smiling toward lens, no extra lines.",
		Characters: []domain.CharacterVoiceSpec{
			{Name: "Mai", Role: "Host", OnScreen: true, Appearance: "Thai woman, 24", Voice: "bright mid-high, Thai Bangkok accent", AudioRef: "@Audio2"},
			{Name: "Friend", Role: "Behind camera", OnScreen: false, Appearance: "Off-screen", Voice: "relaxed low-mid", AudioRef: "@Audio1"},
		},
		Shots: []domain.PromptShot{
			{
				Index: 1, StartSec: 0, EndSec: 5, Tag: "PROOF",
				Action: "Mai holds shirt", Camera: "Handheld medium shot",
				Beats: []domain.ShotBeat{
					{Type: "line", Speaker: "Friend", Delivery: "teasing", Mode: "offscreen", Text: "ตัวนี้อีกแล้วเหรอ"},
					{Type: "line", Speaker: "Mai", Delivery: "smiling", Mode: "synced", Text: "ก็มันใส่สบายจริง"},
				},
			},
		},
	}
	SanitizePlan(&p)
	if p.Character == "" {
		t.Fatalf("expected Character summary auto-populated from Characters")
	}
	if p.Shots[0].Dialogue == "" {
		t.Fatalf("expected Dialogue summary synced from line beats")
	}
	out := AssembleHappyWanPrompt(p)
	for _, want := range []string{
		"9:16 vertical short-form story video",
		"Characters & Voices:",
		"Character 1 | Mai (on-screen",
		"Character 2 | Friend (off-screen",
		"Performance Direction: Casual, natural",
		"Camera Grammar: Single room",
		"Ending: Hold on Mai smiling",
		"natural Bangkok accent",
		"real candid speaker behind the camera",
		"Multi-speaker separation:",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("screenplay prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "— PROOF") {
		t.Fatalf("compiled shot header should strip marketing tag PROOF:\n%s", out)
	}
}

func TestVisualRhythmAndVisualProofAssembly(t *testing.T) {
	rhythm := domain.VideoPromptPlan{
		SchemaVersion: domain.PromptPlanSchemaVersion,
		Stage:         domain.PromptStageCompiled,
		PresetID:      "allure-dance",
		Archetype:     domain.ArchetypeVisualRhythm,
		VoiceMode:     domain.VoiceModeNone,
		SoundPolicy:   "Upbeat pop BGM driving the rhythmic cuts, no human speech.",
		Shots: []domain.PromptShot{
			{
				Index: 1, StartSec: 0, EndSec: 5,
				Action:   "Confident charismatic turn synced to the beat",
				Camera:   "Smooth tracking medium full shot",
				Dialogue: "ต้องถูกลบ",
			},
		},
	}
	SanitizePlan(&rhythm)
	if rhythm.Shots[0].Dialogue != "" {
		t.Fatalf("expected empty dialogue for allure-dance none mode, got %q", rhythm.Shots[0].Dialogue)
	}
	rhythmOut := AssembleHappyWanPrompt(rhythm)
	if !strings.Contains(rhythmOut, "9:16 vertical short-form lifestyle video") {
		t.Fatalf("expected lifestyle videoKind for visual_rhythm:\n%s", rhythmOut)
	}
	if strings.Contains(rhythmOut, "No background music or score.") {
		t.Fatalf("allure-dance with upbeat BGM should not emit no-music negative:\n%s", rhythmOut)
	}

	proof := domain.VideoPromptPlan{
		SchemaVersion: domain.PromptPlanSchemaVersion,
		Stage:         domain.PromptStageCompiled,
		PresetID:      "before-after",
		Archetype:     domain.ArchetypeVisualProof,
		VoiceMode:     domain.VoiceModeCharacter,
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 4, Action: "Raw handheld reveal", Camera: "Handheld MCU"},
		},
	}
	SanitizePlan(&proof)
	proofOut := AssembleHappyWanPrompt(proof)
	if !strings.Contains(proofOut, "9:16 vertical short-form affiliate video") {
		t.Fatalf("expected affiliate videoKind for visual_proof:\n%s", proofOut)
	}
}

func TestCastAndClipAudioSanitizerAndAssembler(t *testing.T) {
	t.Run("noSpeech keeps bgm_reference @Audio1, drops speech audios, and strips stray dialogue", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageCompiled,
			SoundPolicy:   "No background music.", // LLM mistake; bgm_reference must win
			Cast: []domain.CastMemberSpec{
				{Name: "Model", VisualSource: domain.VisualSourceAI, VoiceSource: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/model.wav"},
			},
			ClipAudio: &domain.ClipAudioSpec{
				NoSpeech: true,
				Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVocalTrack, AudioURL: "https://cdn.example.com/narr.wav"},
				BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
			},
			Shots: []domain.PromptShot{
				{
					Index: 1, StartSec: 0, EndSec: 5, Action: "Poses cleanly", Camera: "MCU",
					Dialogue: "เผลอใส่บทพูด",
					Beats:    []domain.ShotBeat{{Type: "line", Speaker: "Model", Text: "ต้องถูกลบ"}},
				},
			},
		}
		SanitizePlan(&p)
		if p.Shots[0].Dialogue != "" {
			t.Fatalf("expected stray dialogue stripped, got %q", p.Shots[0].Dialogue)
		}
		if len(p.ReferenceMappings) != 1 || p.ReferenceMappings[0].Code != "@Audio1" {
			t.Fatalf("expected only bgm_reference kept as @Audio1, got %+v", p.ReferenceMappings)
		}
		if !strings.Contains(p.ReferenceMappings[0].Role, "Background music") {
			t.Fatalf("expected @Audio1 to be BGM reference, got %+v", p.ReferenceMappings[0])
		}
		out := AssembleHappyWanPrompt(p)
		for _, want := range []string{
			"Strictly NO human speech",
			"- BGM lock (@Audio1): Use @Audio1 as BGM throughout the clip",
			"No spoken words, no human voice",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in prompt:\n%s", want, out)
			}
		}
		if strings.Contains(out, "No background music or score.") {
			t.Fatalf("bgm_reference must override hallucinated no-music negative:\n%s", out)
		}
	})

	t.Run("ordered cast + narrator + bgm=none allows flexible per-shot speech without speakingRole locks", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageCompiled,
			Cast: []domain.CastMemberSpec{
				// Even if a legacy speakingRole is present, it must NOT lock the character.
				{Name: "May", VisualSource: domain.VisualSourceSaved, ImageURL: "https://cdn.example.com/may.jpg", SpeakingRole: domain.SpeakingRoleInnerMonologue, VoiceSource: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/may.wav"},
				{Name: "Friend", VisualSource: domain.VisualSourceOffscreen, VoiceSource: domain.VoiceSourceVocalTrack, AudioURL: "https://cdn.example.com/friend.wav"},
				{Name: "Cat", VisualSource: domain.VisualSourceAI, SpeakingRole: domain.SpeakingRoleSilent, VoiceSource: domain.VoiceSourceAI},
			},
			ClipAudio: &domain.ClipAudioSpec{
				NoSpeech: false,
				Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVocalTrack, AudioURL: "https://cdn.example.com/narr.wav"},
				BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeNone},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "Scene", Camera: "MCU"}},
		}
		SanitizePlan(&p)
		if len(p.ReferenceMappings) != 3 {
			t.Fatalf("expected 3 audio mappings (@Audio1..3), got %+v", p.ReferenceMappings)
		}
		out := AssembleHappyWanPrompt(p)
		for _, want := range []string{
			"Flexible per-shot speech mode",
			"Off-screen identity lock (Friend): never show Friend's face or body on frame.",
			"Narrator VO lock: Narrator voice-over lines are off-screen studio VO",
			"- Voice timbre lock (@Audio1): Use @Audio1 for May's voice timbre only",
			"- Vocal track lock (@Audio2): When Friend speaks, use the audio track from @Audio2 directly",
			"- Vocal track lock (@Audio3): When Narrator VO speaks, use the audio track from @Audio3 directly",
			"- No background music or score.",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in prompt:\n%s", want, out)
			}
		}
		for _, forbidden := range []string{
			"Inner monologue lock (May)",
			"Silent character lock (Cat)",
		} {
			if strings.Contains(out, forbidden) {
				t.Fatalf("prompt must not emit forced speakingRole lock %q:\n%s", forbidden, out)
			}
		}
	})
}

func TestScreenplayBeatsAssemblySanitizerAndLegacyFallback(t *testing.T) {
	t.Run("simultaneous direction + line omits duplicate flat Action/Camera/Dialogue/Audio lines", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:     domain.PromptPlanSchemaVersion,
			Stage:             domain.PromptStageCompiled,
			Overview:          "Quick reveal.",
			Visual:            "Daylight cafe",
			Character:         "Mai",
			TargetDurationSec: 6,
			Shots: []domain.PromptShot{{
				Index: 1, StartSec: 0, EndSec: 6,
				Action:   "legacy action that must be ignored",
				Camera:   "legacy camera that must be ignored",
				Dialogue: "legacy dialogue that must be ignored",
				Audio:    "legacy audio that must be ignored",
				Beats: []domain.ShotBeat{
					{Type: domain.BeatTypeDirection, Text: "Upbeat music plays, then stops abruptly. Mai smiles while the camera zooms in {sparkle chime}."},
					{Type: domain.BeatTypeLine, Speaker: "Mai", Delivery: "smiling", Mode: domain.BeatModeSynced, Text: "หวานแบบฝรั่งเศสเลยเนอะ"},
					{Type: domain.BeatTypeSFX, Text: "{soft cup clink}"},
				},
			}},
		}
		SanitizePlan(&p)
		out := AssembleHappyWanPrompt(p)
		for _, want := range []string{
			"- Upbeat music plays, then stops abruptly. Mai smiles while the camera zooms in {sparkle chime}.",
			`- Mai (smiling): "หวานแบบฝรั่งเศสเลยเนอะ"`,
			"- {soft cup clink}",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("missing %q in assembled output:\n%s", want, out)
			}
		}
		for _, forbid := range []string{
			"- Action:", "- Camera:", "- Dialogue:", "- Audio:",
			"legacy action that must be ignored",
			"legacy dialogue that must be ignored",
			"{{soft cup clink}}",
		} {
			if strings.Contains(out, forbid) {
				t.Fatalf("unexpected %q in beats-mode output:\n%s", forbid, out)
			}
		}
		scenes := scenesFromShots(p.Shots, "")
		if !strings.Contains(scenes[0].VisualAction, "Upbeat music plays") || !strings.Contains(scenes[0].VisualAction, "{soft cup clink}") {
			t.Fatalf("scenesFromShots VisualAction = %q", scenes[0].VisualAction)
		}
		if !strings.Contains(scenes[0].Voiceover, "หวานแบบฝรั่งเศสเลยเนอะ") {
			t.Fatalf("scenesFromShots Voiceover = %q", scenes[0].Voiceover)
		}
	})

	t.Run("multi-speaker synced + offscreen + vo + inner_monologue formatting", func(t *testing.T) {
		cases := []struct {
			beat domain.ShotBeat
			want string
		}{
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Mai", Delivery: "warm", Mode: domain.BeatModeSynced, Text: "ลองอันนี้สิ"},
				want: `Mai (warm): "ลองอันนี้สิ"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Friend", Delivery: "curious", Mode: domain.BeatModeOffscreen, Text: "ดีจริงเหรอ"},
				want: `Friend (off-screen, curious): "ดีจริงเหรอ"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Friend", Delivery: "off-screen, teasing", Mode: domain.BeatModeOffscreen, Text: "ไม่เชื่อนะ"},
				want: `Friend (off-screen, teasing): "ไม่เชื่อนะ"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Delivery: "calm", Mode: domain.BeatModeVO, Text: "เริ่มเช้าวันใหม่"},
				want: `Narrator (VO, over visuals, calm): "เริ่มเช้าวันใหม่"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Narrator", Delivery: "VO warm", Mode: domain.BeatModeVO, Text: "ไม่ต้องเติมซ้ำ"},
				want: `Narrator (VO warm): "ไม่ต้องเติมซ้ำ"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Mai", Delivery: "soft", Mode: domain.BeatModeInnerMonologue, Text: "มันก็เข้าอยู่นะ"},
				want: `Mai (inner monologue, no lip-sync, soft): "มันก็เข้าอยู่นะ"`,
			},
			{
				beat: domain.ShotBeat{Type: domain.BeatTypeLine, Speaker: "Mai", Delivery: "inner thought", Mode: domain.BeatModeInnerMonologue, Text: "ไม่ซ้ำ"},
				want: `Mai (inner thought): "ไม่ซ้ำ"`,
			},
		}
		for _, tc := range cases {
			if got := formatBeatLine(tc.beat); got != tc.want {
				t.Errorf("formatBeatLine(%+v) = %q, want %q", tc.beat, got, tc.want)
			}
		}
	})

	t.Run("noSpeech keeps direction/action/sfx and strips line beats and Dialogue", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			ClipAudio:     &domain.ClipAudioSpec{NoSpeech: true},
			Shots: []domain.PromptShot{{
				Index: 1, StartSec: 0, EndSec: 4, Dialogue: "stale",
				Beats: []domain.ShotBeat{
					{Type: domain.BeatTypeDirection, Text: "Opens box slowly"},
					{Type: domain.BeatTypeLine, Speaker: "Mai", Mode: domain.BeatModeSynced, Text: "ต้องลบ"},
					{Type: domain.BeatTypeAction, Text: "Lifts lid"},
					{Type: domain.BeatTypeSFX, Text: "cardboard slide"},
				},
			}},
		}
		SanitizePlan(&p)
		if p.Shots[0].Dialogue != "" {
			t.Fatalf("Dialogue not cleared: %q", p.Shots[0].Dialogue)
		}
		if len(p.Shots[0].Beats) != 3 {
			t.Fatalf("beats = %+v, want 3 non-line beats kept", p.Shots[0].Beats)
		}
		out := AssembleHappyWanPrompt(p)
		if strings.Contains(out, "ต้องลบ") || !strings.Contains(out, "- {cardboard slide}") {
			t.Fatalf("unexpected assembled output:\n%s", out)
		}
	})

	t.Run("duration expands from line beats when Dialogue is empty and clamps @ImageN/@VideoN in beats", func(t *testing.T) {
		line110 := strings.Repeat("ก", 110) // ceil(110/11) = 10s
		p := domain.VideoPromptPlan{
			SchemaVersion:     domain.PromptPlanSchemaVersion,
			ReferenceCount:    1,
			TargetDurationSec: 5,
			VideoReferences:   []domain.VideoReference{{URL: "https://cdn.example.com/v.mp4", StartSec: 0, EndSec: 3, Purpose: "demo_action"}},
			Shots: []domain.PromptShot{
				{
					Index: 1, StartSec: 0, EndSec: 4,
					Beats: []domain.ShotBeat{
						{Type: domain.BeatTypeDirection, Text: "Holds @Image5 following @Video9"},
						{Type: domain.BeatTypeLine, Speaker: "Mai", Mode: domain.BeatModeSynced, Text: line110},
					},
				},
				{
					Index: 2, StartSec: 4, EndSec: 6,
					Beats: []domain.ShotBeat{
						{Type: domain.BeatTypeLine, Speaker: "Mai", Mode: domain.BeatModeSynced, Text: "ดูนะ @Image4 @Video8"},
					},
				},
			},
		}
		SanitizePlan(&p)
		if p.Shots[0].EndSec != 10 {
			t.Fatalf("shot 1 endSec = %.1f, want 10.0", p.Shots[0].EndSec)
		}
		if p.Shots[0].Beats[0].Text != "Holds @Image1 following @Video1" {
			t.Fatalf("direction beat tags not clamped: %q", p.Shots[0].Beats[0].Text)
		}
		if p.Shots[1].Beats[0].Text != "ดูนะ @Image1 @Video1" {
			t.Fatalf("line beat tags not clamped: %q", p.Shots[1].Beats[0].Text)
		}
	})

	t.Run("legacy flat shot without beats keeps Action/Camera/Dialogue/Audio format", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Overview:      "Legacy clip",
			Visual:        "Room",
			Character:     "Host",
			Shots: []domain.PromptShot{{
				Index: 1, StartSec: 0, EndSec: 5,
				Action: "Picks up item", Camera: "MCU", Dialogue: "สวัสดี", Audio: "room tone",
			}},
		}
		out := AssembleHappyWanPrompt(p)
		for _, want := range []string{"- Action: Picks up item", "- Camera: MCU", "- Dialogue: สวัสดี", "- Audio: room tone"} {
			if !strings.Contains(out, want) {
				t.Fatalf("legacy output missing %q:\n%s", want, out)
			}
		}
	})
}

func TestEnforceCastTraitMappings(t *testing.T) {
	t.Run("thai storyboard enforces selected body retain and unselected hair plus clothes ignore", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			Stage:          domain.PromptStageStoryboard,
			ReferenceCount: 2,
			Cast: []domain.CastMemberSpec{
				{
					Name:            "สาวอวบ",
					VisualSource:    domain.VisualSourceSaved,
					ImageURL:        "https://cdn.example.com/char.png",
					ReferenceTraits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitBody},
				},
			},
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Image1", Role: "ภาพสินค้า", Retain: "กระโปรงลายจุด", Ignore: "พื้นหลังร้าน"},
				{Code: "@Image2", Role: "ภาพอ้างอิงตัวละครสาวอวบ", Retain: "ใบหน้า ตาสีน้ำตาล ผมสีน้ำตาลหน้าม้า", Ignore: "พื้นหลังสตูดิโอสีขาว"},
			},
		}

		EnforceCastTraitMappings(&p)

		charMap := p.ReferenceMappings[1]
		if !strings.Contains(charMap.Retain, "รูปร่างและสัดส่วนจริง") {
			t.Fatalf("@Image2 Retain missing body trait: %q", charMap.Retain)
		}
		if !strings.Contains(charMap.Ignore, "ทรงผมเดิมในรูปตัวละคร") {
			t.Fatalf("@Image2 Ignore missing unselected hair trait: %q", charMap.Ignore)
		}
		if !strings.Contains(charMap.Ignore, "เสื้อผ้าเดิมในรูปตัวละคร") {
			t.Fatalf("@Image2 Ignore missing original clothes exclusion: %q", charMap.Ignore)
		}
		if p.ReferenceMappings[0].Retain != "กระโปรงลายจุด" || p.ReferenceMappings[0].Ignore != "พื้นหลังร้าน" {
			t.Fatalf("@Image1 product mapping should stay untouched: %+v", p.ReferenceMappings[0])
		}
	})

	t.Run("compiled english stage appends English trait clauses and creates missing entry", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			Stage:          domain.PromptStageCompiled,
			ReferenceCount: 2,
			Cast: []domain.CastMemberSpec{
				{
					Name:            "Curvy model",
					VisualSource:    domain.VisualSourceSaved,
					ImageURL:        "https://cdn.example.com/char.png",
					ReferenceTraits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitBody},
				},
			},
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Image1", Role: "Product", Retain: "Blue skirt", Ignore: "Background"},
			},
		}

		EnforceCastTraitMappings(&p)

		if len(p.ReferenceMappings) != 2 {
			t.Fatalf("expected @Image2 entry appended, got %+v", p.ReferenceMappings)
		}
		charMap := p.ReferenceMappings[1]
		for _, want := range []string{"facial structure and identity", "real body shape and proportions"} {
			if !strings.Contains(charMap.Retain, want) {
				t.Fatalf("compiled Retain missing %q: %q", want, charMap.Retain)
			}
		}
		for _, want := range []string{"original hairstyle in character reference", "original outfit/clothing on the character reference"} {
			if !strings.Contains(charMap.Ignore, want) {
				t.Fatalf("compiled Ignore missing %q: %q", want, charMap.Ignore)
			}
		}
	})

	t.Run("scene image does not shift character @Image index", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			Stage:          domain.PromptStageStoryboard,
			ReferenceCount: 3, // 1 product + 1 char + 1 scene
			SceneImageURL:  "https://cdn.example.com/scene.jpg",
			Cast: []domain.CastMemberSpec{
				{
					Name:            "Mint",
					VisualSource:    domain.VisualSourceSaved,
					ImageURL:        "https://cdn.example.com/char.png",
					ReferenceTraits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitBody},
				},
			},
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Image1", Role: "Product", Retain: "Dress", Ignore: "Store bg"},
				{Code: "@Image2", Role: "Character", Retain: "Face", Ignore: "Studio bg"},
				{Code: "@Image3", Role: "Scene", Retain: "Cafe", Ignore: "People"},
			},
		}

		EnforceCastTraitMappings(&p)

		if !strings.Contains(p.ReferenceMappings[1].Retain, "รูปร่างและสัดส่วนจริง") {
			t.Fatalf("expected @Image2 character mapping enriched, got %+v", p.ReferenceMappings)
		}
		if p.ReferenceMappings[2].Retain != "Cafe" {
			t.Fatalf("@Image3 scene mapping should stay untouched: %+v", p.ReferenceMappings[2])
		}
	})
}

func TestSanitizePlanLeanStage1Backfill(t *testing.T) {
	t.Run("lean plan with cast, product edits, and scene validates with deterministic backfill", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:     domain.PromptPlanSchemaVersion,
			ProjectID:         "p-lean",
			Revision:          1,
			Status:            "draft",
			Stage:             domain.PromptStageStoryboard,
			Overview:          "รีวิวเดรสในคาเฟ่แสงบ่าย",
			Visual:            "แสงธรรมชาติอุ่นในคาเฟ่ริมหน้าต่าง",
			VoiceDirection:    "เป็นกันเอง สดใส สำเนียงกรุงเทพ",
			ReferenceCount:    4, // 2 products + 1 cast image + 1 scene
			ProductImageEdits: []string{domain.ProductImageEditCropHead, domain.ProductImageEditBlurFace},
			SceneImageURL:     "https://cdn.example.com/cafe.jpg",
			Cast: []domain.CastMemberSpec{
				{
					Name:            "เมย์",
					VisualSource:    domain.VisualSourceSaved,
					ImageURL:        "https://cdn.example.com/may.jpg",
					ReferenceTraits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitBody},
					VoiceSource:     domain.VoiceSourceVoiceReference,
					AudioURL:        "https://cdn.example.com/may.wav",
				},
				{
					Name:         "เพื่อน",
					VisualSource: domain.VisualSourceOffscreen,
					VoiceSource:  domain.VoiceSourceVocalTrack,
					AudioURL:     "https://cdn.example.com/friend.wav",
				},
			},
			Characters: []domain.CharacterVoiceSpec{
				{Name: "เมย์", OnScreen: true, Voice: "โทนกลางสดใส"},
				{Name: "เพื่อน", OnScreen: false, Voice: "โทนต่ำกันเอง"},
			},
			Shots: []domain.PromptShot{
				{
					Index: 1, StartSec: 0, EndSec: 5, Tag: "OPEN",
					Beats: []domain.ShotBeat{
						{Type: domain.BeatTypeDirection, Text: "เมย์หมุนตัวโชว์เดรส @Image1 ในคาเฟ่ @Image4"},
						{Type: domain.BeatTypeLine, Speaker: "เมย์", Mode: domain.BeatModeSynced, Text: "ทรงสวยใส่สบายมาก"},
					},
				},
			},
		}

		SanitizePlan(&p)
		EnforceCastTraitMappings(&p)
		p.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(p))

		if err := p.Validate(); err != nil {
			t.Fatalf("lean plan failed Validate(): %v", err)
		}
		if strings.TrimSpace(p.Character) == "" || !strings.Contains(p.Character, "เมย์") {
			t.Fatalf("Character not backfilled from Characters: %q", p.Character)
		}
		if p.Characters[0].ImageRef != "@Image3" || p.Characters[0].AudioRef != "@Audio1" {
			t.Fatalf("unexpected backfilled refs for on-screen cast: %+v", p.Characters[0])
		}
		if p.Characters[1].ImageRef != "" || p.Characters[1].AudioRef != "@Audio2" {
			t.Fatalf("unexpected backfilled refs for off-screen cast: %+v", p.Characters[1])
		}

		byCode := map[string]domain.ReferenceMapping{}
		for _, m := range p.ReferenceMappings {
			byCode[m.Code] = m
		}
		if _, ok := byCode["@Image1"]; !ok || !strings.Contains(byCode["@Image1"].Ignore, "ขอบบนที่ครอป") {
			t.Fatalf("@Image1 missing crop_head ignore hint: %+v", byCode["@Image1"])
		}
		if _, ok := byCode["@Image2"]; !ok || !strings.Contains(byCode["@Image2"].Ignore, "ใบหน้านางแบบที่เบลอ") {
			t.Fatalf("@Image2 missing blur_face ignore hint: %+v", byCode["@Image2"])
		}
		if _, ok := byCode["@Image3"]; !ok || !strings.Contains(byCode["@Image3"].Retain, "รูปร่างและสัดส่วนจริง") {
			t.Fatalf("@Image3 missing cast trait mapping: %+v", byCode["@Image3"])
		}
		if _, ok := byCode["@Image4"]; !ok || !strings.Contains(byCode["@Image4"].Role, "ฉาก") {
			t.Fatalf("@Image4 missing deterministic scene mapping: %+v", byCode["@Image4"])
		}
	})

	t.Run("character fallback uses Cast when Characters empty and hands-only fallback when both empty", func(t *testing.T) {
		withCast := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageStoryboard,
			Cast: []domain.CastMemberSpec{
				{Name: "มินต์", VisualSource: domain.VisualSourceSaved},
				{Name: "เพื่อน", VisualSource: domain.VisualSourceOffscreen},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 4, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show item"}}}},
		}
		SanitizePlan(&withCast)
		if withCast.Character != "มินต์ (saved) | เพื่อน (offscreen)" {
			t.Fatalf("Character from Cast = %q", withCast.Character)
		}

		handsOnlyTH := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageStoryboard,
			Shots:         []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 4, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show item"}}}},
		}
		SanitizePlan(&handsOnlyTH)
		if !strings.Contains(handsOnlyTH.Character, "เน้นสินค้า") {
			t.Fatalf("hands-only TH fallback = %q", handsOnlyTH.Character)
		}

		handsOnlyEN := domain.VideoPromptPlan{
			SchemaVersion: domain.PromptPlanSchemaVersion,
			Stage:         domain.PromptStageCompiled,
			Shots:         []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 4, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show item"}}}},
		}
		SanitizePlan(&handsOnlyEN)
		if !strings.Contains(handsOnlyEN.Character, "Product-focused") {
			t.Fatalf("hands-only EN fallback = %q", handsOnlyEN.Character)
		}
	})

	t.Run("does not overwrite existing referenceMappings or honor noSpeech audio backfill", func(t *testing.T) {
		p := domain.VideoPromptPlan{
			SchemaVersion:  domain.PromptPlanSchemaVersion,
			Stage:          domain.PromptStageStoryboard,
			ReferenceCount: 2,
			ClipAudio:      &domain.ClipAudioSpec{NoSpeech: true},
			Cast: []domain.CastMemberSpec{
				{Name: "May", VisualSource: domain.VisualSourceAI, VoiceSource: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/may.wav"},
			},
			Characters: []domain.CharacterVoiceSpec{
				{Name: "May", OnScreen: true},
			},
			ReferenceMappings: []domain.ReferenceMapping{
				{Code: "@Image1", Role: "Custom role", Retain: "Custom retain", Ignore: "Custom ignore"},
			},
			Shots: []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 4, Beats: []domain.ShotBeat{{Type: "direction", Text: "Hold @Image1"}}}},
		}
		SanitizePlan(&p)
		if p.ReferenceMappings[0].Role != "Custom role" || p.ReferenceMappings[0].Retain != "Custom retain" || p.ReferenceMappings[0].Ignore != "Custom ignore" {
			t.Fatalf("existing @Image1 mapping was overwritten: %+v", p.ReferenceMappings[0])
		}
		if len(p.ReferenceMappings) != 2 || p.ReferenceMappings[1].Code != "@Image2" {
			t.Fatalf("expected missing @Image2 backfilled without disturbing @Image1: %+v", p.ReferenceMappings)
		}
		if p.Characters[0].AudioRef != "" {
			t.Fatalf("noSpeech plan must not backfill AudioRef: %+v", p.Characters[0])
		}
	})
}
