package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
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
		"planRevision": 1, "idempotencyKey": "quota-2char", "aspectRatio": "9:16",
		"resolution": "720p",
		"references": []map[string]string{
			{"type": "product_image", "url": "https://img.example.com/p.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c1.jpg"},
			{"type": "character_image", "url": "https://img.example.com/c2.jpg"},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("two character images status = %d body=%s", rec.Code, rec.Body.String())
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
