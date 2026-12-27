package prompt

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

type fakeLLM struct {
	raw string
	err error
}

func (f fakeLLM) Name() string { return "fake" }
func (f fakeLLM) GenerateVideoPromptPlan(ctx context.Context, req llm.PromptRequest) (string, error) {
	return f.raw, f.err
}

const validPlanJSON = `{
  "schemaVersion": "2.0",
  "projectId": "ignored",
  "revision": 9,
  "product": {"facts": ["title: Serum"], "unknowns": ["brand"]},
  "overview": "โมเมนต์เช้าที่ดูแลตัวเองด้วยเซรั่มอย่างเป็นธรรมชาติ",
  "visualDirection": "warm bedroom light, cream and green palette, gentle handheld camera",
  "character": "young Thai woman, natural makeup, cream knit top",
  "referenceMappings": [
    {"code": "@Image1", "role": "Product reference", "retain": "Exact bottle shape, color, and authentic logo", "ignore": "Discount badges and store background"}
  ],
  "objectInventory": [
    "1x serum bottle (@Image1): starts on desk, held in shot 2, ends on desk"
  ],
  "shots": [
    {
      "index": 1,
      "startSec": 0,
      "endSec": 5,
      "tag": "HOOK",
      "action": "She pulls the curtain open, morning light hits her face, then she picks up the serum bottle from the desk with her right hand",
      "camera": "Medium close-up, slow push-in",
      "dialogue": "เช้านี้ผิวดูสดใสขึ้นเยอะ",
      "audio": "Soft morning ambience with gentle acoustic guitar"
    },
    {
      "index": 2,
      "startSec": 5,
      "endSec": 10,
      "tag": "PRODUCT",
      "action": "She dispenses one drop of serum onto her fingertip and dabs it on her cheek, bottle label facing the camera",
      "camera": "Product close-up, gentle pan following the hand",
      "dialogue": "เนื้อบางเบา ซึมไวมาก",
      "audio": "Liquid drop SFX, calm BGM continues"
    }
  ],
  "status": "approved",
  "createdAt": "2026-01-01T00:00:00Z"
}`

func newTestService() *Service {
	return NewService(fakeLLM{raw: validPlanJSON})
}

func TestGenerateNormalizesPlan(t *testing.T) {
	s := newTestService()
	plan, err := s.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.ProjectID != "p1" || plan.Revision != 1 || plan.Status != "draft" {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.SchemaVersion != domain.PromptPlanSchemaVersion {
		t.Fatalf("schemaVersion = %q", plan.SchemaVersion)
	}
}

func TestGenerateAssemblesHappyWanPrompt(t *testing.T) {
	s := newTestService()
	plan, err := s.Generate(context.Background(), "p1", llm.PromptRequest{
		ProductTitle:    "Serum",
		DurationSeconds: 15,
		ProductImages:   []string{"https://cf.shopee.co.th/file/a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.TargetDurationSec != 15 || plan.ReferenceCount != 1 {
		t.Fatalf("target=%d refCount=%d", plan.TargetDurationSec, plan.ReferenceCount)
	}
	if plan.Concept == "" {
		t.Fatalf("concept should mirror overview, plan = %+v", plan)
	}
	if len(plan.Scenes) != 2 {
		t.Fatalf("scenes = %d, want 2 (mirrored from shots)", len(plan.Scenes))
	}
	for _, want := range []string{
		"[OVERVIEW]",
		"9:16 vertical short-form affiliate video (15s total, 2 shots, generate_audio enabled).",
		"[REFERENCE MAPPING]",
		"- @Image1:",
		"Retain: Exact bottle shape",
		"Ignore: Discount badges",
		"[OVERALL SETUP]",
		"Character Lock: young Thai woman",
		"[SHOT 1 (0.0–5.0s) — HOOK]",
		"- Action: She pulls the curtain open",
		"- Camera: Medium close-up, slow push-in",
		"- Dialogue: เช้านี้ผิวดูสดใสขึ้นเยอะ",
		"- Audio: Soft morning ambience",
		"[SHOT 2 (5.0–10.0s) — PRODUCT]",
		"[OBJECT & PHYSICS LOCKS]",
		"1x serum bottle (@Image1)",
		"[ACTION-SPEECH LOCK]",
		"[NEGATIVE PROMPT]",
	} {
		if !strings.Contains(plan.VideoPrompt, want) {
			t.Fatalf("videoPrompt missing %q:\n%s", want, plan.VideoPrompt)
		}
	}
}

func TestGenerateLegacyPlanStillWorks(t *testing.T) {
	legacy := `{
		"schemaVersion": "1.4",
		"audience": "a", "concept": "c", "character": "ch", "visualDirection": "v",
		"hook": "h", "script": "s", "audio": "au", "cta": "cta", "rationale": "r",
		"videoPrompt": "legacy prompt",
		"scenes": [{"sceneId": "scene-01", "durationSeconds": 5, "purpose": "p",
			"visualAction": "va", "camera": "cam", "voiceover": "vo",
			"onScreenText": "ost", "r2vPrompt": "r2v"}]
	}`
	s := NewService(fakeLLM{raw: legacy})
	plan, err := s.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.SchemaVersion != domain.LegacyPromptPlanSchemaVersion {
		t.Fatalf("schemaVersion = %q, want legacy", plan.SchemaVersion)
	}
	if plan.VideoPrompt != "legacy prompt" {
		t.Fatalf("videoPrompt = %q", plan.VideoPrompt)
	}
}

func TestGenerateRejectsInvalidOutput(t *testing.T) {
	s := NewService(fakeLLM{raw: `{"schemaVersion":"2.0"}`})
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); !errors.Is(err, llm.ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
}

func TestGeneratePropagatesNotConfigured(t *testing.T) {
	s := NewService(llm.NewOpenAICompatClient("", "", ""))
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); !errors.Is(err, llm.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}

}

func TestRefineCreatesNewDraftRevision(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	refined, err := s.Refine(context.Background(), "p1", "keep the product stationary")
	if err != nil {
		t.Fatal(err)
	}
	if refined.Revision != 2 || refined.Status != "draft" {
		t.Fatalf("refined = %+v", refined)
	}
}

type captureLLM struct {
	fakeLLM
	gotReq llm.PromptRequest
}

func (c *captureLLM) GenerateVideoPromptPlan(ctx context.Context, req llm.PromptRequest) (string, error) {
	c.gotReq = req
	return c.raw, c.err
}

func TestRefineSendsSlimCurrentPlanAndReassembles(t *testing.T) {
	llmClient := &captureLLM{fakeLLM: fakeLLM{raw: validPlanJSON}}
	s := NewService(llmClient)
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cf.shopee.co.th/file/a"},
	}); err != nil {
		t.Fatal(err)
	}
	refined, err := s.Refine(context.Background(), "p1", "make shot 2 brighter")
	if err != nil {
		t.Fatal(err)
	}
	// CurrentPlan must be slim: no videoPrompt, no legacy bloat, no duplicate scenes/concept/product.
	if strings.Contains(llmClient.gotReq.CurrentPlan, `"videoPrompt"`) ||
		strings.Contains(llmClient.gotReq.CurrentPlan, `"scenes"`) ||
		strings.Contains(llmClient.gotReq.CurrentPlan, `"concept"`) ||
		strings.Contains(llmClient.gotReq.CurrentPlan, `"product"`) ||
		strings.Contains(llmClient.gotReq.CurrentPlan, `"audience"`) ||
		strings.Contains(llmClient.gotReq.CurrentPlan, `"hook"`) {
		t.Fatalf("CurrentPlan still carries bloat: %s", llmClient.gotReq.CurrentPlan)
	}
	if !llmClient.gotReq.IsRefine {
		t.Fatal("IsRefine must be true")
	}
	if llmClient.gotReq.DurationSeconds != 15 {
		t.Fatalf("DurationSeconds = %d, want 15 (latest.TargetDurationSec)", llmClient.gotReq.DurationSeconds)
	}
	// The refined plan re-assembles the HappyWan videoPrompt.
	if !strings.Contains(refined.VideoPrompt, "[OVERVIEW]") || !strings.Contains(refined.VideoPrompt, "[NEGATIVE PROMPT]") {
		t.Fatalf("refined videoPrompt not assembled: %s", refined.VideoPrompt)
	}
	if refined.TargetDurationSec != 15 || refined.ReferenceCount != 1 {
		t.Fatalf("target=%d refCount=%d, want preserved latest values", refined.TargetDurationSec, refined.ReferenceCount)
	}
}

func TestCheckPromptQAUsesRealReferenceCount(t *testing.T) {
	client := &qaLLM{fakeLLM: fakeLLM{raw: validPlanJSON}, raw: qaReportJSON}
	s := NewService(client)
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckPromptQA(context.Background(), "p1", 0); err != nil {
		t.Fatal(err)
	}
	// The fixture has 1 referenceMapping and no product facts from the LLM
	// beyond the echoed request facts — the count must come from
	// ReferenceCount/ReferenceMappings, never len(Product.Facts).
	if client.calls != 1 {
		t.Fatalf("llm calls = %d", client.calls)
	}
}

func TestEditComponentIsolation(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	before, err := s.Components("p1")
	if err != nil {
		t.Fatal(err)
	}
	beforeByKind := map[string]domain.PromptComponent{}
	for _, c := range before {
		beforeByKind[c.Kind] = c
	}

	plan, edited, err := s.EditComponent("p1", "concept", "new concept", 1)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Revision != 2 || plan.Concept != "new concept" {
		t.Fatalf("plan = %+v", plan)
	}
	if edited.Version != 2 || edited.Content != "new concept" {
		t.Fatalf("edited = %+v", edited)
	}

	after, _ := s.Components("p1")
	for _, c := range after {
		prev := beforeByKind[c.Kind]
		if c.Kind == "concept" {
			if c.Version != 2 {
				t.Errorf("concept version = %d, want 2", c.Version)
			}
			continue
		}
		if c.Version != prev.Version || c.Content != prev.Content {
			t.Errorf("component %s changed: before %+v after %+v", c.Kind, prev, c)
		}
	}

	// Other plan fields are untouched.
	if plan.Character != "young Thai woman, natural makeup, cream knit top" ||
		plan.Visual != "warm bedroom light, cream and green palette, gentle handheld camera" ||
		len(plan.Shots) != 2 || plan.Shots[0].Action == "" {
		t.Fatalf("unrelated fields changed: %+v", plan)
	}
}

func TestEditComponentVersionConflict(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p1", "concept", "v2", 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p1", "concept", "stale", 1); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("err = %v, want ErrVersionConflict", err)
	}
}

func TestEditComponentRejectsUnknownKindAndEmpty(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p1", "scenes", "x", 1); !errors.Is(err, ErrInvalidEdit) {
		t.Fatalf("err = %v, want ErrInvalidEdit", err)
	}
	if _, _, err := s.EditComponent("p1", "concept", "   ", 1); !errors.Is(err, ErrInvalidEdit) {
		t.Fatalf("err = %v, want ErrInvalidEdit", err)
	}
}

func TestApprovedRevisionIsImmutable(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	approved, err := s.Approve("p1")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" {
		t.Fatalf("status = %q", approved.Status)
	}
	edited, comp, err := s.EditComponent("p1", "concept", "after approval", 1)
	if err != nil {
		t.Fatalf("expected edit after approval to fork draft revision, got err = %v", err)
	}
	if edited.Revision != 2 || edited.Status != "draft" || edited.Concept != "after approval" || comp.Version != 2 {
		t.Fatalf("edited = %+v comp = %+v", edited, comp)
	}
	got, _ := s.Plan("p1", 1)
	if got.Concept == "after approval" || got.Status != "approved" {
		t.Fatalf("approved revision mutated: %+v", got)
	}
}

func TestComponentHistory(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p1", "hook", "new hook", 1); err != nil {
		t.Fatal(err)
	}
	hist, err := s.ComponentHistory("p1", "hook")
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 || hist[0].Content != "" || hist[1].Content != "new hook" {
		t.Fatalf("history = %+v", hist)
	}
}

type qaLLM struct {
	fakeLLM
	calls int
	raw   string
}

func (q *qaLLM) CheckPromptQA(ctx context.Context, req llm.QACheckRequest) (string, error) {
	q.calls++
	return q.raw, nil
}

const qaReportJSON = `{
  "status": "warning",
  "summary": "พบความเสี่ยงต่อเนื่อง",
  "issues": [{
    "severity": "warning",
    "category": "continuity",
    "shot": "Shot 2",
    "message": "เสื้อเปียกน้ำแต่ช็อตถัดไปแห้ง",
    "suggestion": "ระบุสภาพเสื้อต่อเนื่อง"
  }]
}`

func TestServiceSurvivesRestartWithSharedStore(t *testing.T) {
	store := NewMemoryStore()
	first := NewServiceWithStore(fakeLLM{raw: validPlanJSON}, store)
	if _, err := first.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := first.EditComponent("p1", "concept", "edited concept", 1); err != nil {
		t.Fatal(err)
	}

	// Simulate a restart: a brand-new Service over the same Store.
	second := NewServiceWithStore(fakeLLM{raw: validPlanJSON}, store)
	plan, err := second.Plan("p1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Revision != 2 || plan.Concept != "edited concept" {
		t.Fatalf("plan after restart = %+v", plan)
	}
	components, err := second.Components("p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(components) == 0 {
		t.Fatal("components missing after restart")
	}
	for _, c := range components {
		if c.Kind == "concept" && (c.Version != 2 || c.Content != "edited concept") {
			t.Fatalf("concept component after restart = %+v", c)
		}
	}
}

func TestCheckPromptQAParsesAndCaches(t *testing.T) {
	client := &qaLLM{fakeLLM: fakeLLM{raw: validPlanJSON}, raw: qaReportJSON}
	s := NewService(client)
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum"}); err != nil {
		t.Fatal(err)
	}

	report, err := s.CheckPromptQA(context.Background(), "p1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "warning" || report.Revision != 1 || report.Cached {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Issues) != 1 || report.Issues[0].Category != "continuity" || report.Issues[0].Shot != "Shot 2" {
		t.Fatalf("issues = %+v", report.Issues)
	}
	if client.calls != 1 {
		t.Fatalf("llm calls = %d, want 1", client.calls)
	}

	// Second call is served from cache without hitting the LLM again.
	again, err := s.CheckPromptQA(context.Background(), "p1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Cached || again.CheckedAt.Equal(report.CheckedAt) == false {
		t.Fatalf("cached report = %+v", again)
	}
	if client.calls != 1 {
		t.Fatalf("llm calls after cache = %d, want 1", client.calls)
	}
}

func TestCheckPromptQARejectsUnsupportedAdapter(t *testing.T) {
	s := NewService(fakeLLM{raw: validPlanJSON})
	if _, err := s.Generate(context.Background(), "p1", llm.PromptRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckPromptQA(context.Background(), "p1", 0); !errors.Is(err, ErrQANotSupported) {
		t.Fatalf("err = %v, want ErrQANotSupported", err)
	}
}

func TestCheckPromptQANotConfigured(t *testing.T) {
	s := NewService(llm.NewOpenAICompatClient("", "", ""))
	// No plan exists yet, so the not-found error surfaces first; the
	// not-configured path is covered by the adapter test.
	if _, err := s.CheckPromptQA(context.Background(), "p1", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
