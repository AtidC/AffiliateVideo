package domain

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func validPlan() CreativePlan {
	return CreativePlan{
		SchemaVersion: CreativePlanSchemaVersion,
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

func TestCreativePlanValid(t *testing.T) {
	if err := validPlan().Validate(); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
}

func TestCreativePlanValidationErrors(t *testing.T) {
	cases := map[string]func(*CreativePlan){
		"wrong schema version": func(p *CreativePlan) { p.SchemaVersion = "1.3" },
		"missing project":      func(p *CreativePlan) { p.ProjectID = "" },
		"missing concept":      func(p *CreativePlan) { p.Concept = "" },
		"missing video prompt": func(p *CreativePlan) { p.VideoPrompt = "" },
		"no scenes":            func(p *CreativePlan) { p.Scenes = nil },
		"bad scene id":         func(p *CreativePlan) { p.Scenes[0].SceneID = "scene-1" },
		"duration too short":   func(p *CreativePlan) { p.Scenes[0].DurationSeconds = 1 },
		"duration too long":    func(p *CreativePlan) { p.Scenes[0].DurationSeconds = 46 },
		"missing r2v prompt":   func(p *CreativePlan) { p.Scenes[0].R2VPrompt = "" },
		"bad status":           func(p *CreativePlan) { p.Status = "published" },
	}
	for name, mutate := range cases {
		p := validPlan()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestCreativePlanMatchesContractSchema(t *testing.T) {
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
	if schema.Properties.SchemaVersion.Const != CreativePlanSchemaVersion {
		t.Fatalf("schema const %q != domain %q", schema.Properties.SchemaVersion.Const, CreativePlanSchemaVersion)
	}
}
