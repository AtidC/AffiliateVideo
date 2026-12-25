package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
)

type stubLLM struct{ raw string }

func (s stubLLM) Name() string { return "stub" }
func (s stubLLM) GenerateCreativePlan(ctx context.Context, req llm.CreativeRequest) (string, error) {
	return s.raw, nil
}

const planJSON = `{
  "schemaVersion": "1.4",
  "projectId": "x",
  "revision": 1,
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
  "status": "draft",
  "createdAt": "2026-01-01T00:00:00Z"
}`

func newCreativeServer() *Server {
	return NewWithCreative(creative.NewService(stubLLM{raw: planJSON}))
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRefineEndpointCreatesDraft(t *testing.T) {
	h := newCreativeServer().Handler()
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p1/refine", map[string]any{
		"feedback": "keep the product stationary",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("refine status = %d body=%s", rec.Code, rec.Body.String())
	}
	var plan map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan["revision"] != float64(2) || plan["status"] != "draft" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestCreativePreviewAndEditFlow(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
		"productFacts": []string{"title: Serum"},
		"format":       "9:16",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/creative-plans/1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get plan status = %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/creative-components/concept", map[string]any{
		"content":         "new concept",
		"expectedVersion": 1,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("edit status = %d body=%s", rec.Code, rec.Body.String())
	}
	var edited struct {
		Plan struct {
			Revision int    `json:"revision"`
			Concept  string `json:"concept"`
			Audience string `json:"audience"`
		} `json:"plan"`
		Component struct {
			Version int `json:"version"`
		} `json:"component"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &edited); err != nil {
		t.Fatal(err)
	}
	if edited.Plan.Revision != 2 || edited.Plan.Concept != "new concept" || edited.Plan.Audience != "working adults" || edited.Component.Version != 2 {
		t.Fatalf("edited = %+v", edited)
	}

	// Stale version is rejected.
	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/creative-components/concept", map[string]any{
		"content":         "stale",
		"expectedVersion": 1,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale edit status = %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/creative-components", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list components status = %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p1/approve", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve status = %d", rec.Code)
	}
	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/creative-components/concept", map[string]any{
		"content":         "after approval",
		"expectedVersion": 2,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("edit after approve status = %d", rec.Code)
	}
}

func TestCreativePreviewNotConfigured(t *testing.T) {
	s := NewWithCreative(creative.NewService(llm.NewOpenAICompatClient("", "", "")))
	rec := doJSON(t, s.Handler(), http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreativePreviewRequiresTitle(t *testing.T) {
	s := newCreativeServer()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestGetPlanLatestAndZero(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	if _, _, err := s.creative.EditComponent("p1", "concept", "second revision", 1); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/v1/projects/p1/creative-plans/latest", "/v1/projects/p1/creative-plans/0"} {
		rec := doJSON(t, h, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, rec.Code, rec.Body.String())
		}
		var plan struct {
			Revision int    `json:"revision"`
			Concept  string `json:"concept"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		if plan.Revision != 2 || plan.Concept != "second revision" {
			t.Fatalf("%s plan = %+v", path, plan)
		}
	}
}

type qaStubLLM struct {
	stubLLM
	calls int
}

func (q *qaStubLLM) CheckPromptQA(ctx context.Context, req llm.QACheckRequest) (string, error) {
	q.calls++
	return `{"status":"warning","summary":"ตรวจพบความเสี่ยง","issues":[{"severity":"warning","category":"physics","message":"ของลอย"}]}`, nil
}

func TestQACheckEndpointCaches(t *testing.T) {
	client := &qaStubLLM{stubLLM: stubLLM{raw: planJSON}}
	s := NewWithCreative(creative.NewService(client))
	h := s.Handler()

	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}

	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/qa-check", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("qa-check status = %d body=%s", rec.Code, rec.Body.String())
	}
	var report struct {
		ProjectID string `json:"projectId"`
		Revision  int    `json:"revision"`
		Status    string `json:"status"`
		Cached    bool   `json:"cached"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.ProjectID != "p1" || report.Revision != 1 || report.Status != "warning" || report.Cached {
		t.Fatalf("report = %+v", report)
	}
	if client.calls != 1 {
		t.Fatalf("llm calls = %d, want 1", client.calls)
	}

	// Second call is served from cache.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p1/qa-check", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("qa-check second status = %d", rec.Code)
	}
	var cached struct {
		Cached bool `json:"cached"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cached)
	if !cached.Cached {
		t.Fatal("second qa-check should be cached")
	}
	if client.calls != 1 {
		t.Fatalf("llm calls after cache = %d, want 1", client.calls)
	}
}

func TestQACheckNotSupportedReturns501(t *testing.T) {
	// stubLLM does not implement llm.QAChecker.
	s := newCreativeServer()
	h := s.Handler()
	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/qa-check", map[string]any{})
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("qa-check status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Error.Code != "qa_not_supported" {
		t.Fatalf("error code = %q, want qa_not_supported", body.Error.Code)
	}
}

func TestQACheckInvalidBodyReturns400(t *testing.T) {
	client := &qaStubLLM{stubLLM: stubLLM{raw: planJSON}}
	s := NewWithCreative(creative.NewService(client))
	req := httptest.NewRequest(http.MethodPost, "/v1/projects/p1/qa-check", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d body=%s", rec.Code, rec.Body.String())
	}
}
