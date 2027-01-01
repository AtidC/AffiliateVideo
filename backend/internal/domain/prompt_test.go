package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validPlan() VideoPromptPlan {
	return VideoPromptPlan{
		SchemaVersion: PromptPlanSchemaVersion,
		ProjectID:     "p1",
		Revision:      1,
		Product:       ProductFacts{Facts: []string{"title: Serum"}, Unknown: []string{"brand"}},
		Overview:      "โมเมนต์เช้าที่ดูแลตัวเองด้วยเซรั่ม",
		Character:     "natural look",
		Visual:        "warm bedroom light",
		VideoPrompt:   "[OVERVIEW]\n9:16 vertical short-form affiliate video (5s total, 1 shots, generate_audio enabled).",
		Shots: []PromptShot{{
			Index:    1,
			StartSec: 0,
			EndSec:   5,
			Tag:      "HOOK",
			Action:   "open curtain and pick up the serum bottle",
			Camera:   "medium close-up, slow push-in",
			Dialogue: "เช้าที่ดี เริ่มจากการดูแลตัวเอง",
			Audio:    "soft morning ambience",
		}},
		Status:    "draft",
		CreatedAt: time.Now().UTC(),
	}
}

func validLegacyPlan() VideoPromptPlan {
	return VideoPromptPlan{
		SchemaVersion: LegacyPromptPlanSchemaVersion,
		ProjectID:     "p1",
		Revision:      1,
		Product:       ProductFacts{Facts: []string{"title: Serum"}, Unknown: []string{"brand"}},
		Audience:      "working adults",
		Concept:       "morning routine",
		Character:     "natural look",
		Visual:        "warm bedroom light",
		Hook:          "start your morning",
		Script:        "script",
		Audio:         "acoustic",
		CTA:           "see details",
		Rationale:     "routine fits the product",
		VideoPrompt:   "produce a physically plausible 9:16 product reel",
		Scenes: []StoryboardScene{{
			SceneID:         "scene-01",
			DurationSeconds: 5,
			Purpose:         "hook",
			VisualAction:    "open curtain",
			Camera:          "medium close-up",
			Voiceover:       "morning",
			OnScreenText:    "problem",
			R2VPrompt:       "product on table",
		}},
		Status:    "draft",
		CreatedAt: time.Now().UTC(),
	}
}

func TestVideoPromptPlanValid(t *testing.T) {
	if err := validPlan().Validate(); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
}

func TestLegacyVideoPromptPlanValid(t *testing.T) {
	if err := validLegacyPlan().Validate(); err != nil {
		t.Fatalf("valid legacy plan rejected: %v", err)
	}
}

// v2.0 must not require the legacy v1.4 fields.
func TestV2PlanDoesNotRequireLegacyFields(t *testing.T) {
	p := validPlan()
	p.Audience = ""
	p.Hook = ""
	p.Script = ""
	p.Audio = ""
	p.CTA = ""
	p.Rationale = ""
	p.Scenes = nil
	if err := p.Validate(); err != nil {
		t.Fatalf("v2.0 plan without legacy fields rejected: %v", err)
	}
}

func TestVideoPromptPlanValidationErrors(t *testing.T) {
	cases := map[string]func(*VideoPromptPlan){
		"wrong schema version": func(p *VideoPromptPlan) { p.SchemaVersion = "1.3" },
		"missing project":      func(p *VideoPromptPlan) { p.ProjectID = "" },
		"missing overview":     func(p *VideoPromptPlan) { p.Overview = ""; p.Concept = "" },
		"missing visual":       func(p *VideoPromptPlan) { p.Visual = "" },
		"missing character":    func(p *VideoPromptPlan) { p.Character = "" },
		"missing video prompt": func(p *VideoPromptPlan) { p.VideoPrompt = "" },
		"no shots":             func(p *VideoPromptPlan) { p.Shots = nil },
		"bad shot index":       func(p *VideoPromptPlan) { p.Shots[0].Index = 0 },
		"negative start":       func(p *VideoPromptPlan) { p.Shots[0].StartSec = -1 },
		"bad shot timing":      func(p *VideoPromptPlan) { p.Shots[0].EndSec = p.Shots[0].StartSec },
		"missing shot action":  func(p *VideoPromptPlan) { p.Shots[0].Action = "" },
		"missing shot camera":  func(p *VideoPromptPlan) { p.Shots[0].Camera = "" },
		"bad status":           func(p *VideoPromptPlan) { p.Status = "published" },
	}
	for name, mutate := range cases {
		p := validPlan()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestLegacyVideoPromptPlanValidationErrors(t *testing.T) {
	cases := map[string]func(*VideoPromptPlan){
		"missing audience":     func(p *VideoPromptPlan) { p.Audience = "" },
		"missing concept":      func(p *VideoPromptPlan) { p.Concept = "" },
		"missing hook":         func(p *VideoPromptPlan) { p.Hook = "" },
		"missing script":       func(p *VideoPromptPlan) { p.Script = "" },
		"missing audio":        func(p *VideoPromptPlan) { p.Audio = "" },
		"missing cta":          func(p *VideoPromptPlan) { p.CTA = "" },
		"missing rationale":    func(p *VideoPromptPlan) { p.Rationale = "" },
		"missing video prompt": func(p *VideoPromptPlan) { p.VideoPrompt = "" },
		"no scenes":            func(p *VideoPromptPlan) { p.Scenes = nil },
		"bad scene id":         func(p *VideoPromptPlan) { p.Scenes[0].SceneID = "scene-1" },
		"duration too short":   func(p *VideoPromptPlan) { p.Scenes[0].DurationSeconds = 1 },
		"duration too long":    func(p *VideoPromptPlan) { p.Scenes[0].DurationSeconds = 46 },
		"missing r2v prompt":   func(p *VideoPromptPlan) { p.Scenes[0].R2VPrompt = "" },
		"bad status":           func(p *VideoPromptPlan) { p.Status = "published" },
	}
	for name, mutate := range cases {
		p := validLegacyPlan()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestVideoPromptPlanMatchesContractSchema(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "creative-plan.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			SchemaVersion struct {
				Const string `json:"const"`
			} `json:"schemaVersion"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema.Properties.SchemaVersion.Const != PromptPlanSchemaVersion {
		t.Fatalf("schema const %q != domain %q", schema.Properties.SchemaVersion.Const, PromptPlanSchemaVersion)
	}
}

func TestResolveArchetype(t *testing.T) {
	cases := []struct {
		presetID  string
		archetype string
		want      string
	}{
		// Explicit archetype values win.
		{"unboxing-asmr", "presenter", ArchetypePresenter},
		{"", "visual_proof", ArchetypeVisualProof},
		{"", "VISUAL_ASMR", ArchetypeVisualASMR},
		{"", " visual_rhythm ", ArchetypeVisualRhythm},
		{"", "dialogue_skit", ArchetypeDialogueSkit},
		{"", "narrated_story", ArchetypeNarratedStory},
		// 9 v2.2 presets.
		// Active 7 affiliate presets.
		{"product-demo", "", ArchetypeVisualProof},
		{"before-after", "", ArchetypeVisualProof},
		{"pov-review", "", ArchetypePresenter},
		{"tryon-fit", "", ArchetypeVisualProof},
		{"problem-compare", "", ArchetypePresenter},
		{"unboxing-asmr", "", ArchetypeVisualASMR},
		{"allure-dance", "", ArchetypeVisualRhythm},
		// Legacy presets retained for older D1 plans.
		{"emotional-drama", "", ArchetypeDialogueSkit},
		{"relatable-comedy", "", ArchetypeDialogueSkit},
		{"lifestyle-grwm", "", ArchetypeNarratedStory},
		{"edutainment-tips", "", ArchetypePresenter},
		// Legacy presets.
		{"presenter-solve", "", ArchetypePresenter},
		{"solve-in-3s", "", ArchetypePresenter},
		{"life-hack-value", "", ArchetypePresenter},
		{"hands-asmr-proof", "", ArchetypeVisualASMR},
		{"hands-on-proof", "", ArchetypeVisualASMR},
		{"asmr-aesthetic", "", ArchetypeVisualASMR},
		{"food-craving-taste", "", ArchetypeVisualASMR},
		{"skit-convert", "", ArchetypeDialogueSkit},
		{"mini-drama-series", "", ArchetypeDialogueSkit},
		{"comedy-punchline", "", ArchetypeDialogueSkit},
		{"pov-story", "", ArchetypeNarratedStory},
		{"daily-pov", "", ArchetypeNarratedStory},
		// Fallback.
		{"", "", ArchetypePresenter},
		{"unknown-preset", "unknown-arch", ArchetypePresenter},
	}
	for _, tc := range cases {
		if got := ResolveArchetype(tc.presetID, tc.archetype); got != tc.want {
			t.Errorf("ResolveArchetype(%q, %q) = %q, want %q", tc.presetID, tc.archetype, got, tc.want)
		}
	}
}

func TestResolveModelTier(t *testing.T) {
	cases := []struct {
		presetID  string
		archetype string
		want      int
	}{
		// Active Tier 1
		{"product-demo", "", 1},
		{"before-after", "", 1},
		{"tryon-fit", "", 1},
		{"unboxing-asmr", "", 1},
		{"allure-dance", "", 1},
		// Active Tier 2
		{"pov-review", "", 2},
		{"problem-compare", "", 2},
		// Legacy Tier 2 & 3 retained for older D1 plans
		{"lifestyle-grwm", "", 2},
		{"edutainment-tips", "", 2},
		{"emotional-drama", "", 3},
		{"relatable-comedy", "", 3},
		// Legacy mappings
		{"presenter-solve", "", 1},
		{"hands-asmr-proof", "", 1},
		{"pov-story", "", 2},
		{"daily-pov", "", 2},
		{"skit-convert", "", 3},
		{"mini-drama-series", "", 3},
		{"comedy-punchline", "", 3},
		// Archetype-only fallbacks
		{"", "presenter", 1},
		{"", "visual_proof", 1},
		{"", "visual_asmr", 1},
		{"", "visual_rhythm", 1},
		{"", "narrated_story", 2},
		{"", "dialogue_skit", 3},
		{"", "", 1},
	}
	for _, tc := range cases {
		if got := ResolveModelTier(tc.presetID, tc.archetype); got != tc.want {
			t.Errorf("ResolveModelTier(%q, %q) = %d, want %d", tc.presetID, tc.archetype, got, tc.want)
		}
	}
}

func TestValidateCastAndClipAudio(t *testing.T) {
	validCast := []CastMemberSpec{
		{
			ID: "c1", Name: "น้องเมย์", VisualSource: VisualSourceSaved,
			CharacterID: "char-1", ImageURL: "https://cdn.example.com/may.jpg",
			VoiceSource: VoiceSourceVoiceReference,
			AudioURL:    "https://cdn.example.com/may.wav",
		},
		{
			ID: "c2", Name: "คนหลังกล้อง", VisualSource: VisualSourceOffscreen,
			VoiceSource: VoiceSourceVocalTrack,
			AudioURL:    "https://cdn.example.com/behind.wav",
		},
		{
			// Legacy speakingRole omitted and voiceSource empty are accepted for backward compatibility.
			ID: "c3", Name: "เพื่อน", VisualSource: VisualSourceAI,
		},
	}
	validCA := &ClipAudioSpec{
		NoSpeech: false,
		Narrator: NarratorAudioSpec{Enabled: true, Source: VoiceSourceAI, VoiceTraits: "หญิงวัย 25 เสียงใส"},
		BGM:      BGMAudioSpec{Mode: BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
	}
	if err := ValidateCastAndClipAudio(validCast, validCA); err != nil {
		t.Fatalf("expected valid cast + clipAudio, got %v", err)
	}
	if err := ValidateCastAndClipAudio(nil, nil); err != nil {
		t.Fatalf("expected empty cast + nil clipAudio valid, got %v", err)
	}

	// Legacy speakingRole value is accepted/ignored rather than rejected.
	if err := ValidateCastAndClipAudio([]CastMemberSpec{
		{Name: "legacy", VisualSource: VisualSourceOffscreen, SpeakingRole: SpeakingRoleSynced, VoiceSource: VoiceSourceAI},
	}, nil); err != nil {
		t.Fatalf("expected legacy speakingRole ignored, got %v", err)
	}

	fiveCast := append(
		append([]CastMemberSpec{}, validCast...),
		CastMemberSpec{Name: "c4", VisualSource: VisualSourceAI},
		CastMemberSpec{Name: "c5", VisualSource: VisualSourceAI},
	)
	if err := ValidateCastAndClipAudio(fiveCast, validCA); err != nil {
		t.Fatalf("expected 5 cast members valid, got %v", err)
	}

	cases := map[string]func() ([]CastMemberSpec, *ClipAudioSpec){
		"6 cast rejected": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return append(append([]CastMemberSpec{}, fiveCast...), CastMemberSpec{
				Name: "extra", VisualSource: VisualSourceAI,
			}), nil
		},
		"invalid visualSource": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return []CastMemberSpec{{Name: "a", VisualSource: "avatar", VoiceSource: VoiceSourceAI}}, nil
		},
		"invalid voiceSource": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return []CastMemberSpec{{Name: "a", VisualSource: VisualSourceAI, VoiceSource: "clone"}}, nil
		},
		"non-https imageUrl": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return []CastMemberSpec{{Name: "a", VisualSource: VisualSourceUpload, ImageURL: "http://insecure.example.com/a.jpg", VoiceSource: VoiceSourceAI}}, nil
		},
		"non-https audioUrl": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return []CastMemberSpec{{Name: "a", VisualSource: VisualSourceAI, VoiceSource: VoiceSourceVocalTrack, AudioURL: "http://insecure.example.com/a.wav"}}, nil
		},
		"invalid narrator source": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return nil, &ClipAudioSpec{Narrator: NarratorAudioSpec{Enabled: true, Source: "bad"}, BGM: BGMAudioSpec{Mode: BGMModeAI}}
		},
		"invalid bgm mode": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return nil, &ClipAudioSpec{Narrator: NarratorAudioSpec{Enabled: false}, BGM: BGMAudioSpec{Mode: "loud"}}
		},
		"non-https bgm audioUrl": func() ([]CastMemberSpec, *ClipAudioSpec) {
			return nil, &ClipAudioSpec{BGM: BGMAudioSpec{Mode: BGMModeBGMReference, AudioURL: "ftp://example.com/bgm.wav"}}
		},
	}
	for name, build := range cases {
		cast, ca := build()
		if err := ValidateCastAndClipAudio(cast, ca); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestDeriveVoiceModeAndHelpersFromCast(t *testing.T) {
	if got := DeriveVoiceModeFromCast(nil, nil); got != "" {
		t.Fatalf("empty = %q, want empty", got)
	}
	if got := DeriveVoiceModeFromCast(
		[]CastMemberSpec{{Name: "A", VisualSource: VisualSourceAI, SpeakingRole: SpeakingRoleSilent}},
		&ClipAudioSpec{NoSpeech: true, Narrator: NarratorAudioSpec{Enabled: true, Source: VoiceSourceAI}, BGM: BGMAudioSpec{Mode: BGMModeBGMReference, AudioURL: "https://cdn.example.com/b.wav"}},
	); got != VoiceModeNone {
		t.Fatalf("noSpeech = %q, want none", got)
	}
	if !IsNoSpeech(&ClipAudioSpec{NoSpeech: true, BGM: BGMAudioSpec{Mode: BGMModeBGMReference, AudioURL: "https://cdn.example.com/b.wav"}}) {
		t.Fatal("expected IsNoSpeech true even with bgm_reference")
	}
	if IsNoSpeech(&ClipAudioSpec{NoSpeech: false}) {
		t.Fatal("expected IsNoSpeech false")
	}
	// On-screen character with deprecated speakingRole=silent still derives character when noSpeech=false.
	if got := DeriveVoiceModeFromCast(
		[]CastMemberSpec{{Name: "A", VisualSource: VisualSourceAI, SpeakingRole: SpeakingRoleSilent}},
		&ClipAudioSpec{NoSpeech: false, Narrator: NarratorAudioSpec{Enabled: false}, BGM: BGMAudioSpec{Mode: BGMModeAI}},
	); got != VoiceModeCharacter {
		t.Fatalf("on-screen without noSpeech = %q, want character", got)
	}
	if got := DeriveVoiceModeFromCast(
		nil,
		&ClipAudioSpec{NoSpeech: false, Narrator: NarratorAudioSpec{Enabled: true, Source: VoiceSourceAI}, BGM: BGMAudioSpec{Mode: BGMModeAI}},
	); got != VoiceModeNarrator {
		t.Fatalf("narrator only = %q, want narrator", got)
	}
	if got := DeriveVoiceModeFromCast(
		[]CastMemberSpec{{Name: "Behind", VisualSource: VisualSourceOffscreen, VoiceSource: VoiceSourceAI}},
		&ClipAudioSpec{Narrator: NarratorAudioSpec{Enabled: false}, BGM: BGMAudioSpec{Mode: BGMModeAI}},
	); got != VoiceModeOffscreenPerson {
		t.Fatalf("offscreen only = %q, want offscreen_person", got)
	}
	if got := DeriveVoiceModeFromCast(
		[]CastMemberSpec{},
		&ClipAudioSpec{NoSpeech: false, Narrator: NarratorAudioSpec{Enabled: false}, BGM: BGMAudioSpec{Mode: BGMModeAI}},
	); got != VoiceModeOffscreenPerson {
		t.Fatalf("empty cast without noSpeech = %q, want offscreen_person", got)
	}
	if got := DeriveVoiceModeFromCast(
		[]CastMemberSpec{
			{Name: "May", VisualSource: VisualSourceSaved, ImageURL: "https://cdn.example.com/may.jpg", VoiceSource: VoiceSourceAI},
			{Name: "Behind", VisualSource: VisualSourceOffscreen, ImageURL: "https://cdn.example.com/ignored.jpg", VoiceSource: VoiceSourceAI},
		},
		nil,
	); got != VoiceModeCharacter {
		t.Fatalf("on-screen + offscreen = %q, want character", got)
	}
	if cnt := CountCastImageRefs([]CastMemberSpec{
		{VisualSource: VisualSourceSaved, ImageURL: "https://cdn.example.com/1.jpg"},
		{VisualSource: VisualSourceOffscreen, ImageURL: "https://cdn.example.com/ignored.jpg"},
		{VisualSource: VisualSourceUpload, ImageURL: "https://cdn.example.com/2.jpg"},
	}); cnt != 2 {
		t.Fatalf("CountCastImageRefs = %d, want 2", cnt)
	}
	if !BGMDisallowsMusic(&ClipAudioSpec{BGM: BGMAudioSpec{Mode: BGMModeNone}}) {
		t.Fatal("expected BGMDisallowsMusic true")
	}
}

func TestValidateCastVisualTraitsAndReferenceTraits(t *testing.T) {
	// Valid visualTraits (exact 300 Thai runes) and valid referenceTraits.
	thai300 := strings.Repeat("ก", 300)
	if err := ValidateCastAndClipAudio([]CastMemberSpec{
		{Name: "AI", VisualSource: VisualSourceAI, VisualTraits: "  " + thai300 + "  ", VoiceSource: VoiceSourceAI},
		{Name: "Saved", VisualSource: VisualSourceSaved, ImageURL: "https://cdn.example.com/a.jpg", ReferenceTraits: []string{"face", "HAIR", " body "}, VoiceSource: VoiceSourceAI},
		{Name: "Legacy", VisualSource: VisualSourceUpload, ImageURL: "https://cdn.example.com/b.jpg", VoiceSource: VoiceSourceAI},
	}, nil); err != nil {
		t.Fatalf("expected valid visualTraits & referenceTraits, got %v", err)
	}

	// Reject 301 multi-byte Thai runes in visualTraits.
	thai301 := strings.Repeat("ก", 301)
	if err := ValidateCastAndClipAudio([]CastMemberSpec{
		{Name: "AI", VisualSource: VisualSourceAI, VisualTraits: thai301, VoiceSource: VoiceSourceAI},
	}, nil); err == nil || err.Error() != "cast visualTraits must not exceed 300 characters" {
		t.Fatalf("expected 300-char visualTraits error, got %v", err)
	}

	// Reject invalid referenceTraits values.
	for _, bad := range [][]string{{"skin"}, {"face", "voice"}, {""}} {
		if err := ValidateCastAndClipAudio([]CastMemberSpec{
			{Name: "Saved", VisualSource: VisualSourceSaved, ImageURL: "https://cdn.example.com/a.jpg", ReferenceTraits: bad, VoiceSource: VoiceSourceAI},
		}, nil); err == nil {
			t.Errorf("expected invalid referenceTraits %v rejected", bad)
		}
	}
}

func TestValidateV2ScreenplayBeats(t *testing.T) {
	p := validPlan()
	p.Shots = []PromptShot{{
		Index:    1,
		StartSec: 0,
		EndSec:   5,
		Beats: []ShotBeat{
			{Type: BeatTypeDirection, Text: "Music playing, subject smiles while camera zooms in {sparkle chime}."},
			{Type: BeatTypeLine, Speaker: "Mai", Delivery: "smiling", Mode: BeatModeSynced, Text: "หวานแบบฝรั่งเศสเลยเนอะ"},
			{Type: "  ACTION ", Text: "legacy action type still accepted"},
			{Type: "sfx", Text: "soft tap"},
			{Type: BeatTypeLine, Speaker: "Friend", Mode: BeatModeOffscreen, Text: "จริงดิ"},
			{Type: BeatTypeLine, Speaker: "Narrator", Mode: BeatModeVO, Text: "เสียงบรรยายคลอภาพ"},
			{Type: BeatTypeLine, Speaker: "Mai", Mode: " INNER_MONOLOGUE ", Text: "คิดในใจเงียบ ๆ"},
		},
	}}
	if err := p.Validate(); err != nil {
		t.Fatalf("valid beats-only shot rejected: %v", err)
	}

	cases := map[string]ShotBeat{
		"invalid beat type": {Type: "camera", Text: "zoom in"},
		"empty beat type":   {Type: "", Text: "zoom in"},
		"invalid beat mode": {Type: BeatTypeLine, Mode: "whisper", Text: "สวัสดี"},
		"empty beat text":   {Type: BeatTypeDirection, Text: "   "},
		"empty line text":   {Type: BeatTypeLine, Mode: BeatModeSynced, Text: ""},
	}
	for name, badBeat := range cases {
		bp := validPlan()
		bp.Shots = []PromptShot{{
			Index:    1,
			StartSec: 0,
			EndSec:   5,
			Beats:    []ShotBeat{badBeat},
		}}
		if err := bp.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}

	// Legacy shot with action + camera and no beats stays valid.
	legacy := validPlan()
	legacy.Shots[0].Beats = nil
	if err := legacy.Validate(); err != nil {
		t.Fatalf("legacy flat shot rejected: %v", err)
	}
}
