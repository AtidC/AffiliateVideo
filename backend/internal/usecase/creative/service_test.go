package creative

import (
	"context"
	"errors"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

type fakeLLM struct {
	raw string
	err error
}

func (f fakeLLM) Name() string { return "fake" }
func (f fakeLLM) GenerateCreativePlan(ctx context.Context, req llm.CreativeRequest) (string, error) {
	return f.raw, f.err
}

const validPlanJSON = `{
  "schemaVersion": "1.4",
  "projectId": "ignored",
  "revision": 9,
  "product": {"facts": ["title: Serum"], "unknowns": ["brand"]},
  "audience": "working adults",
  "concept": "morning routine",
  "character": "natural look",
  "visualDirection": "warm bedroom light",
  "hook": "start your morning",
  "script": "script",
  "audio": "acoustic",
  "cta": "see details",
  "rationale": "routine fits the product",
  "videoPrompt": "produce a physically plausible 9:16 product reel",
  "scenes": [{
    "sceneId": "scene-01",
    "durationSeconds": 5,
    "purpose": "hook",
    "visualAction": "open curtain",
    "camera": "medium close-up",
    "voiceover": "morning",
    "onScreenText": "problem",
    "r2vPrompt": "product on table"
  }],
  "status": "approved",
  "createdAt": "2026-01-01T00:00:00Z"
}`

func newTestService() *Service {
	return NewService(fakeLLM{raw: validPlanJSON})
}

func TestGenerateNormalizesPlan(t *testing.T) {
	s := newTestService()
	plan, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{ProductTitle: "Serum"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.ProjectID != "p1" || plan.Revision != 1 || plan.Status != "draft" {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.SchemaVersion != domain.CreativePlanSchemaVersion {
		t.Fatalf("schemaVersion = %q", plan.SchemaVersion)
	}
}

func TestGenerateRejectsInvalidOutput(t *testing.T) {
	s := NewService(fakeLLM{raw: `{"schemaVersion":"1.4"}`})
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); !errors.Is(err, llm.ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
}

func TestGeneratePropagatesNotConfigured(t *testing.T) {
	s := NewService(llm.NewOpenAICompatClient("", "", ""))
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); !errors.Is(err, llm.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}

}

func TestRefineCreatesNewDraftRevision(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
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

func TestEditComponentIsolation(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
		t.Fatal(err)
	}
	before, err := s.Components("p1")
	if err != nil {
		t.Fatal(err)
	}
	beforeByKind := map[string]domain.CreativeComponent{}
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
	if plan.Audience != "working adults" || plan.Hook != "start your morning" || plan.Scenes[0].R2VPrompt != "product on table" {
		t.Fatalf("unrelated fields changed: %+v", plan)
	}
}

func TestEditComponentVersionConflict(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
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
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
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
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
		t.Fatal(err)
	}
	approved, err := s.Approve("p1")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" {
		t.Fatalf("status = %q", approved.Status)
	}
	if _, _, err := s.EditComponent("p1", "concept", "after approval", 1); !errors.Is(err, ErrInvalidEdit) {
		t.Fatalf("err = %v, want ErrInvalidEdit", err)
	}
	got, _ := s.Plan("p1", 1)
	if got.Concept != "morning routine" || got.Status != "approved" {
		t.Fatalf("approved revision mutated: %+v", got)
	}
}

func TestComponentHistory(t *testing.T) {
	s := newTestService()
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p1", "hook", "new hook", 1); err != nil {
		t.Fatal(err)
	}
	hist, err := s.ComponentHistory("p1", "hook")
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 2 || hist[0].Content != "start your morning" || hist[1].Content != "new hook" {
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
	if _, err := first.Generate(context.Background(), "p1", llm.CreativeRequest{ProductTitle: "Serum"}); err != nil {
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
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{ProductTitle: "Serum"}); err != nil {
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
	if _, err := s.Generate(context.Background(), "p1", llm.CreativeRequest{}); err != nil {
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
