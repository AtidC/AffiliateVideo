package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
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
