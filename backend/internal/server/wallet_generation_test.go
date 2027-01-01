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
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

func doJSONWithUser(t *testing.T, h http.Handler, method, path, userID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if userID != "" {
		req.Header.Set("X-User-ID", userID)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWalletEndpoints(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/wallet", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no user status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 5000, "idempotencyKey": "k1"}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("below minimum status = %d", rec.Code)
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 25000, "idempotencyKey": "k1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d body=%s", rec.Code, rec.Body.String())
	}
	// Duplicate idempotency key must not double-credit.
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 25000, "idempotencyKey": "k1"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate topup status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/wallet", "u1", nil)
	var w struct {
		Available int64 `json:"available"`
		Reserved  int64 `json:"reserved"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &w)
	if w.Available != 25000 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/wallet/transactions", "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("transactions status = %d", rec.Code)
	}
}

func TestEstimateEndpoint(t *testing.T) {
	h := NewWithServices(
		prompt.NewService(stubLLM{raw: planJSON}),
		wallet.NewLedger(),
		video.StubGenerator{},
		pricing.Config{Version: "test", THBPerSecond: 700},
	).Handler()
	rec := doJSON(t, h, http.MethodGet, "/v1/projects/p1/estimate?durationSeconds=45&resolution=720p", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("estimate status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		EstimateSatang int64 `json:"estimateSatang"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.EstimateSatang != 31500 {
		t.Fatalf("estimate = %d want 31500", response.EstimateSatang)
	}
}

func TestConfirmAndGenerateFlow(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// Fund wallet.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}

	// Create plan.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	// ADR-04: a draft plan is approved only after the confirm succeeds. A
	// quota violation (422) must leave the draft editable.
	confirmBody := map[string]any{
		"planRevision":   1,
		"idempotencyKey": "confirm-1",
		"aspectRatio":    "9:16",
		"resolution":     "720p",
		"references":     []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", confirmBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("draft auto-approve status = %d body=%s", rec.Code, rec.Body.String())
	}
	var run struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Actual int64  `json:"actual"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &run)
	if run.Status != "succeeded" || run.Actual != 3500 {
		t.Fatalf("run = %+v", run)
	}
	// The plan is now approved.
	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/prompts/latest", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get latest plan status = %d", rec.Code)
	}
	var plan struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &plan)
	if plan.Status != "approved" {
		t.Fatalf("plan status = %q, want approved", plan.Status)
	}
	// Already-approved plans proceed unchanged (idempotent repeat).
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", confirmBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("already-approved confirm status = %d body=%s", rec.Code, rec.Body.String())
	}
	var again struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	if again.ID != run.ID {
		t.Fatalf("idempotent run id = %s, want %s", again.ID, run.ID)
	}
	// Wallet captured 3500 of 50000.
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/wallet", "u1", nil)
	var w struct {
		Available int64 `json:"available"`
		Reserved  int64 `json:"reserved"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &w)
	if w.Available != 46500 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
	// Get run.
	rec = doJSONWithUser(t, h, http.MethodGet, "/v1/generation-runs/"+run.ID, "u1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get run status = %d", rec.Code)
	}
}

func TestRunOwnershipGuards(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	confirmBody := map[string]any{
		"planRevision":   1,
		"idempotencyKey": "confirm-own",
		"aspectRatio":    "9:16",
		"resolution":     "720p",
		"references":     []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", confirmBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm status = %d body=%s", rec.Code, rec.Body.String())
	}
	var run struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &run)

	// Missing X-User-ID -> 401 on all run endpoints.
	if rec := doJSON(t, h, http.MethodGet, "/v1/generation-runs/"+run.ID, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("get run no user status = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/v1/generation-runs/"+run.ID+"/sync", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("poll no user status = %d", rec.Code)
	}
	if rec := doJSON(t, h, http.MethodPost, "/v1/generation-runs/"+run.ID+"/scenes/scene-01/retry", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("retry no user status = %d", rec.Code)
	}
	// Upload endpoint requires X-User-ID too.
	if rec := doJSON(t, h, http.MethodPost, "/v1/uploads/image", map[string]any{"contentType": "image/jpeg"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload no user status = %d", rec.Code)
	}

	// Cross-owner access -> 403 forbidden.
	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/generation-runs/"+run.ID, "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("get run cross-owner status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/generation-runs/"+run.ID+"/sync", "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("poll cross-owner status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/generation-runs/"+run.ID+"/scenes/scene-01/retry", "u2", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("retry cross-owner status = %d", rec.Code)
	}

	// Owner access still works.
	if rec := doJSONWithUser(t, h, http.MethodGet, "/v1/generation-runs/"+run.ID, "u1", nil); rec.Code != http.StatusOK {
		t.Fatalf("get run owner status = %d", rec.Code)
	}
}

func TestConfirmAndGenerateQuotaViolation(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}

	refs := make([]map[string]string, 0, 50)
	for i := 0; i < 50; i++ {
		refs = append(refs, map[string]string{"type": "product_image", "url": "https://img.example.com/p.jpg"})
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "quota-50", "aspectRatio": "9:16",
		"resolution": "720p", "references": refs,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("50 product images status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "quota-zero", "aspectRatio": "9:16",
		"resolution": "720p", "references": []map[string]string{},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("zero product images status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "quota-6char", "aspectRatio": "9:16",
		"resolution": "720p",
		"references": []map[string]string{
			{"type": "product_image", "url": "https://img.example.com/p.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c1.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c2.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c3.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c4.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c5.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c6.jpg"},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("six character images status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "quota-8voice", "aspectRatio": "9:16",
		"resolution": "720p",
		"references": []map[string]string{
			{"type": "product_image", "url": "https://img.example.com/p.jpg"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v1.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v2.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v3.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v4.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v5.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v6.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v7.wav"},
			{"type": "voice_audio", "url": "https://cdn.example.com/v8.wav"},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("eight voice audios status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestFailedConfirmKeepsDraftEditable(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	// No wallet top-up: confirm must fail with 402 and leave the draft
	// editable (approve happens only after a successful confirm).
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "fail-402", "aspectRatio": "9:16",
		"resolution": "720p",
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	})
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("insufficient funds status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h, http.MethodGet, "/v1/projects/p1/prompts/latest", nil)
	var plan struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &plan)
	if plan.Status != "draft" {
		t.Fatalf("plan status after 402 = %q, want draft", plan.Status)
	}
	// The draft can still be edited.
	if rec := doJSON(t, h, http.MethodPatch, "/v1/projects/p1/prompt/components/concept", map[string]any{
		"content": "still editable", "expectedVersion": 1,
	}); rec.Code != http.StatusOK {
		t.Fatalf("edit after failed confirm status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Quota violation (422) must also leave the draft editable.
	s2 := newCreativeServer()
	h2 := s2.Handler()
	if rec := doJSONWithUser(t, h2, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h2, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	rec = doJSONWithUser(t, h2, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "fail-422", "aspectRatio": "9:16",
		"resolution": "720p", "references": []map[string]string{},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("quota violation status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h2, http.MethodGet, "/v1/projects/p1/prompts/latest", nil)
	var plan2 struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &plan2)
	if plan2.Status != "draft" {
		t.Fatalf("plan status after 422 = %q, want draft", plan2.Status)
	}

	// A stale planRevision must be rejected with 409 instead of approving
	// the wrong revision.
	s3 := newCreativeServer()
	h3 := s3.Handler()
	if rec := doJSONWithUser(t, h3, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{"amountSatang": 50000, "idempotencyKey": "k1"}); rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d", rec.Code)
	}
	if rec := doJSONWithUser(t, h3, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	if _, _, err := s3.prompts.EditComponent("p1", "concept", "rev2", 1); err != nil {
		t.Fatal(err)
	}
	rec = doJSONWithUser(t, h3, http.MethodPost, "/v1/projects/p1/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "stale-rev", "aspectRatio": "9:16",
		"resolution": "720p",
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale revision status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, h3, http.MethodGet, "/v1/projects/p1/prompts/latest", nil)
	var plan3 struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &plan3)
	if plan3.Status != "draft" {
		t.Fatalf("plan status after stale revision = %q, want draft", plan3.Status)
	}
}

func TestCreateImageUploadURLStubReturns503(t *testing.T) {
	s := newCreativeServer()
	h := s.Handler()

	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/uploads/image", "demo-user", map[string]any{
		"contentType": "image/png",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body=%s", rec.Code, rec.Body.String())
	}
	var errBody struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatal(err)
	}
	if errBody.Error.Code != "provider_not_configured" {
		t.Fatalf("error.code = %q, want provider_not_configured", errBody.Error.Code)
	}
}

type twoStageFakeLLM struct{ raw string }

func (f twoStageFakeLLM) Name() string { return "two-stage-fake" }
func (f twoStageFakeLLM) GenerateVideoPromptPlan(_ context.Context, _ llm.PromptRequest) (string, error) {
	return f.raw, nil
}

type twoStageFakeCompiler struct {
	raw   string
	err   error
	calls int
}

func (f *twoStageFakeCompiler) CompileHappyWanPrompt(_ context.Context, _ llm.CompileRequest) (string, error) {
	f.calls++
	return f.raw, f.err
}

func TestCreateGenerationRunAutoCompilesBeforeReservingFunds(t *testing.T) {
	thaiStoryboardJSON := `{
		"schemaVersion": "2.0",
		"overview": "รีวิวเซรั่มเช้า",
		"visualDirection": "แสงเช้าอุ่น",
		"character": "หญิงไทย",
		"shots": [{
			"index": 1, "startSec": 0, "endSec": 5, "tag": "HOOK",
			"action": "หยิบขวดเซรั่ม", "camera": "โคลสอัพ",
			"dialogue": "เช้านี้ผิวใสมาก!", "audio": "เพลงเบา ๆ"
		}]
	}`
	englishCompiledJSON := `{
		"schemaVersion": "2.0",
		"overview": "Warm morning serum reel.",
		"visualDirection": "Golden daylight",
		"character": "Young Thai woman",
		"shots": [{
			"index": 1, "startSec": 0, "endSec": 5, "tag": "HOOK",
			"action": "Lifts glass serum bottle in sunlight", "camera": "Macro close-up",
			"dialogue": "ignored", "audio": "Soft acoustic"
		}]
	}`

	t.Run("compiler failure leaves wallet untouched", func(t *testing.T) {
		compiler := &twoStageFakeCompiler{err: llm.ErrInvalidOutput}
		ps := prompt.NewService(twoStageFakeLLM{raw: thaiStoryboardJSON})
		ps.SetCompilerLLM(compiler)
		ledger := wallet.NewLedger()
		_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
		srv := NewWithServices(ps, ledger, video.StubGenerator{}, pricing.Config{Version: "test", THBPerSecond: 400})

		plan, err := ps.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum", DurationSeconds: 5})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/projects/p1/generation-runs", strings.NewReader(`{
			"planRevision": 1, "idempotencyKey": "gen-fail", "resolution": "720p", "durationSeconds": 5,
			"references": [{"type":"product_image","url":"https://img.example.com/1.jpg"}]
		}`))
		req.Header.Set("X-User-ID", "u1")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502 on compiler error, got %d: %s", rec.Code, rec.Body.String())
		}
		if plan.Stage != domain.PromptStageStoryboard {
			t.Fatalf("expected storyboard stage before compile, got %q", plan.Stage)
		}
		bal, _ := ledger.Wallet(context.Background(), "u1")
		if bal.Reserved != 0 || bal.Available != 50000 {
			t.Fatalf("wallet should remain untouched on compile failure, got %+v", bal)
		}
	})

	t.Run("compiles storyboard then reserves funds and generates", func(t *testing.T) {
		compiler := &twoStageFakeCompiler{raw: englishCompiledJSON}
		ps := prompt.NewService(twoStageFakeLLM{raw: thaiStoryboardJSON})
		ps.SetCompilerLLM(compiler)
		ledger := wallet.NewLedger()
		_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
		srv := NewWithServices(ps, ledger, video.StubGenerator{}, pricing.Config{Version: "test", THBPerSecond: 400})

		if _, err := ps.Generate(context.Background(), "p1", llm.PromptRequest{ProductTitle: "Serum", DurationSeconds: 5}); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/projects/p1/generation-runs", strings.NewReader(`{
			"planRevision": 1, "idempotencyKey": "gen-ok", "resolution": "720p", "durationSeconds": 5,
			"references": [{"type":"product_image","url":"https://img.example.com/1.jpg"}]
		}`))
		req.Header.Set("X-User-ID", "u1")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
		if compiler.calls != 1 {
			t.Fatalf("compiler calls = %d, want 1", compiler.calls)
		}
		updated, _ := ps.Plan("p1", 1)
		if updated.Stage != domain.PromptStageCompiled {
			t.Fatalf("stage = %q, want compiled", updated.Stage)
		}
		if !strings.Contains(updated.VideoPrompt, "glass serum bottle") || !strings.Contains(updated.VideoPrompt, "เช้านี้ผิวใสมาก!") {
			t.Fatalf("unexpected compiled prompt:\n%s", updated.VideoPrompt)
		}
	})
}

func TestGenerationRunMetaAndNoteEndpoint(t *testing.T) {
	ps := prompt.NewService(twoStageFakeLLM{raw: `{
		"schemaVersion": "2.0",
		"overview": "o", "visualDirection": "v", "character": "c",
		"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
	}`})
	ledger := wallet.NewLedger()
	_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
	srv := NewWithServices(ps, ledger, video.StubGenerator{}, pricing.Config{Version: "test", THBPerSecond: 400})
	h := srv.Handler()

	if _, err := ps.Generate(context.Background(), "p-meta", llm.PromptRequest{ProductTitle: "Bag", DurationSeconds: 10}); err != nil {
		t.Fatal(err)
	}
	createRec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-meta/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "meta-1", "resolution": "480p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{
			{"type": "product_image", "url": "https://img.example.com/p1.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c1.jpg"},
		},
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)

	patchRec := doJSONWithUser(t, h, http.MethodPatch, "/v1/generation-runs/"+created.ID, "u1", map[string]any{
		"userNote": "เสียงพูดช้าไปนิด",
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch = %d: %s", patchRec.Code, patchRec.Body.String())
	}
	var patched struct {
		Meta struct {
			Resolution      string `json:"resolution"`
			AspectRatio     string `json:"aspectRatio"`
			DurationSeconds int    `json:"durationSeconds"`
			UserNote        string `json:"userNote"`
			References      []struct {
				Type string `json:"type"`
				URL  string `json:"url"`
			} `json:"references"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(patchRec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Meta.Resolution != "480p" || patched.Meta.AspectRatio != "9:16" || patched.Meta.DurationSeconds != 10 {
		t.Fatalf("unexpected meta: %+v", patched.Meta)
	}
	if len(patched.Meta.References) != 2 || patched.Meta.UserNote != "เสียงพูดช้าไปนิด" {
		t.Fatalf("unexpected refs/note: %+v", patched.Meta)
	}

	denyRec := doJSONWithUser(t, h, http.MethodPatch, "/v1/generation-runs/"+created.ID, "u2", map[string]any{
		"userNote": "nope",
	})
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong owner, got %d", denyRec.Code)
	}
}

func TestListVideosEndpoint(t *testing.T) {
	ps := prompt.NewService(twoStageFakeLLM{raw: `{
		"schemaVersion": "2.0",
		"overview": "o", "visualDirection": "v", "character": "c",
		"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
	}`})
	ledger := wallet.NewLedger()
	_ = ledger.Topup(context.Background(), "u1", 100000, "t1", "k1")
	srv := NewWithServices(ps, ledger, video.StubGenerator{}, pricing.Config{Version: "test", THBPerSecond: 400})
	h := srv.Handler()

	// Create 1 project with a run and 1 draft project without runs.
	p1Rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{
		"productUrl":      "https://shopee.co.th/product/1/1",
		"productTitle":    "กระเป๋าเดินทาง",
		"thumbnailUrl":    "https://img.example.com/bag.jpg",
		"referenceImages": []string{"https://img.example.com/bag.jpg"},
		"format":          "9:16",
	})
	if p1Rec.Code != http.StatusCreated {
		t.Fatalf("create p1 = %d: %s", p1Rec.Code, p1Rec.Body.String())
	}
	var p1 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(p1Rec.Body.Bytes(), &p1)

	draftRec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects", "u1", map[string]any{
		"productUrl":      "https://shopee.co.th/product/2/2",
		"productTitle":    "เสื้อเชิ้ต",
		"referenceImages": []string{"https://img.example.com/shirt.jpg"},
		"format":          "9:16",
	})
	if draftRec.Code != http.StatusCreated {
		t.Fatalf("create draft = %d: %s", draftRec.Code, draftRec.Body.String())
	}

	if _, err := ps.Generate(context.Background(), p1.ID, llm.PromptRequest{ProductTitle: "กระเป๋าเดินทาง", DurationSeconds: 10}); err != nil {
		t.Fatal(err)
	}
	runRec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/"+p1.ID+"/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "vid-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/bag.jpg"}},
	})
	if runRec.Code != http.StatusCreated {
		t.Fatalf("create run = %d: %s", runRec.Code, runRec.Body.String())
	}
	// Replace with a second run after the first completes: 1 project = 1 video.
	runRec2 := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/"+p1.ID+"/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "vid-2", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/bag.jpg"}},
	})
	if runRec2.Code != http.StatusCreated {
		t.Fatalf("create run 2 = %d: %s", runRec2.Code, runRec2.Body.String())
	}
	var run2 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(runRec2.Body.Bytes(), &run2)

	listRec := doJSONWithUser(t, h, http.MethodGet, "/v1/videos", "u1", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list videos = %d: %s", listRec.Code, listRec.Body.String())
	}
	if strings.Contains(listRec.Body.String(), `"takeNumber"`) {
		t.Fatalf("list videos must not emit takeNumber: %s", listRec.Body.String())
	}
	var resp struct {
		Videos []struct {
			ID              string `json:"id"`
			ProjectID       string `json:"projectId"`
			DurationSeconds int    `json:"durationSeconds"`
			ExpiresAt       string `json:"expiresAt"`
			Expired         bool   `json:"expired"`
		} `json:"videos"`
		Drafts []struct {
			ProductTitle string `json:"productTitle"`
		} `json:"drafts"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Videos) != 1 || resp.Videos[0].ProjectID != p1.ID || resp.Videos[0].ID != run2.ID {
		t.Fatalf("expected exactly 1 latest video for p1 (%s), got: %+v", run2.ID, resp.Videos)
	}
	if resp.Videos[0].ExpiresAt == "" || resp.Videos[0].Expired || resp.Videos[0].DurationSeconds != 10 {
		t.Fatalf("unexpected expiry/duration: %+v", resp.Videos[0])
	}
	if len(resp.Drafts) != 1 || resp.Drafts[0].ProductTitle != "เสื้อเชิ้ต" {
		t.Fatalf("unexpected drafts: %+v", resp.Drafts)
	}

	runsRec := doJSONWithUser(t, h, http.MethodGet, "/v1/projects/"+p1.ID+"/generation-runs", "u1", nil)
	if runsRec.Code != http.StatusOK {
		t.Fatalf("list project runs = %d: %s", runsRec.Code, runsRec.Body.String())
	}
	var runsResp struct {
		Runs []struct {
			Run struct {
				ID string `json:"id"`
			} `json:"run"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(runsRec.Body.Bytes(), &runsResp); err != nil {
		t.Fatal(err)
	}
	if len(runsResp.Runs) != 1 || runsResp.Runs[0].Run.ID != run2.ID {
		t.Fatalf("expected single latest run (%s), got %+v", run2.ID, runsResp.Runs)
	}
}

type processingStubGenerator struct{}

func (processingStubGenerator) Name() string { return "processing-stub" }
func (processingStubGenerator) Submit(_ context.Context, _ video.SceneRequest) (*video.Job, error) {
	return &video.Job{ProviderJobID: "job-active-1", Status: "processing"}, nil
}
func (processingStubGenerator) Poll(_ context.Context, providerJobID string) (*video.Job, error) {
	return &video.Job{ProviderJobID: providerJobID, Status: "processing"}, nil
}

func TestCreateGenerationRunBlocksConcurrentActiveRun(t *testing.T) {
	ps := prompt.NewService(twoStageFakeLLM{raw: `{
		"schemaVersion": "2.0",
		"overview": "o", "visualDirection": "v", "character": "c",
		"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
	}`})
	ledger := wallet.NewLedger()
	_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
	srv := NewWithServices(ps, ledger, processingStubGenerator{}, pricing.Config{Version: "test", THBPerSecond: 400})
	h := srv.Handler()

	if _, err := ps.Generate(context.Background(), "p-active", llm.PromptRequest{ProductTitle: "Bag", DurationSeconds: 10}); err != nil {
		t.Fatal(err)
	}
	rec1 := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-active/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "k-active-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/bag.jpg"}},
	})
	if rec1.Code != http.StatusCreated {
		t.Fatalf("first run = %d: %s", rec1.Code, rec1.Body.String())
	}
	var run1 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &run1)

	// Same idempotency key replays the active run.
	recReplay := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-active/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "k-active-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/bag.jpg"}},
	})
	if recReplay.Code != http.StatusCreated {
		t.Fatalf("idempotent replay = %d: %s", recReplay.Code, recReplay.Body.String())
	}
	var replay struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(recReplay.Body.Bytes(), &replay)
	if replay.ID != run1.ID {
		t.Fatalf("replay ID = %q, want %q", replay.ID, run1.ID)
	}

	// Different idempotency key while active must be rejected with 409 already_generating.
	recConflict := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-active/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "k-active-2", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{{"type": "product_image", "url": "https://img.example.com/bag.jpg"}},
	})
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("concurrent run = %d, want 409: %s", recConflict.Code, recConflict.Body.String())
	}
	if !strings.Contains(recConflict.Body.String(), `"already_generating"`) {
		t.Fatalf("expected already_generating code, got: %s", recConflict.Body.String())
	}
}

type capturingStubGenerator struct {
	lastReq video.SceneRequest
}

func (c *capturingStubGenerator) Name() string { return "capturing-stub" }
func (c *capturingStubGenerator) Submit(_ context.Context, req video.SceneRequest) (*video.Job, error) {
	c.lastReq = req
	return &video.Job{ProviderJobID: "job-cap-1", Status: "processing"}, nil
}
func (c *capturingStubGenerator) Poll(_ context.Context, providerJobID string) (*video.Job, error) {
	return &video.Job{ProviderJobID: providerJobID, Status: "processing"}, nil
}

func TestCreateGenerationRunUsesStoryboardGridAsSoleImage1(t *testing.T) {
	store := prompt.NewMemoryStore()
	ps := prompt.NewServiceWithStore(twoStageFakeLLM{raw: `{
		"schemaVersion": "2.0",
		"overview": "o", "visualDirection": "v", "character": "c",
		"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
	}`}, store)
	ledger := wallet.NewLedger()
	_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
	capGen := &capturingStubGenerator{}
	srv := NewWithServices(ps, ledger, capGen, pricing.Config{Version: "test", THBPerSecond: 400})
	h := srv.Handler()

	plan, err := ps.Generate(context.Background(), "p-grid-run", llm.PromptRequest{ProductTitle: "Dress", DurationSeconds: 10})
	if err != nil {
		t.Fatal(err)
	}
	plan.StoryboardGridURL = "https://cdn.example.com/storyboard-grid.png"
	plan.StoryboardGridStatus = domain.StoryboardGridReady
	if err := store.SavePlan(plan, nil); err != nil {
		t.Fatal(err)
	}

	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-grid-run/generation-runs", "u1", map[string]any{
		"planRevision": 1, "idempotencyKey": "k-grid-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
		"references": []map[string]string{
			{"type": "product_image", "url": "https://img.example.com/store-model-1.jpg"},
			{"type": "product_image", "url": "https://img.example.com/store-model-2.jpg"},
			{"type": "character_image", "url": "https://img.example.com/char.jpg"},
			{"type": "reference_video", "url": "https://vid.example.com/ref.mp4"},
			{"type": "voice_audio", "url": "https://aud.example.com/voice.wav"},
		},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create run = %d: %s", rec.Code, rec.Body.String())
	}
	if len(capGen.lastReq.References) != 3 {
		t.Fatalf("expected 3 refs (grid + video + audio), got %#v", capGen.lastReq.References)
	}
	if capGen.lastReq.References[0].Type != "product_image" || capGen.lastReq.References[0].URL != "https://cdn.example.com/storyboard-grid.png" {
		t.Fatalf("expected @Image1 to be storyboard grid, got %#v", capGen.lastReq.References[0])
	}
	if capGen.lastReq.References[1].Type != "reference_video" || capGen.lastReq.References[2].Type != "voice_audio" {
		t.Fatalf("expected video & audio refs preserved, got %#v", capGen.lastReq.References)
	}
}

func TestCreateGenerationRunSceneImageWithGridAndFallback(t *testing.T) {
	t.Run("strips scene_image when storyboard grid is active", func(t *testing.T) {
		store := prompt.NewMemoryStore()
		ps := prompt.NewServiceWithStore(twoStageFakeLLM{raw: `{
			"schemaVersion": "2.0",
			"overview": "o", "visualDirection": "v", "character": "c",
			"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
		}`}, store)
		ledger := wallet.NewLedger()
		_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
		capGen := &capturingStubGenerator{}
		srv := NewWithServices(ps, ledger, capGen, pricing.Config{Version: "test", THBPerSecond: 400})
		h := srv.Handler()

		plan, err := ps.Generate(context.Background(), "p-scene-grid", llm.PromptRequest{
			ProductTitle:  "Dress",
			SceneImageURL: "https://cdn.example.com/cafe.jpg",
		})
		if err != nil {
			t.Fatal(err)
		}
		plan.StoryboardGridURL = "https://cdn.example.com/grid.png"
		plan.StoryboardGridStatus = domain.StoryboardGridReady
		if err := store.SavePlan(plan, nil); err != nil {
			t.Fatal(err)
		}

		rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-scene-grid/generation-runs", "u1", map[string]any{
			"planRevision": 1, "idempotencyKey": "k-sg-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
			"references": []map[string]string{
				{"type": "product_image", "url": "https://img.example.com/p.jpg"},
				{"type": "scene_image", "url": "https://cdn.example.com/cafe.jpg"},
				{"type": "voice_audio", "url": "https://aud.example.com/v.wav"},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create run = %d: %s", rec.Code, rec.Body.String())
		}
		if len(capGen.lastReq.References) != 2 || capGen.lastReq.References[0].URL != "https://cdn.example.com/grid.png" || capGen.lastReq.References[1].Type != "voice_audio" {
			t.Fatalf("expected only grid + voice_audio, got %#v", capGen.lastReq.References)
		}
	})

	t.Run("inserts scene_image from plan in fallback mode without grid", func(t *testing.T) {
		store := prompt.NewMemoryStore()
		ps := prompt.NewServiceWithStore(twoStageFakeLLM{raw: `{
			"schemaVersion": "2.0",
			"overview": "o", "visualDirection": "v", "character": "c",
			"shots": [{"index":1,"startSec":0,"endSec":10,"tag":"HOOK","action":"a","camera":"cam","dialogue":"hi","audio":"au"}]
		}`}, store)
		ledger := wallet.NewLedger()
		_ = ledger.Topup(context.Background(), "u1", 50000, "t1", "k1")
		capGen := &capturingStubGenerator{}
		srv := NewWithServices(ps, ledger, capGen, pricing.Config{Version: "test", THBPerSecond: 400})
		h := srv.Handler()

		if _, err := ps.Generate(context.Background(), "p-scene-fb", llm.PromptRequest{
			ProductTitle:  "Dress",
			SceneImageURL: "https://cdn.example.com/cafe.jpg",
		}); err != nil {
			t.Fatal(err)
		}

		rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p-scene-fb/generation-runs", "u1", map[string]any{
			"planRevision": 1, "idempotencyKey": "k-sf-1", "resolution": "720p", "aspectRatio": "9:16", "durationSeconds": 10,
			"references": []map[string]string{
				{"type": "product_image", "url": "https://img.example.com/p.jpg"},
				{"type": "character_image", "url": "https://img.example.com/c.jpg"},
				{"type": "voice_audio", "url": "https://aud.example.com/v.wav"},
			},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create run = %d: %s", rec.Code, rec.Body.String())
		}
		if len(capGen.lastReq.References) != 4 || capGen.lastReq.References[2].Type != "scene_image" || capGen.lastReq.References[2].URL != "https://cdn.example.com/cafe.jpg" {
			t.Fatalf("expected scene_image inserted after character_image, got %#v", capGen.lastReq.References)
		}
	})
}
