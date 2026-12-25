package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
