package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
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
		creative.NewService(stubLLM{raw: planJSON}),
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
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/creative-preview", "u1", map[string]any{"productTitle": "Serum"}); rec.Code != http.StatusCreated {
		t.Fatalf("preview status = %d", rec.Code)
	}
	// Generation before approval is rejected.
	confirmBody := map[string]any{
		"planRevision":   1,
		"idempotencyKey": "confirm-1",
		"aspectRatio":    "9:16",
		"resolution":     "720p",
		"references":     []map[string]string{{"type": "product_image", "url": "https://img.example.com/p.jpg"}},
	}
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/confirm-and-generate", "u1", confirmBody); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unapproved status = %d body=%s", rec.Code, rec.Body.String())
	}
	// Approve then confirm.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/approve", "u1", nil); rec.Code != http.StatusOK {
		t.Fatalf("approve status = %d", rec.Code)
	}
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/confirm-and-generate", "u1", confirmBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm status = %d body=%s", rec.Code, rec.Body.String())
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
	// Idempotent repeat returns the same run.
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/confirm-and-generate", "u1", confirmBody)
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
