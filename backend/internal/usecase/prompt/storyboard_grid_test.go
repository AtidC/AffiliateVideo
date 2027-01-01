package prompt

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestComputeGridLayout(t *testing.T) {
	cases := []struct {
		shots       int
		wantPanels  int
		wantCols    int
		wantRows    int
		wantAspect  string
	}{
		{0, 1, 1, 1, "9:16"},
		{1, 1, 1, 1, "9:16"},
		{2, 2, 2, 1, "4:3"},
		{3, 3, 3, 1, "16:9"},
		{4, 4, 4, 1, "16:9"},
		{5, 5, 3, 2, "4:3"},
		{6, 6, 3, 2, "4:3"},
		{7, 7, 4, 2, "4:3"},
		{8, 8, 4, 2, "4:3"},
		{9, 9, 3, 3, "4:3"},
		{12, 9, 3, 3, "4:3"},
	}
	for _, tc := range cases {
		got := ComputeGridLayout(tc.shots)
		if got.Panels != tc.wantPanels || got.Cols != tc.wantCols || got.Rows != tc.wantRows || got.AspectRatio != tc.wantAspect {
			t.Fatalf("shots=%d: got %+v, want panels=%d cols=%d rows=%d aspect=%s",
				tc.shots, got, tc.wantPanels, tc.wantCols, tc.wantRows, tc.wantAspect)
		}
		if len(got.PositionLabels) != got.Panels {
			t.Fatalf("shots=%d: position labels len=%d != panels=%d", tc.shots, len(got.PositionLabels), got.Panels)
		}
	}
}

func TestBuildStoryboardGridRequestBodyLockAndNoDialogueLeak(t *testing.T) {
	plan := domain.VideoPromptPlan{
		Overview: "หญิงสาวใส่ชุดเดรสผ้าฝ้ายในห้องนอนแสงธรรมชาติ",
		Visual:   "Handheld smartphone UGC, warm window light, subject wears @Image1 matching @Image2 body.",
		Cast: []domain.CastMemberSpec{
			{
				Name:            "Mint",
				VisualSource:    domain.VisualSourceSaved,
				ImageURL:        "https://cdn.example.com/char-mint.jpg",
				ReferenceTraits: []string{domain.ReferenceTraitFace, domain.ReferenceTraitBody},
			},
		},
		Shots: []domain.PromptShot{
			{
				Index: 1, StartSec: 0, EndSec: 4,
				Beats: []domain.ShotBeat{
					{Type: "direction", Text: "Medium shot of @Image2 wearing @Image1 {soft fabric rustle}"},
					{Type: "line", Mode: "synced", Text: "นี่คือประโยคภาษาไทยห้ามหลุดเข้าภาพ"},
				},
			},
			{
				Index: 2, StartSec: 4, EndSec: 8,
				Beats: []domain.ShotBeat{
					{Type: "direction", Text: "Full body turn showing drape of @Image1"},
				},
			},
			{
				Index: 3, StartSec: 8, EndSec: 12,
				Beats: []domain.ShotBeat{
					{Type: "direction", Text: "Close-up of fabric texture"},
				},
			},
			{
				Index: 4, StartSec: 12, EndSec: 15,
				Beats: []domain.ShotBeat{
					{Type: "direction", Text: "Warm smile holding hem"},
				},
			},
		},
	}

	req := BuildStoryboardGridRequest(plan, []string{"https://cdn.example.com/prod-1.jpg"}, "")
	if req.AspectRatio != "16:9" {
		t.Fatalf("expected 16:9 for 4 shots, got %s", req.AspectRatio)
	}
	if len(req.ImageURLs) != 2 || req.ImageURLs[0] != "https://cdn.example.com/prod-1.jpg" || req.ImageURLs[1] != "https://cdn.example.com/char-mint.jpg" {
		t.Fatalf("unexpected imageURLs: %#v", req.ImageURLs)
	}
	if !strings.Contains(req.Prompt, "STRICT CHARACTER & PROPORTIONS LOCK") {
		t.Fatalf("missing character proportions lock section: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "natural physique and proportions") {
		t.Fatalf("missing natural physique and proportions lock text: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "modest, tasteful everyday styling") {
		t.Fatalf("missing tasteful styling wording: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "STRICT PRODUCT-ONLY EXTRACTION") {
		t.Fatalf("missing product-only extraction section: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "นี่คือประโยคภาษาไทยห้ามหลุดเข้าภาพ") {
		t.Fatalf("spoken Thai dialogue leaked into Muse image prompt: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "soft fabric rustle") {
		t.Fatalf("SFX brace cue leaked into Muse image prompt: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "Panel 1 (1st (far-left)") || !strings.Contains(req.Prompt, "Panel 4 (4th (far-right)") {
		t.Fatalf("missing panel positions in prompt: %s", req.Prompt)
	}
}

func TestBuildStoryboardGridRequestReservesCharacterSlotOverTenImages(t *testing.T) {
	products := make([]string, 0, 11)
	for i := 1; i <= 11; i++ {
		products = append(products, fmt.Sprintf("https://cdn.example.com/p-%d.jpg", i))
	}
	plan := domain.VideoPromptPlan{
		Visual: "Compare @Image1 with @Image12 person",
		Cast: []domain.CastMemberSpec{
			{Name: "Nok", VisualSource: domain.VisualSourceSaved, ImageURL: "https://cdn.example.com/char-nok.jpg"},
		},
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 5, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show @Image12 wearing @Image1 and @Image11"}}},
		},
	}

	req := BuildStoryboardGridRequest(plan, products, "")
	if len(req.ImageURLs) != MaxGridProductImages+1 {
		t.Fatalf("expected %d imageURLs (3 products + 1 char), got %d", MaxGridProductImages+1, len(req.ImageURLs))
	}
	if req.ImageURLs[MaxGridProductImages] != "https://cdn.example.com/char-nok.jpg" {
		t.Fatalf("expected character image reserved at slot 4 (@Image4), got %s", req.ImageURLs[MaxGridProductImages])
	}
	if !strings.Contains(req.Prompt, "@Image4") {
		t.Fatalf("expected remapped @Image4 character ref in prompt: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "@Image12") || strings.Contains(req.Prompt, "@Image11") {
		t.Fatalf("found un-remapped @Image11/@Image12 in prompt: %s", req.Prompt)
	}
}

func TestEnforceStoryboardGridMapping(t *testing.T) {
	p := domain.VideoPromptPlan{
		Shots: []domain.PromptShot{
			{Index: 1, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show @Image2 wearing @Image1 with @Audio1"}}},
			{Index: 2, Beats: []domain.ShotBeat{{Type: "direction", Text: "Match @Image3 motion from @Video1"}}},
		},
		Characters: []domain.CharacterVoiceSpec{
			{Name: "Mint", ImageRef: "@Image2", AudioRef: "@Audio1"},
		},
		ObjectInventory: []string{"1x dress (@Image1) worn by Mint (@Image2)"},
		ReferenceMappings: []domain.ReferenceMapping{
			{Code: "@Image1", Role: "Product", Retain: "Dress"},
			{Code: "@Image2", Role: "Character", Retain: "Face"},
			{Code: "@Video1", Role: "Motion", Retain: "Walk"},
			{Code: "@Audio1", Role: "Voice", Retain: "Timbre"},
		},
	}

	enforceStoryboardGridMapping(&p)
	if len(p.ReferenceMappings) != 3 {
		t.Fatalf("expected 3 mappings (@Image1 + @Video1 + @Audio1), got %#v", p.ReferenceMappings)
	}
	if p.ReferenceMappings[0].Code != "@Image1" || !strings.Contains(p.ReferenceMappings[0].Role, "2-panel storyboard shot grid") {
		t.Fatalf("unexpected @Image1 mapping: %#v", p.ReferenceMappings[0])
	}
	if p.Characters[0].ImageRef != "@Image1" || p.Characters[0].AudioRef != "@Audio1" {
		t.Fatalf("unexpected character refs: %#v", p.Characters[0])
	}
	if strings.Contains(p.ObjectInventory[0], "@Image2") {
		t.Fatalf("expected @Image2 normalized to @Image1 in inventory: %s", p.ObjectInventory[0])
	}
	if !strings.Contains(p.Shots[0].Beats[0].Text, "@Audio1") || strings.Contains(p.Shots[0].Beats[0].Text, "@Image2") {
		t.Fatalf("unexpected shot 1 beat text: %s", p.Shots[0].Beats[0].Text)
	}
	if !strings.Contains(p.Shots[1].Beats[0].Text, "@Video1") || strings.Contains(p.Shots[1].Beats[0].Text, "@Image3") {
		t.Fatalf("unexpected shot 2 beat text: %s", p.Shots[1].Beats[0].Text)
	}
}

func TestBuildStoryboardGridRequestSceneModes(t *testing.T) {
	t.Run("scene image reserves slot over 10 images and locks environment", func(t *testing.T) {
		products := make([]string, 0, 10)
		for i := 1; i <= 10; i++ {
			products = append(products, fmt.Sprintf("https://cdn.example.com/p-%d.jpg", i))
		}
		plan := domain.VideoPromptPlan{
			SceneImageURL:    "https://cdn.example.com/cafe.jpg",
			SceneDescription: "warm afternoon cafe by window",
			Cast: []domain.CastMemberSpec{
				{Name: "Mint", VisualSource: domain.VisualSourceSaved, ImageURL: "https://cdn.example.com/char.jpg"},
			},
			Shots: []domain.PromptShot{
				{Index: 1, StartSec: 0, EndSec: 5, Beats: []domain.ShotBeat{{Type: "direction", Text: "Walk in @Image12 with @Image11"}}},
			},
		}
		req := BuildStoryboardGridRequest(plan, products, "")
		if len(req.ImageURLs) != MaxGridProductImages+2 {
			t.Fatalf("expected %d imageURLs (3 products + 1 char + 1 scene), got %d", MaxGridProductImages+2, len(req.ImageURLs))
		}
		if req.ImageURLs[3] != "https://cdn.example.com/char.jpg" || req.ImageURLs[4] != "https://cdn.example.com/cafe.jpg" {
			t.Fatalf("expected char at @Image4 and scene at @Image5, got %#v", req.ImageURLs[3:])
		}
		if !strings.Contains(req.Prompt, "STRICT SCENE & ENVIRONMENT LOCK") {
			t.Fatalf("missing scene lock section: %s", req.Prompt)
		}
		if !strings.Contains(req.Prompt, "background shown in @Image5") {
			t.Fatalf("expected scene ref @Image5 lock in prompt: %s", req.Prompt)
		}
		if !strings.Contains(req.Prompt, "Additional scene direction: warm afternoon cafe by window") {
			t.Fatalf("missing additional scene description: %s", req.Prompt)
		}
		if !strings.Contains(req.Prompt, "store background, studio backdrop") {
			t.Fatalf("missing explicit store background exclusion: %s", req.Prompt)
		}
	})

	t.Run("scene description only locks requested setting", func(t *testing.T) {
		plan := domain.VideoPromptPlan{
			SceneDescription: "minimalist bedroom with morning sunlight",
			Shots:            []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "hold product"}},
		}
		req := BuildStoryboardGridRequest(plan, []string{"https://cdn.example.com/p-1.jpg"}, "")
		if !strings.Contains(req.Prompt, "Place ALL panels strictly in this requested scene/setting: minimalist bedroom with morning sunlight") {
			t.Fatalf("missing scene description lock: %s", req.Prompt)
		}
	})

	t.Run("free mode ignores store and character backgrounds", func(t *testing.T) {
		plan := domain.VideoPromptPlan{
			Visual: "bright kitchen counter",
			Shots:  []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Action: "pour serum"}},
		}
		req := BuildStoryboardGridRequest(plan, []string{"https://cdn.example.com/p-1.jpg"}, "https://cdn.example.com/char.jpg")
		if !strings.Contains(req.Prompt, "DO NOT copy the original store background or studio backdrop from the product or character photos") {
			t.Fatalf("missing free mode background exclusion: %s", req.Prompt)
		}
		if !strings.Contains(req.Prompt, "IGNORE the original background/setting of the character reference photo") {
			t.Fatalf("missing character photo background ignore: %s", req.Prompt)
		}
	})
}

func TestBuildStoryboardGridRequestFiltersAudioBeatsAndCapsLength(t *testing.T) {
	longText := strings.Repeat("Medium shot of the character wearing the cotton dress near a sunlit window. ", 12)
	shots := make([]domain.PromptShot, 0, 9)
	for i := 1; i <= 9; i++ {
		shots = append(shots, domain.PromptShot{
			Index:    i,
			StartSec: float64((i - 1) * 2),
			EndSec:   float64(i * 2),
			Beats: []domain.ShotBeat{
				{Type: "direction", Text: "เสียงปิ๊งเบาๆ"},
				{Type: "direction", Text: "Upbeat BGM fades in with music beat drop"},
				{Type: "direction", Text: "เพลงจังหวะสนุก"},
				{Type: "direction", Text: "BGM: soft acoustic guitar"},
				{Type: "direction", Text: fmt.Sprintf("Panel%dShot ", i) + longText},
				{Type: "direction", Text: "Close-up smile to the beat of the music"},
			},
		})
	}
	plan := domain.VideoPromptPlan{
		Overview:      strings.Repeat("Editorial fashion lookbook overview. ", 25),
		Visual:        strings.Repeat("Warm daylight smartphone photography. ", 25),
		CameraGrammar: strings.Repeat("Steady handheld framing and smooth transitions. ", 25),
		Shots:         shots,
	}

	req := BuildStoryboardGridRequest(plan, []string{"https://cdn.example.com/p.jpg"}, "https://cdn.example.com/c.jpg")
	if gotRunes := utf8.RuneCountInString(req.Prompt); gotRunes > maxGridPromptRunes {
		t.Fatalf("expected prompt <= %d runes, got %d", maxGridPromptRunes, gotRunes)
	}
	if strings.Contains(req.Prompt, "เสียงปิ๊ง") {
		t.Fatalf("audio-only Thai cue leaked into prompt: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "Upbeat BGM fades in") {
		t.Fatalf("audio-only BGM cue leaked into prompt: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "เพลงจังหวะสนุก") {
		t.Fatalf("audio-only music cue leaked into prompt: %s", req.Prompt)
	}
	if strings.Contains(req.Prompt, "soft acoustic guitar") {
		t.Fatalf("audio-only prefixed BGM cue leaked into prompt: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "Panel1Shot") || !strings.Contains(req.Prompt, "Panel9Shot") {
		t.Fatalf("expected all 9 panels to remain present within cap: %s", req.Prompt)
	}
	// Verify visual beat that merely mentions music is preserved when within panel budget.
	shortPlan := domain.VideoPromptPlan{
		Shots: []domain.PromptShot{
			{
				Index: 1, StartSec: 0, EndSec: 4,
				Beats: []domain.ShotBeat{
					{Type: "direction", Text: "เพลงจังหวะสนุก"},
					{Type: "direction", Text: "Close-up smile to the beat of the music"},
				},
			},
		},
	}
	shortReq := BuildStoryboardGridRequest(shortPlan, []string{"https://cdn.example.com/p.jpg"}, "")
	if strings.Contains(shortReq.Prompt, "เพลงจังหวะสนุก") {
		t.Fatalf("audio-only music cue leaked into short prompt: %s", shortReq.Prompt)
	}
	if !strings.Contains(shortReq.Prompt, "Close-up smile to the beat of the music") {
		t.Fatalf("visual beat mentioning music was unexpectedly stripped: %s", shortReq.Prompt)
	}
}

func TestBuildStoryboardGridRequestCapsProductImagesAtThreeAndPromptAt1800(t *testing.T) {
	if MaxGridProductImages != 3 {
		t.Fatalf("MaxGridProductImages = %d, want 3", MaxGridProductImages)
	}
	if maxGridPromptRunes != 1800 {
		t.Fatalf("maxGridPromptRunes = %d, want 1800", maxGridPromptRunes)
	}
	products := []string{
		"https://cdn.example.com/p1.jpg",
		"https://cdn.example.com/p2.jpg",
		"https://cdn.example.com/p3.jpg",
		"https://cdn.example.com/p4.jpg",
		"https://cdn.example.com/p5.jpg",
	}
	plan := domain.VideoPromptPlan{
		Overview: strings.Repeat("A natural vertical product demo clip. ", 15),
		Visual:   strings.Repeat("Morning daylight in bedroom. ", 15),
		Shots: []domain.PromptShot{
			{Index: 1, StartSec: 0, EndSec: 5, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show @Image4 and @Image5 with @Image6"}}},
		},
		Cast: []domain.CastMemberSpec{
			{Name: "Mint", VisualSource: domain.VisualSourceSaved, ImageURL: "https://cdn.example.com/char.jpg"},
		},
		SceneImageURL: "https://cdn.example.com/scene.jpg",
	}
	req := BuildStoryboardGridRequest(plan, products, "")
	if len(req.ImageURLs) != 5 {
		t.Fatalf("expected 5 imageURLs (3 products + 1 char + 1 scene), got %d: %#v", len(req.ImageURLs), req.ImageURLs)
	}
	if req.ImageURLs[0] != products[0] || req.ImageURLs[2] != products[2] || req.ImageURLs[3] != "https://cdn.example.com/char.jpg" || req.ImageURLs[4] != "https://cdn.example.com/scene.jpg" {
		t.Fatalf("unexpected image ordering: %#v", req.ImageURLs)
	}
	if utf8.RuneCountInString(req.Prompt) > maxGridPromptRunes {
		t.Fatalf("prompt runes = %d, want <= %d", utf8.RuneCountInString(req.Prompt), maxGridPromptRunes)
	}
	if strings.Contains(req.Prompt, "@Image6") {
		t.Fatalf("expected original char ref @Image6 remapped to @Image4: %s", req.Prompt)
	}
	if !strings.Contains(req.Prompt, "Show @Image1 and @Image1 with @Image4") {
		t.Fatalf("expected truncated products @Image4/@Image5 remapped to @Image1 and char @Image6 to @Image4: %s", req.Prompt)
	}
}
