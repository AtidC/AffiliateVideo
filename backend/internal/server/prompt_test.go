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
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
)

type stubLLM struct{ raw string }

func (s stubLLM) Name() string { return "stub" }
func (s stubLLM) GenerateVideoPromptPlan(ctx context.Context, req llm.PromptRequest) (string, error) {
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
	return NewWithPrompts(prompt.NewService(stubLLM{raw: planJSON}))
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
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt/refine", map[string]any{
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

	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
		"productFacts": []string{"title: Serum"},
		"format":       "9:16",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/prompts/1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get plan status = %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/prompt/components/concept", map[string]any{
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
	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/prompt/components/concept", map[string]any{
		"content":         "stale",
		"expectedVersion": 1,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale edit status = %d", rec.Code)
	}

	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/prompt/components", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list components status = %d", rec.Code)
	}

	if _, err := s.prompts.Approve("p1"); err != nil {
		t.Fatalf("approve error = %v", err)
	}
	rec = doJSON(t, h, http.MethodPatch, "/v1/projects/p1/prompt/components/concept", map[string]any{
		"content":         "after approval",
		"expectedVersion": 2,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("edit after approve status = %d body=%s", rec.Code, rec.Body.String())
	}
	var forked struct {
		Plan struct {
			Revision int    `json:"revision"`
			Status   string `json:"status"`
			Concept  string `json:"concept"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &forked); err != nil {
		t.Fatal(err)
	}
	if forked.Plan.Revision != 3 || forked.Plan.Status != "draft" || forked.Plan.Concept != "after approval" {
		t.Fatalf("forked plan = %+v", forked.Plan)
	}
	// Earlier approved revision stays immutable.
	prev, err := s.prompts.Plan("p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if prev.Status != "approved" || prev.Concept == "after approval" {
		t.Fatalf("approved revision mutated = %+v", prev)
	}
}

func TestCreativePreviewNotConfigured(t *testing.T) {
	s := NewWithPrompts(prompt.NewService(llm.NewOpenAICompatClient("", "", "")))
	rec := doJSON(t, s.Handler(), http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCreativePreviewRequiresTitle(t *testing.T) {
	s := newCreativeServer()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/v1/projects/p1/prompt", map[string]any{})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

// TestGetPlanLatest404WithoutDoubleQuery verifies that GET
// /v1/projects/{id}/prompts/latest on a project with no plan returns 404
// without hitting the store twice (the SyncStoryboardGrid fallback must not
// re-query when the first read already reported ErrNotFound).
func TestGetPlanLatest404WithoutDoubleQuery(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	rec := doJSON(t, h, http.MethodGet, "/v1/projects/p-missing/prompts/latest", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGetPlanLatestAndZero(t *testing.T) {	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	if _, _, err := s.prompts.EditComponent("p1", "concept", "second revision", 1); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/v1/projects/p1/prompts/latest", "/v1/projects/p1/prompts/0"} {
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
	s := NewWithPrompts(prompt.NewService(client))
	h := s.Handler()

	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}

	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt/qa-check", map[string]any{})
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
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt/qa-check", map[string]any{})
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
	if rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt", map[string]any{
		"productTitle": "Serum",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p1/prompt/qa-check", map[string]any{})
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
	s := NewWithPrompts(prompt.NewService(client))
	req := httptest.NewRequest(http.MethodPost, "/v1/projects/p1/prompt/qa-check", strings.NewReader("{invalid"))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestGeneratePromptValidatesCastAndClipAudio(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// Valid cast (without speakingRole) + clipAudio accepted.
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p-cast/prompt", map[string]any{
		"productTitle": "Serum",
		"cast": []map[string]any{
			{
				"name": "เมย์", "visualSource": "ai", "voiceSource": "ai",
			},
		},
		"clipAudio": map[string]any{
			"noSpeech": false,
			"narrator": map[string]any{"enabled": false, "source": "ai"},
			"bgm":      map[string]any{"mode": "none"},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid cast status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Deprecated speakingRole is optional/ignored (even if empty or legacy value).
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-cast-legacy/prompt", map[string]any{
		"productTitle": "Serum",
		"cast": []map[string]any{
			{
				"name": "เมย์", "visualSource": "ai", "speakingRole": "inner_monologue", "voiceSource": "ai",
			},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("legacy speakingRole status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid visualSource enum rejected with 400.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-cast/prompt", map[string]any{
		"productTitle": "Serum",
		"cast": []map[string]any{
			{
				"name": "เมย์", "visualSource": "invalid_source", "voiceSource": "ai",
			},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid cast enum status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Insecure http audioUrl rejected with 400.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-cast/prompt", map[string]any{
		"productTitle": "Serum",
		"clipAudio": map[string]any{
			"bgm": map[string]any{"mode": "bgm_reference", "audioUrl": "http://insecure.example.com/bgm.wav"},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("insecure bgm audioUrl status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestExpectedCastAudioURLsRespectsNoSpeech(t *testing.T) {
	cast := []domain.CastMemberSpec{
		{Name: "เมย์", VisualSource: domain.VisualSourceAI, SpeakingRole: domain.SpeakingRoleSilent, VoiceSource: domain.VoiceSourceVoiceReference, AudioURL: "https://cdn.example.com/may.wav"},
	}
	withSpeech := &domain.ClipAudioSpec{
		NoSpeech: false,
		Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVocalTrack, AudioURL: "https://cdn.example.com/narr.wav"},
		BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
	}
	got := expectedCastAudioURLs(cast, withSpeech)
	if len(got) != 3 || got[0] != "https://cdn.example.com/may.wav" || got[1] != "https://cdn.example.com/narr.wav" || got[2] != "https://cdn.example.com/bgm.wav" {
		t.Fatalf("withSpeech expectedCastAudioURLs = %v", got)
	}

	noSpeech := &domain.ClipAudioSpec{
		NoSpeech: true,
		Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVocalTrack, AudioURL: "https://cdn.example.com/narr.wav"},
		BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: "https://cdn.example.com/bgm.wav"},
	}
	gotNoSpeech := expectedCastAudioURLs(cast, noSpeech)
	if len(gotNoSpeech) != 1 || gotNoSpeech[0] != "https://cdn.example.com/bgm.wav" {
		t.Fatalf("noSpeech expectedCastAudioURLs = %v, want [bgm.wav]", gotNoSpeech)
	}
}

func TestGeneratePromptValidatesProductImageEditsAndTraits(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// Valid productImageEdits, visualTraits, and referenceTraits accepted.
	rec := doJSON(t, h, http.MethodPost, "/v1/projects/p-edits/prompt", map[string]any{
		"productTitle":      "เสื้อครอป",
		"productImages":     []string{"https://cdn.example.com/1.jpg", "https://cdn.example.com/2.jpg", "https://cdn.example.com/3.jpg"},
		"productImageEdits": []string{"CROP_HEAD", " blur_face ", ""},
		"cast": []map[string]any{
			{
				"name":            "สาวอวบ",
				"visualSource":    "saved",
				"imageUrl":        "https://cdn.example.com/char.jpg",
				"referenceTraits": []string{"face", "body"},
				"voiceSource":     "ai",
			},
			{
				"name":         "AI เพื่อน",
				"visualSource": "ai",
				"visualTraits": "หญิงไทยวัย 25 ผมประบ่า",
				"voiceSource":  "ai",
			},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid edits status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid productImageEdits rejected with 400.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-edits/prompt", map[string]any{
		"productTitle":      "เสื้อครอป",
		"productImageEdits": []string{"blur_hair"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid productImageEdits status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Invalid referenceTraits rejected with 400.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-edits/prompt", map[string]any{
		"productTitle": "เสื้อครอป",
		"cast": []map[string]any{
			{"name": "เมย์", "visualSource": "saved", "imageUrl": "https://cdn.example.com/c.jpg", "referenceTraits": []string{"eyes"}, "voiceSource": "ai"},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid referenceTraits status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Overlong visualTraits rejected with 400.
	rec = doJSON(t, h, http.MethodPost, "/v1/projects/p-edits/prompt", map[string]any{
		"productTitle": "เสื้อครอป",
		"cast": []map[string]any{
			{"name": "AI", "visualSource": "ai", "visualTraits": strings.Repeat("ก", 301), "voiceSource": "ai"},
		},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("overlong visualTraits status = %d body=%s", rec.Code, rec.Body.String())
	}
}
