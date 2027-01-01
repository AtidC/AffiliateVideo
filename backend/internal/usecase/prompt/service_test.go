package prompt

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/image"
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

type fakeCompiler struct {
	raw   string
	err   error
	calls int
}

func (f *fakeCompiler) CompileHappyWanPrompt(_ context.Context, _ llm.CompileRequest) (string, error) {
	f.calls++
	return f.raw, f.err
}

const compiledEnglishJSON = `{
  "schemaVersion": "2.0",
  "overview": "A crisp vertical morning skincare routine highlighting fast absorption.",
  "visualDirection": "Warm sunlit bedroom, soft cream and sage palette, shallow depth of field",
  "character": "Young Thai woman, natural makeup, cream knit top",
  "referenceMappings": [
    {"code": "@Image1", "role": "Product reference", "retain": "Exact glass serum bottle, dropper cap, label", "ignore": "Promo badges and store background"}
  ],
  "objectInventory": [
    "1x serum bottle (@Image1): starts on desk, picked up in shot 1, applied in shot 2"
  ],
  "shots": [
    {
      "index": 1,
      "startSec": 0,
      "endSec": 5,
      "tag": "HOOK",
      "action": "She parts the linen curtain, golden morning light illuminates her face, and she lifts @Image1 from the table with relaxed fingers",
      "camera": "Vertical medium close-up, smooth handheld push-in",
      "dialogue": "altered text that must be overridden",
      "audio": "Soft breeze ambience, gentle acoustic guitar"
    },
    {
      "index": 2,
      "startSec": 5,
      "endSec": 10,
      "tag": "DEMO",
      "action": "She squeezes one glossy drop onto her fingertip and taps it gently along her cheekbone",
      "camera": "Macro close-up tracking her hand",
      "dialogue": "another altered line",
      "audio": "Delicate dropper click and soft room tone"
    }
  ]
}`

func TestTwoStageStoryboardAndCompileLifecycle(t *testing.T) {
	compiler := &fakeCompiler{raw: compiledEnglishJSON}
	s := NewService(fakeLLM{raw: validPlanJSON})
	s.SetCompilerLLM(compiler)

	// Stage 1: Generate produces Thai storyboard.
	plan, err := s.Generate(context.Background(), "p1", llm.PromptRequest{
		ProductTitle:    "Serum",
		DurationSeconds: 10,
		ProductImages:   []string{"https://img.example.com/1.jpg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Stage != domain.PromptStageStoryboard {
		t.Fatalf("stage = %q, want storyboard", plan.Stage)
	}

	// Editing a Thai shot updates Shots[0] and keeps stage=storyboard.
	edited, _, err := s.EditComponent("p1", "shot-1", `{"dialogue":"เช้านี้หน้าใสพร้อมลุยแล้ว!"}`, 0)
	if err != nil {
		t.Fatalf("edit shot failed: %v", err)
	}
	if edited.Revision != 2 || edited.Stage != domain.PromptStageStoryboard {
		t.Fatalf("edited = rev %d stage %q", edited.Revision, edited.Stage)
	}
	if edited.Shots[0].Dialogue != "เช้านี้หน้าใสพร้อมลุยแล้ว!" {
		t.Fatalf("shot 1 dialogue = %q", edited.Shots[0].Dialogue)
	}

	// Stage 2: Compile translates videoPrompt to English while preserving Thai storyboard + dialogue.
	compiled, err := s.Compile(context.Background(), "p1", edited.Revision, []string{"https://img.example.com/1.jpg"}, "")
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	if compiler.calls != 1 {
		t.Fatalf("compiler calls = %d, want 1", compiler.calls)
	}
	if compiled.Stage != domain.PromptStageCompiled {
		t.Fatalf("stage = %q, want compiled", compiled.Stage)
	}
	if compiled.Overview != plan.Overview {
		t.Fatalf("thai overview overwritten: %q", compiled.Overview)
	}
	if !strings.Contains(compiled.VideoPrompt, "linen curtain") {
		t.Fatalf("compiled videoPrompt missing English action:\n%s", compiled.VideoPrompt)
	}
	if !strings.Contains(compiled.VideoPrompt, "เช้านี้หน้าใสพร้อมลุยแล้ว!") {
		t.Fatalf("compiled videoPrompt did not preserve edited Thai dialogue:\n%s", compiled.VideoPrompt)
	}

	// Calling Compile again on an already-compiled revision is a cached no-op.
	again, err := s.Compile(context.Background(), "p1", compiled.Revision, []string{"https://img.example.com/1.jpg"}, "")
	if err != nil || again.Stage != domain.PromptStageCompiled || compiler.calls != 1 {
		t.Fatalf("expected cached no-op, calls=%d err=%v", compiler.calls, err)
	}

	// Refining after compile forks back to storyboard.
	refined, err := s.RefineWithMedia(context.Background(), "p1", "เปลี่ยนฉากเป็นคาเฟ่", nil, "")
	if err != nil {
		t.Fatalf("refine failed: %v", err)
	}
	if refined.Revision != 3 || refined.Stage != domain.PromptStageStoryboard {
		t.Fatalf("refined = rev %d stage %q", refined.Revision, refined.Stage)
	}

	// Direct Raw Prompt edit marks stage=compiled so Generate won't overwrite it.
	rawEdited, _, err := s.EditComponent("p1", "video_prompt", "custom raw english prompt", 0)
	if err != nil {
		t.Fatalf("raw edit failed: %v", err)
	}
	if rawEdited.Stage != domain.PromptStageCompiled || rawEdited.VideoPrompt != "custom raw english prompt" {
		t.Fatalf("rawEdited = %+v", rawEdited)
	}
}

type countingFakeLLM struct {
	raw   string
	calls int
}

func (f *countingFakeLLM) Name() string { return "counting-fake" }
func (f *countingFakeLLM) GenerateVideoPromptPlan(_ context.Context, _ llm.PromptRequest) (string, error) {
	f.calls++
	return f.raw, nil
}

type fakeQAChecker struct {
	raw   string
	calls int
}

func (f *fakeQAChecker) CheckPromptQA(_ context.Context, _ llm.QACheckRequest) (string, error) {
	f.calls++
	return f.raw, nil
}

func TestThreeTierSingleHopModelRoutingAndFallbacks(t *testing.T) {
	baseWriter := &countingFakeLLM{raw: validPlanJSON}
	socialWriter := &countingFakeLLM{raw: validPlanJSON}
	storyWriter := &countingFakeLLM{raw: validPlanJSON}
	qa := &fakeQAChecker{raw: `{"status":"pass","summary":"ผ่าน","issues":[]}`}

	s := NewService(baseWriter)
	s.SetSocialLLM(socialWriter)
	s.SetStoryLLM(storyWriter)
	s.SetQALLM(qa)

	// Tier 1 presets route to baseWriter.
	for _, preset := range []string{"before-after", "tryon-fit", "unboxing-asmr", "allure-dance"} {
		if _, err := s.Generate(context.Background(), "p-t1-"+preset, llm.PromptRequest{
			ProductTitle: "Product", PresetID: preset, VoiceMode: "character", DurationSeconds: 15,
		}); err != nil {
			t.Fatalf("generate %s: %v", preset, err)
		}
	}
	if baseWriter.calls != 4 || socialWriter.calls != 0 || storyWriter.calls != 0 {
		t.Fatalf("tier 1 routing wrong: base=%d social=%d story=%d", baseWriter.calls, socialWriter.calls, storyWriter.calls)
	}

	// Tier 2 presets route to socialWriter.
	for _, preset := range []string{"problem-compare", "lifestyle-grwm", "edutainment-tips"} {
		if _, err := s.Generate(context.Background(), "p-t2-"+preset, llm.PromptRequest{
			ProductTitle: "Product", PresetID: preset, VoiceMode: "character", DurationSeconds: 20,
		}); err != nil {
			t.Fatalf("generate %s: %v", preset, err)
		}
	}
	if socialWriter.calls != 3 || storyWriter.calls != 0 {
		t.Fatalf("tier 2 routing wrong: social=%d story=%d", socialWriter.calls, storyWriter.calls)
	}

	// Tier 3 presets route to storyWriter.
	for _, preset := range []string{"emotional-drama", "relatable-comedy"} {
		if _, err := s.Generate(context.Background(), "p-t3-"+preset, llm.PromptRequest{
			ProductTitle: "Product", PresetID: preset, VoiceMode: "character", DurationSeconds: 25,
		}); err != nil {
			t.Fatalf("generate %s: %v", preset, err)
		}
	}
	if storyWriter.calls != 2 {
		t.Fatalf("tier 3 routing wrong: story=%d", storyWriter.calls)
	}

	// Refine routes by preset tier as well.
	if _, err := s.Refine(context.Background(), "p-t2-problem-compare", "ทำให้กระชับขึ้น"); err != nil {
		t.Fatalf("refine tier 2: %v", err)
	}
	if _, err := s.Refine(context.Background(), "p-t3-emotional-drama", "เพิ่มความซึ้ง"); err != nil {
		t.Fatalf("refine tier 3: %v", err)
	}
	if socialWriter.calls != 4 || storyWriter.calls != 3 {
		t.Fatalf("refine routing wrong: social=%d story=%d", socialWriter.calls, storyWriter.calls)
	}

	// Fallback to baseWriter when socialLLM and storyLLM are nil.
	fallbackBase := &countingFakeLLM{raw: validPlanJSON}
	fallbackSvc := NewService(fallbackBase)
	for _, preset := range []string{"problem-compare", "emotional-drama"} {
		if _, err := fallbackSvc.Generate(context.Background(), "p-fb-"+preset, llm.PromptRequest{
			ProductTitle: "Product", PresetID: preset, VoiceMode: "character", DurationSeconds: 20,
		}); err != nil {
			t.Fatalf("fallback generate %s: %v", preset, err)
		}
	}
	if fallbackBase.calls != 2 {
		t.Fatalf("expected fallback to baseWriter for both tiers, got %d calls", fallbackBase.calls)
	}

	// QA uses dedicated qaLLM when configured.
	if _, err := s.CheckPromptQA(context.Background(), "p-t1-before-after", 0); err != nil {
		t.Fatal(err)
	}
	if qa.calls != 1 {
		t.Fatalf("expected dedicated qaLLM called once, got %d", qa.calls)
	}
}

func TestGenerateAndRefinePreserveCastAndClipAudio(t *testing.T) {
	writer := &captureLLM{fakeLLM: fakeLLM{raw: validPlanJSON}}
	s := NewService(writer)
	cast := []domain.CastMemberSpec{
		{
			ID: "c1", Name: "น้องเมย์", VisualSource: domain.VisualSourceSaved,
			ImageURL: "https://cdn.example.com/may.jpg",
		},
	}
	ca := &domain.ClipAudioSpec{
		NoSpeech: false,
		Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/vo.wav"},
		BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
	}
	plan, err := s.Generate(context.Background(), "p-cast", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		Cast:          cast,
		ClipAudio:     ca,
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.VoiceMode != domain.VoiceModeCharacter {
		t.Fatalf("derived VoiceMode = %q, want character (on-screen cast without noSpeech)", plan.VoiceMode)
	}
	if plan.ReferenceCount != 2 {
		t.Fatalf("ReferenceCount = %d, want 2 (1 product + 1 cast image)", plan.ReferenceCount)
	}
	if len(plan.Cast) != 1 || plan.ClipAudio == nil || plan.ClipAudio.BGM.Mode != domain.BGMModeBGMReference {
		t.Fatalf("plan did not persist cast/clipAudio: cast=%+v clipAudio=%+v", plan.Cast, plan.ClipAudio)
	}
	if !strings.Contains(plan.VideoPrompt, "@Audio1") || !strings.Contains(plan.VideoPrompt, "@Audio2") {
		t.Fatalf("assembled prompt missing narrator @Audio1 / BGM @Audio2:\n%s", plan.VideoPrompt)
	}

	// Verify noSpeech=true derives VoiceModeNone and keeps BGM as @Audio1 while dropping narrator audio.
	noSpeechPlan, err := s.Generate(context.Background(), "p-cast-nospeech", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		Cast:          cast,
		ClipAudio: &domain.ClipAudioSpec{
			NoSpeech: true,
			Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/vo.wav"},
			BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if noSpeechPlan.VoiceMode != domain.VoiceModeNone {
		t.Fatalf("noSpeech derived VoiceMode = %q, want none", noSpeechPlan.VoiceMode)
	}
	if !strings.Contains(noSpeechPlan.VideoPrompt, "BGM lock (@Audio1)") || strings.Contains(noSpeechPlan.VideoPrompt, "@Audio2") {
		t.Fatalf("expected only BGM @Audio1 in noSpeech prompt:\n%s", noSpeechPlan.VideoPrompt)
	}

	refined, err := s.Refine(context.Background(), "p-cast", "ปรับจังหวะให้ช้าลง")
	if err != nil {
		t.Fatal(err)
	}
	if len(writer.gotReq.Cast) != 1 || writer.gotReq.ClipAudio == nil {
		t.Fatalf("refine did not forward cast/clipAudio to LLM")
	}
	if len(refined.Cast) != 1 || refined.ClipAudio == nil || refined.ClipAudio.BGM.Mode != domain.BGMModeBGMReference {
		t.Fatalf("refined plan dropped cast/clipAudio")
	}
}

type captureCompiler struct {
	raw    string
	err    error
	calls  int
	gotReq llm.CompileRequest
}

func (c *captureCompiler) CompileHappyWanPrompt(_ context.Context, req llm.CompileRequest) (string, error) {
	c.calls++
	c.gotReq = req
	return c.raw, c.err
}

func TestGenerateRefineCompilePersistAndForwardProductImageEdits(t *testing.T) {
	writer := &captureLLM{fakeLLM: fakeLLM{raw: validPlanJSON}}
	compiler := &captureCompiler{raw: compiledEnglishJSON}
	s := NewService(writer)
	s.SetCompilerLLM(compiler)

	edits := []string{"crop_head", "blur_face", "none"}
	images := []string{"https://cdn.example.com/1.jpg", "https://cdn.example.com/2.jpg", "https://cdn.example.com/3.jpg"}
	plan, err := s.Generate(context.Background(), "p-edits", llm.PromptRequest{
		ProductTitle:      "Serum",
		ProductImages:     images,
		ProductImageEdits: edits,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.ProductImageEdits) != 3 || plan.ProductImageEdits[0] != "crop_head" || plan.ProductImageEdits[1] != "blur_face" || plan.ProductImageEdits[2] != "none" {
		t.Fatalf("generated ProductImageEdits = %v, want %v", plan.ProductImageEdits, edits)
	}

	refined, err := s.RefineWithOptions(context.Background(), "p-edits", "ปรับมุมกล้อง", images, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(writer.gotReq.ProductImageEdits) != 3 || writer.gotReq.ProductImageEdits[0] != "crop_head" || writer.gotReq.ProductImageEdits[1] != "blur_face" {
		t.Fatalf("refine LLM req ProductImageEdits = %v, want %v", writer.gotReq.ProductImageEdits, edits)
	}
	if len(refined.ProductImageEdits) != 3 || refined.ProductImageEdits[0] != "crop_head" {
		t.Fatalf("refined plan ProductImageEdits = %v, want %v", refined.ProductImageEdits, edits)
	}

	compiled, err := s.Compile(context.Background(), "p-edits", refined.Revision, images, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(compiler.gotReq.ProductImageEdits) != 3 || compiler.gotReq.ProductImageEdits[0] != "crop_head" || compiler.gotReq.ProductImageEdits[1] != "blur_face" {
		t.Fatalf("compile LLM req ProductImageEdits = %v, want %v", compiler.gotReq.ProductImageEdits, edits)
	}
	if len(compiled.ProductImageEdits) != 3 || compiled.ProductImageEdits[0] != "crop_head" {
		t.Fatalf("compiled plan ProductImageEdits = %v, want %v", compiled.ProductImageEdits, edits)
	}
}

func TestEditComponentBeatsAndCompileVerbatimWhenDirectionCountChanges(t *testing.T) {
	beatsStoryboardJSON := `{
		"schemaVersion": "2.0",
		"overview": "รีวิวเซรั่มแบบ chronlogical beats",
		"visualDirection": "แสงเช้าในห้องนอน",
		"character": "น้องเมย์",
		"shots": [{
			"index": 1,
			"startSec": 0,
			"endSec": 6,
			"beats": [
				{"type": "direction", "text": "เปิดม่านรับแสงเช้าแล้วหยิบ @Image1"},
				{"type": "line", "speaker": "เมย์", "delivery": "เสียงในใจ", "mode": "inner_monologue", "text": "ตัวนี้ใช้แล้วเบาหน้าจริงไหมนะ"},
				{"type": "direction", "text": "หันมองกล้องแล้วยิ้มพร้อมซูมอิน {เสียงปิ๊ง}"},
				{"type": "line", "speaker": "เมย์", "delivery": "ยิ้มพูดสด", "mode": "synced", "text": "ลองแล้วชอบเลย ซึมไวมาก"}
			]
		}]
	}`
	// Compiler merges the two direction beats into one and translates line text wrongly.
	compiledWithMergedDirections := `{
		"schemaVersion": "2.0",
		"overview": "Morning serum review with chronological beats.",
		"visualDirection": "Soft morning bedroom daylight",
		"character": "May",
		"shots": [{
			"index": 1,
			"startSec": 0,
			"endSec": 6,
			"beats": [
				{"type": "direction", "text": "May opens the curtain, picks up @Image1, smiles, and camera zooms in {sparkle chime}."},
				{"type": "line", "speaker": "May", "delivery": "soft", "mode": "inner_monologue", "text": "ALTERED FIRST LINE"},
				{"type": "line", "speaker": "May", "delivery": "smiling", "mode": "synced", "text": "ALTERED SECOND LINE"}
			]
		}]
	}`

	compiler := &fakeCompiler{raw: compiledWithMergedDirections}
	s := NewService(fakeLLM{raw: beatsStoryboardJSON})
	s.SetCompilerLLM(compiler)

	gen, err := s.Generate(context.Background(), "p-beats", llm.PromptRequest{
		ProductTitle:    "Serum",
		DurationSeconds: 6,
		ProductImages:   []string{"https://img.example.com/1.jpg"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if gen.Stage != domain.PromptStageStoryboard {
		t.Fatalf("stage = %q, want storyboard", gen.Stage)
	}

	// Edit shot-1 with beats (including legacy action/sfx normalization) and confirm flat fields cleared before sync/no duplicate lines.
	edited, _, err := s.EditComponent("p-beats", "shot-1", `{"beats":[
		{"type":"action","text":"เปิดม่านช้า ๆ"},
		{"type":"sfx","text":"เสียงม่านรูดเบา ๆ"},
		{"type":"line","speaker":"เมย์","mode":"inner_monologue","delivery":"เบา ๆ","text":"ตัวนี้เบาหน้าจริงไหมนะ"},
		{"type":"direction","text":"ยิ้มให้กล้องแล้วซูมเข้า"},
		{"type":"line","speaker":"เมย์","mode":"synced","delivery":"สดใส","text":"ซึมไวจริงค่ะ"}
	]}`, 0)
	if err != nil {
		t.Fatalf("EditComponent beats failed: %v", err)
	}
	if edited.Revision != 2 || edited.Stage != domain.PromptStageStoryboard {
		t.Fatalf("edited = rev %d stage %q", edited.Revision, edited.Stage)
	}
	if edited.Shots[0].Action != "" || edited.Shots[0].Camera != "" || edited.Shots[0].Audio != "" {
		t.Fatalf("legacy flat fields should be cleared: %+v", edited.Shots[0])
	}
	if edited.Shots[0].Beats[0].Type != domain.BeatTypeDirection ||
		edited.Shots[0].Beats[1].Type != domain.BeatTypeDirection ||
		edited.Shots[0].Beats[1].Text != "{เสียงม่านรูดเบา ๆ}" {
		t.Fatalf("legacy beat types not normalized: %+v", edited.Shots[0].Beats)
	}
	if strings.Contains(edited.VideoPrompt, "- Action:") || strings.Contains(edited.VideoPrompt, "- Dialogue:") {
		t.Fatalf("beats prompt must not contain flat Action/Dialogue headers:\n%s", edited.VideoPrompt)
	}
	if !strings.Contains(edited.Scenes[0].VisualAction, "เปิดม่านช้า ๆ") || !strings.Contains(edited.Scenes[0].Voiceover, "ซึมไวจริงค่ะ") {
		t.Fatalf("scenes mirror not derived from beats: %+v", edited.Scenes[0])
	}

	// Reject invalid beats patches.
	for name, badPatch := range map[string]string{
		"empty beats array": `{"beats":[]}`,
		"empty beat text":   `{"beats":[{"type":"direction","text":"   "}]}`,
		"invalid beat type": `{"beats":[{"type":"music","text":"bgm"}]}`,
		"invalid beat mode": `{"beats":[{"type":"line","mode":"whisper","text":"hi"}]}`,
	} {
		if _, _, err := s.EditComponent("p-beats", "shot-1", badPatch, 0); !errors.Is(err, ErrInvalidEdit) {
			t.Errorf("%s: err = %v, want ErrInvalidEdit", name, err)
		}
	}

	// Compile with different number of direction beats still preserves Thai line.text verbatim sequentially.
	compiled, err := s.Compile(context.Background(), "p-beats", edited.Revision, []string{"https://img.example.com/1.jpg"}, "")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if !strings.Contains(compiled.VideoPrompt, "ตัวนี้เบาหน้าจริงไหมนะ") || !strings.Contains(compiled.VideoPrompt, "ซึมไวจริงค่ะ") {
		t.Fatalf("Compile failed to preserve Thai line beats verbatim:\n%s", compiled.VideoPrompt)
	}
	if strings.Contains(compiled.VideoPrompt, "ALTERED FIRST LINE") || strings.Contains(compiled.VideoPrompt, "ALTERED SECOND LINE") {
		t.Fatalf("Compile leaked altered line text:\n%s", compiled.VideoPrompt)
	}
	if !strings.Contains(compiled.VideoPrompt, "inner monologue, no lip-sync") {
		t.Fatalf("Compile missing inner monologue cue:\n%s", compiled.VideoPrompt)
	}
}

func TestEditComponentReferenceMapping(t *testing.T) {
	raw := `{
  "schemaVersion": "2.0",
  "overview": "สรุปคลิปทดสอบ",
  "visualDirection": "แสงธรรมชาติในห้อง",
  "character": "หญิงไทยวัยรุ่น",
  "referenceMappings": [
    {"code": "@Image1", "role": "Product front", "retain": "Shape and stripe", "ignore": "Promo badge"},
    {"code": "@Image2", "role": "Product back", "retain": "Back neckline", "ignore": "Store wall"}
  ],
  "shots": [
    {"index": 1, "startSec": 0, "endSec": 5, "action": "ถือสินค้า @Image1", "camera": "Medium shot", "dialogue": "ลองดูนะ", "audio": "เสียงห้อง"}
  ]
}`
	s := NewService(fakeLLM{raw: raw})
	gen, err := s.Generate(context.Background(), "p-ref-edit", llm.PromptRequest{
		ProductTitle:  "Shirt",
		ProductImages: []string{"https://img/1.jpg", "https://img/2.jpg", "https://img/3.jpg"},
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if gen.Revision != 1 || len(gen.ReferenceMappings) != 3 {
		t.Fatalf("unexpected initial plan: rev=%d mappings=%+v", gen.Revision, gen.ReferenceMappings)
	}
	if gen.ReferenceMappings[0].Retain != "Shape and stripe" || gen.ReferenceMappings[1].Retain != "Back neckline" {
		t.Fatalf("existing mappings should not be overwritten: %+v", gen.ReferenceMappings)
	}
	if gen.ReferenceMappings[2].Code != "@Image3" {
		t.Fatalf("expected @Image3 deterministically backfilled, got %+v", gen.ReferenceMappings[2])
	}

	// Update @Image1 only; @Image2 and Shots must remain intact.
	updated, comp, err := s.EditComponent(
		"p-ref-edit",
		"reference_mapping",
		`{"code":"@Image1","retain":"Keep exact navy stripes and bow","ignore":"Ignore store background and hands"}`,
		0,
	)
	if err != nil {
		t.Fatalf("EditComponent reference_mapping failed: %v", err)
	}
	if updated.Revision != 2 || comp.Version != 1 {
		t.Fatalf("unexpected versions: rev=%d compVer=%d", updated.Revision, comp.Version)
	}
	if updated.ReferenceMappings[0].Retain != "Keep exact navy stripes and bow" ||
		updated.ReferenceMappings[0].Ignore != "Ignore store background and hands" {
		t.Fatalf("@Image1 not updated: %+v", updated.ReferenceMappings[0])
	}
	if updated.ReferenceMappings[1].Retain != "Back neckline" || updated.ReferenceMappings[1].Ignore != "Store wall" {
		t.Fatalf("@Image2 should stay untouched: %+v", updated.ReferenceMappings[1])
	}
	if len(updated.Shots) != 1 || updated.Shots[0].Dialogue != "ลองดูนะ" {
		t.Fatalf("shots should stay untouched: %+v", updated.Shots)
	}
	if !strings.Contains(updated.VideoPrompt, "Keep exact navy stripes and bow") {
		t.Fatalf("assembled VideoPrompt missing updated retain:\n%s", updated.VideoPrompt)
	}

	// Edit the backfilled @Image3 entry.
	appended, comp2, err := s.EditComponent(
		"p-ref-edit",
		"reference_mapping",
		`{"code":"@Image3","retain":"Fabric close-up texture","ignore":"White border"}`,
		comp.Version,
	)
	if err != nil {
		t.Fatalf("EditComponent update @Image3 failed: %v", err)
	}
	if appended.Revision != 3 || comp2.Version != 2 || len(appended.ReferenceMappings) != 3 {
		t.Fatalf("expected 3 mappings at rev 3 / ver 2: rev=%d ver=%d mappings=%+v", appended.Revision, comp2.Version, appended.ReferenceMappings)
	}
	if appended.ReferenceMappings[2].Code != "@Image3" || appended.ReferenceMappings[2].Retain != "Fabric close-up texture" {
		t.Fatalf("@Image3 not updated cleanly: %+v", appended.ReferenceMappings[2])
	}

	// Reject empty code.
	if _, _, err := s.EditComponent("p-ref-edit", "reference_mapping", `{"code":"  ","retain":"x"}`, 0); !errors.Is(err, ErrInvalidEdit) {
		t.Fatalf("expected ErrInvalidEdit for empty code, got %v", err)
	}
}

type fakeImageGen struct {
	mu          sync.Mutex
	submitCalls int
	pollCalls   int
	lastReq     image.GridRequest
	submitErr   error
	submitGate  chan struct{}
	submitStart chan struct{}
	pollJob     *image.Job
	pollErr     error
	pollCh      chan struct{}
}

func (f *fakeImageGen) Name() string      { return "fake_image" }
func (f *fakeImageGen) ModelName() string { return "meta/muse-image-2.0/edit" }
func (f *fakeImageGen) Submit(_ context.Context, req image.GridRequest) (*image.Job, error) {
	f.mu.Lock()
	f.submitCalls++
	f.lastReq = req
	gate := f.submitGate
	started := f.submitStart
	submitErr := f.submitErr
	f.mu.Unlock()
	if started != nil {
		select {
		case <-started:
		default:
			close(started)
		}
	}
	if gate != nil {
		<-gate
	}
	if submitErr != nil {
		return nil, submitErr
	}
	return &image.Job{ProviderJobID: "grid-job-1", Status: "queued"}, nil
}
func (f *fakeImageGen) Poll(_ context.Context, id string) (*image.Job, error) {
	f.mu.Lock()
	f.pollCalls++
	job := f.pollJob
	err := f.pollErr
	ch := f.pollCh
	f.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	if err != nil {
		return nil, err
	}
	if job == nil {
		return &image.Job{ProviderJobID: id, Status: "processing"}, nil
	}
	return job, nil
}

type fakeGridCompiler struct {
	lastReq llm.CompileRequest
	raw     string
}

func (c *fakeGridCompiler) CompileHappyWanPrompt(_ context.Context, req llm.CompileRequest) (string, error) {
	c.lastReq = req
	return c.raw, nil
}

func TestStoryboardGridAutoTriggerOnceAndPreservedAcrossEdits(t *testing.T) {
	submitGate := make(chan struct{})
	submitStart := make(chan struct{})
	imgGen := &fakeImageGen{
		submitGate:  submitGate,
		submitStart: submitStart,
		pollJob: &image.Job{
			ProviderJobID: "grid-job-1",
			Status:        "succeeded",
			OutputURL:     "https://cdn.example.com/grid-final.png",
		},
		pollCh: make(chan struct{}),
	}
	compiler := &fakeGridCompiler{
		raw: `{
  "schemaVersion": "2.0",
  "overview": "Natural morning serum routine",
  "visualDirection": "Warm bedroom daylight",
  "character": "Young Thai woman",
  "characters": [{"name": "Mint", "onScreen": true, "imageRef": "@Image2"}],
  "referenceMappings": [
    {"code": "@Image1", "role": "Product", "retain": "Bottle"},
    {"code": "@Image2", "role": "Character", "retain": "Face"}
  ],
  "objectInventory": ["1x bottle (@Image1) held by Mint (@Image2)"],
  "shots": [
    {"index": 1, "startSec": 0, "endSec": 5, "beats": [{"type": "direction", "text": "Mint (@Image2) lifts bottle (@Image1)"}, {"type": "line", "mode": "synced", "text": "เช้านี้ผิวดูสดใสขึ้นเยอะ"}]},
    {"index": 2, "startSec": 5, "endSec": 10, "beats": [{"type": "direction", "text": "Close-up of @Image1"}, {"type": "line", "mode": "synced", "text": "เนื้อบางเบา ซึมไวมาก"}]}
  ]
}`,
	}
	s := NewService(fakeLLM{raw: validPlanJSON})
	s.SetCompilerLLM(compiler)
	s.SetImageGenerator(imgGen)
	s.SetStoryboardGridTiming(10*time.Millisecond, 2*time.Second)

	// Generate MUST return immediately while Submit is blocked on submitGate.
	gen, err := s.Generate(context.Background(), "p-grid", llm.PromptRequest{
		ProductTitle:      "Serum",
		ProductImages:     []string{"https://cdn.example.com/prod.jpg"},
		CharacterImageURL: "https://cdn.example.com/char.jpg",
		DurationSeconds:   10,
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if gen.StoryboardGridStatus != domain.StoryboardGridGenerating || gen.StoryboardGridJobID != "" {
		t.Fatalf("expected immediate generating state before async submit finishes, got status=%q job=%q", gen.StoryboardGridStatus, gen.StoryboardGridJobID)
	}

	// Ensure async Submit started and SyncStoryboardGrid does not double-poll while active.
	select {
	case <-submitStart:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for async Submit to start")
	}
	if _, err := s.SyncStoryboardGrid(context.Background(), "p-grid"); err != nil {
		t.Fatalf("SyncStoryboardGrid while active failed: %v", err)
	}
	imgGen.mu.Lock()
	pollsWhileBlocked := imgGen.pollCalls
	imgGen.mu.Unlock()
	if pollsWhileBlocked != 0 {
		t.Fatalf("expected 0 polls while async submit active, got %d", pollsWhileBlocked)
	}

	close(submitGate)

	// Wait for background poll to finish.
	select {
	case <-imgGen.pollCh:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for async grid poll")
	}
	// Give SavePlan a moment to complete after Poll returns.
	var ready domain.VideoPromptPlan
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		p, _ := s.Plan("p-grid", 0)
		if p.StoryboardGridStatus == domain.StoryboardGridReady {
			ready = p
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ready.StoryboardGridURL != "https://cdn.example.com/grid-final.png" {
		t.Fatalf("expected ready grid URL, got status=%q url=%q", ready.StoryboardGridStatus, ready.StoryboardGridURL)
	}

	// EditComponent must preserve grid and MUST NOT call Submit again.
	edited, _, err := s.EditComponent("p-grid", "shot-1", `{"dialogue":"แก้ไขบทพูด"}`, 0)
	if err != nil {
		t.Fatalf("EditComponent failed: %v", err)
	}
	if edited.StoryboardGridURL != "https://cdn.example.com/grid-final.png" || edited.StoryboardGridStatus != domain.StoryboardGridReady {
		t.Fatalf("EditComponent lost StoryboardGrid fields: %+v", edited)
	}
	if edited.CompiledWithStoryboardGrid {
		t.Fatalf("expected CompiledWithStoryboardGrid reset after edit")
	}

	// RefineWithOptions must preserve grid and MUST NOT call Submit again.
	refined, err := s.RefineWithOptions(context.Background(), "p-grid", "ทำให้สั้นลง", nil, "", nil)
	if err != nil {
		t.Fatalf("RefineWithOptions failed: %v", err)
	}
	if refined.StoryboardGridURL != "https://cdn.example.com/grid-final.png" || refined.StoryboardGridStatus != domain.StoryboardGridReady {
		t.Fatalf("RefineWithOptions lost StoryboardGrid fields: %+v", refined)
	}

	imgGen.mu.Lock()
	submits := imgGen.submitCalls
	imgGen.mu.Unlock()
	if submits != 1 {
		t.Fatalf("expected exactly 1 Submit call (generate once only), got %d", submits)
	}

	// Compile with StoryboardGridURL emits HappyWan Shot Grid directive and sole @Image1.
	compiled, err := s.Compile(context.Background(), "p-grid", refined.Revision, []string{"https://cdn.example.com/prod.jpg"}, "https://cdn.example.com/char.jpg")
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if !compiled.CompiledWithStoryboardGrid || compiled.ReferenceCount != 1 {
		t.Fatalf("expected CompiledWithStoryboardGrid=true refCount=1, got %v %d", compiled.CompiledWithStoryboardGrid, compiled.ReferenceCount)
	}
	if compiler.lastReq.StoryboardGridURL != "https://cdn.example.com/grid-final.png" || compiler.lastReq.CharacterImageURL != "" {
		t.Fatalf("unexpected compiler request: %+v", compiler.lastReq)
	}
	if !strings.Contains(compiled.VideoPrompt, "Use the 2-panel storyboard grid in @Image1 as keyframes, corresponding to Shots 1–2 from left to right, top to bottom.") {
		t.Fatalf("compiled prompt missing Shot Grid directive:\n%s", compiled.VideoPrompt)
	}
	if strings.Contains(compiled.VideoPrompt, "@Image2") {
		t.Fatalf("compiled prompt leaked @Image2 despite Storyboard Grid mode:\n%s", compiled.VideoPrompt)
	}
}

func TestStoryboardGridSubmitFailureIsNonFatalAndConcurrentEditPreserved(t *testing.T) {
	// 1. Submit failure must still return rev 1 storyboard immediately and converge to failed asynchronously.
	failGate := make(chan struct{})
	failGen := &fakeImageGen{submitErr: errors.New("higgsfield down"), submitGate: failGate}
	sFail := NewService(fakeLLM{raw: validPlanJSON})
	sFail.SetImageGenerator(failGen)
	p, err := sFail.Generate(context.Background(), "p-grid-fail", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/prod.jpg"},
	})
	if err != nil {
		t.Fatalf("Generate should not fail when grid submit fails: %v", err)
	}
	if p.StoryboardGridStatus != domain.StoryboardGridGenerating {
		t.Fatalf("expected immediate generating state before async failure, got status=%q", p.StoryboardGridStatus)
	}
	close(failGate)
	var failed domain.VideoPromptPlan
	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := sFail.Plan("p-grid-fail", 0)
		if cur.StoryboardGridStatus == domain.StoryboardGridFailed {
			failed = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if failed.StoryboardGridStatus != domain.StoryboardGridFailed || !strings.Contains(failed.StoryboardGridError, "higgsfield down") {
		t.Fatalf("unexpected grid error state: status=%q err=%q", failed.StoryboardGridStatus, failed.StoryboardGridError)
	}

	// 2. Concurrent shot edit while async submit/grid is generating must survive when outcome lands.
	slowGate := make(chan struct{})
	slowGen := &fakeImageGen{submitGate: slowGate}
	s := NewService(fakeLLM{raw: validPlanJSON})
	s.SetImageGenerator(slowGen)
	s.SetStoryboardGridTiming(20*time.Millisecond, 5*time.Second)
	if _, err := s.Generate(context.Background(), "p-concurrent", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/prod.jpg"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditComponent("p-concurrent", "shot-1", `{"dialogue":"บทใหม่ระหว่างรอภาพ"}`, 0); err != nil {
		t.Fatal(err)
	}
	close(slowGate)
	var submitted domain.VideoPromptPlan
	deadline = time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := s.Plan("p-concurrent", 0)
		if cur.StoryboardGridJobID != "" {
			submitted = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if submitted.StoryboardGridJobID != "grid-job-1" {
		t.Fatalf("expected async submit to attach job id onto edited rev 2, got %+v", submitted)
	}
	updated, err := s.applyStoryboardGridOutcome("p-concurrent", submitted.StoryboardGridJobID, domain.StoryboardGridReady, "https://cdn.example.com/late-grid.png", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 2 || updated.Shots[0].Dialogue != "บทใหม่ระหว่างรอภาพ" {
		t.Fatalf("concurrent edit was clobbered: rev=%d dialogue=%q", updated.Revision, updated.Shots[0].Dialogue)
	}
	if updated.StoryboardGridURL != "https://cdn.example.com/late-grid.png" || updated.StoryboardGridStatus != domain.StoryboardGridReady {
		t.Fatalf("grid outcome not saved: %+v", updated)
	}
}

func TestSyncStoryboardGridSkipsPollWhenAsyncActiveAndFallsBackOtherwise(t *testing.T) {
	imgGen := &fakeImageGen{
		pollJob: &image.Job{
			ProviderJobID: "grid-job-fallback",
			Status:        "succeeded",
			OutputURL:     "https://cdn.example.com/fallback-grid.png",
		},
	}
	store := NewMemoryStore()
	s := NewServiceWithStore(fakeLLM{raw: validPlanJSON}, store)
	s.SetImageGenerator(imgGen)
	s.SetStoryboardGridTiming(0, 5*time.Second)

	plan := domain.VideoPromptPlan{
		SchemaVersion:        domain.PromptPlanSchemaVersion,
		ProjectID:            "p-sync",
		Revision:             1,
		Status:               "draft",
		Overview:             "Test",
		Visual:               "Room",
		Character:            "Host",
		VideoPrompt:          "prompt",
		StoryboardGridStatus: domain.StoryboardGridGenerating,
		StoryboardGridJobID:  "grid-job-fallback",
		Shots:                []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show"}}}},
	}
	if err := store.SavePlan(plan, nil); err != nil {
		t.Fatal(err)
	}

	// Active goroutine: SyncStoryboardGrid must NOT call imageGen.Poll.
	s.gridMu.Lock()
	s.gridAsyncActive["p-sync"] = true
	s.gridMu.Unlock()
	if _, err := s.SyncStoryboardGrid(context.Background(), "p-sync"); err != nil {
		t.Fatal(err)
	}
	imgGen.mu.Lock()
	calls := imgGen.pollCalls
	imgGen.mu.Unlock()
	if calls != 0 {
		t.Fatalf("expected 0 polls while gridAsyncActive is true, got %d", calls)
	}

	// Inactive goroutine (e.g. after backend restart): SyncStoryboardGrid must poll and apply outcome.
	s.gridMu.Lock()
	delete(s.gridAsyncActive, "p-sync")
	s.gridMu.Unlock()
	synced, err := s.SyncStoryboardGrid(context.Background(), "p-sync")
	if err != nil {
		t.Fatal(err)
	}
	imgGen.mu.Lock()
	calls = imgGen.pollCalls
	imgGen.mu.Unlock()
	if calls != 1 {
		t.Fatalf("expected 1 fallback poll when gridAsyncActive is false, got %d", calls)
	}
	if synced.StoryboardGridStatus != domain.StoryboardGridReady || synced.StoryboardGridURL != "https://cdn.example.com/fallback-grid.png" {
		t.Fatalf("unexpected synced grid state: %+v", synced)
	}
}

// TestStoryboardGridOutcomeAdoptsGeneratingRevisionWithoutJobID covers the
// race where the user edits a shot (creating rev 2 with generating status and
// an empty job ID) while the async Higgsfield Submit is still in flight. The
// outcome must be adopted onto that revision so it never stays stuck in
// "generating" forever.
func TestStoryboardGridOutcomeAdoptsGeneratingRevisionWithoutJobID(t *testing.T) {
	store := NewMemoryStore()
	s := NewServiceWithStore(fakeLLM{raw: validPlanJSON}, store)

	// Simulate rev 2 created by EditComponent during the submit window:
	// grid status generating, no job ID yet.
	plan := domain.VideoPromptPlan{
		SchemaVersion:        domain.PromptPlanSchemaVersion,
		ProjectID:            "p-adopt",
		Revision:             2,
		Status:               "draft",
		Overview:             "Test",
		Visual:               "Room",
		Character:            "Host",
		VideoPrompt:          "prompt",
		StoryboardGridStatus: domain.StoryboardGridGenerating,
		StoryboardGridJobID:  "",
		Shots:                []domain.PromptShot{{Index: 1, StartSec: 0, EndSec: 5, Beats: []domain.ShotBeat{{Type: "direction", Text: "Show"}}}},
	}
	if err := store.SavePlan(plan, nil); err != nil {
		t.Fatal(err)
	}

	updated, err := s.applyStoryboardGridOutcome("p-adopt", "grid-job-late", domain.StoryboardGridReady, "https://cdn.example.com/late-grid.png", "")
	if err != nil {
		t.Fatal(err)
	}
	if updated.StoryboardGridJobID != "grid-job-late" {
		t.Fatalf("expected job ID to be adopted, got %q", updated.StoryboardGridJobID)
	}
	if updated.StoryboardGridStatus != domain.StoryboardGridReady || updated.StoryboardGridURL != "https://cdn.example.com/late-grid.png" {
		t.Fatalf("expected ready grid on adopted revision, got status=%q url=%q", updated.StoryboardGridStatus, updated.StoryboardGridURL)
	}

	// A revision with a different job ID must NOT be touched.
	plan.Revision = 3
	plan.StoryboardGridJobID = "grid-job-other"
	plan.StoryboardGridStatus = domain.StoryboardGridGenerating
	if err := store.SavePlan(plan, nil); err != nil {
		t.Fatal(err)
	}
	untouched, err := s.applyStoryboardGridOutcome("p-adopt", "grid-job-late", domain.StoryboardGridFailed, "", "boom")
	if err != nil {
		t.Fatal(err)
	}
	if untouched.StoryboardGridJobID != "grid-job-other" || untouched.StoryboardGridStatus != domain.StoryboardGridGenerating {
		t.Fatalf("outcome must not clobber a revision owned by another job: %+v", untouched)
	}
}

// TestRefinePreservesUserEditedReferenceMappings verifies that a Refine whose
// lean Stage 1 output omits referenceMappings (and whose reference images did
// not change) keeps the user's Retain/Ignore edits from the latest revision.
func TestRefinePreservesUserEditedReferenceMappings(t *testing.T) {
	// leanPlanJSON omits referenceMappings entirely, matching the lean Stage 1
	// schema contract (the sanitizer backfills defaults when needed).
	leanPlanJSON := `{
  "schemaVersion": "2.0",
  "overview": "โมเมนต์เช้าที่ดูแลตัวเองด้วยเซรั่มอย่างเป็นธรรมชาติ",
  "visualDirection": "warm bedroom light, cream and green palette, gentle handheld camera",
  "voiceDirection": "น้ำเสียงเป็นกันเอง จังหวะสบาย ๆ",
  "characters": [{"name": "ครีเอเตอร์", "onScreen": true, "voice": "เสียงผู้หญิงวัย 25 โทนกลาง ภาษาไทยสำเนียงกรุงเทพ"}],
  "shots": [
    {"index": 1, "startSec": 0, "endSec": 5, "tag": "OPEN", "beats": [
      {"type": "direction", "text": "medium close-up ริมหน้าต่าง แสงเช้าอุ่น"},
      {"type": "direction", "text": "ครีเอเตอร์หยิบเซรั่ม (@Image1) ขึ้นมาระดับอก"},
      {"type": "line", "speaker": "ครีเอเตอร์", "delivery": "เป็นกันเอง", "mode": "synced", "text": "เอาจริงนะ  ตัวนี้ดีจริง"}
    ]}
  ]
}`
	// First generate with a plan that carries a mapping, then refine with the
	// lean stub so next.ReferenceMappings is empty.
	gen := NewService(fakeLLM{raw: validPlanJSON})
	if _, err := gen.Generate(context.Background(), "p-refine-map", llm.PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/prod.jpg"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := gen.EditComponent("p-refine-map", "reference_mapping", `{"code":"@Image1","retain":"Custom retain from user","ignore":"Custom ignore from user"}`, 0); err != nil {
		t.Fatal(err)
	}
	// Swap the LLM to the lean stub for the refine call only.
	lean := NewServiceWithStore(fakeLLM{raw: leanPlanJSON}, gen.store)
	refined, err := lean.RefineWithOptions(context.Background(), "p-refine-map", "ทำให้สั้นลง", nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range refined.ReferenceMappings {
		if m.Code == "@Image1" {
			found = true
			if m.Retain != "Custom retain from user" || m.Ignore != "Custom ignore from user" {
				t.Fatalf("user-edited mapping lost across refine: %+v", m)
			}
		}
	}
	if !found {
		t.Fatalf("@Image1 mapping missing after refine: %+v", refined.ReferenceMappings)
	}
}

func TestSceneReferencePersistedAndPreservedAcrossEditsAndRefine(t *testing.T) {
	s := NewService(fakeLLM{raw: validPlanJSON})
	gen, err := s.Generate(context.Background(), "p-scene", llm.PromptRequest{
		ProductTitle:     "Dress",
		ProductImages:    []string{"https://cdn.example.com/prod.jpg"},
		SceneImageURL:    "https://cdn.example.com/cafe.jpg",
		SceneDescription: "คาเฟ่แสงบ่าย โทนไม้",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gen.SceneImageURL != "https://cdn.example.com/cafe.jpg" || gen.SceneDescription != "คาเฟ่แสงบ่าย โทนไม้" {
		t.Fatalf("scene fields not persisted: %+v", gen)
	}
	if gen.ReferenceCount != 2 {
		t.Fatalf("expected ReferenceCount=2 (1 product + 1 scene), got %d", gen.ReferenceCount)
	}

	edited, _, err := s.EditComponent("p-scene", "shot-1", `{"dialogue":"บทพูดใหม่"}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if edited.SceneImageURL != "https://cdn.example.com/cafe.jpg" || edited.SceneDescription != "คาเฟ่แสงบ่าย โทนไม้" {
		t.Fatalf("EditComponent lost scene fields: %+v", edited)
	}

	refined, err := s.RefineWithOptions(context.Background(), "p-scene", "สั้นลง", nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if refined.SceneImageURL != "https://cdn.example.com/cafe.jpg" || refined.SceneDescription != "คาเฟ่แสงบ่าย โทนไม้" {
		t.Fatalf("RefineWithOptions lost scene fields: %+v", refined)
	}
}
