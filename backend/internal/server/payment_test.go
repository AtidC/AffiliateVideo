package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	paymentadapter "github.com/AtidC/AffiliateVideo/backend/internal/adapter/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type stubPaymentGateway struct {
	mu            sync.Mutex
	webhookSecret string
	charge        paymentadapter.PromptPayCharge
}

func (g *stubPaymentGateway) CreatePromptPayCharge(_ context.Context, amount domain.Satang, _ map[string]string, _ string) (paymentadapter.PromptPayCharge, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	exp := time.Now().UTC().Add(15 * time.Minute)
	g.charge = paymentadapter.PromptPayCharge{
		ChargeID:   "chrg_srv_1",
		SourceID:   "src_srv_1",
		Amount:     amount,
		Currency:   "THB",
		Status:     "pending",
		Paid:       false,
		QRImageURL: "https://api.omise.co/charges/chrg_srv_1/documents/qr",
		ExpiresAt:  &exp,
	}
	return g.charge, nil
}

func (g *stubPaymentGateway) GetCharge(_ context.Context, _ string) (paymentadapter.PromptPayCharge, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.charge, nil
}

func (g *stubPaymentGateway) HasWebhookSecret() bool { return g.webhookSecret != "" }

func (g *stubPaymentGateway) VerifyWebhookSignature(sigHeader, tsHeader string, payload []byte) bool {
	if g.webhookSecret == "" {
		return false
	}
	msg := string(payload)
	if tsHeader != "" {
		msg = tsHeader + "." + msg
	}
	mac := hmac.New(sha256.New, []byte(g.webhookSecret))
	mac.Write([]byte(msg))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(sigHeader)), []byte(expected))
}

func TestPaymentHandlersOmiseFlow(t *testing.T) {
	ledger := wallet.NewLedger()
	gw := &stubPaymentGateway{webhookSecret: "whsec_srv_test"}
	paySvc := payment.NewService(gw, payment.NewMemoryStore(), ledger)

	srv := New()
	srv.ledger = ledger
	srv.SetPaymentService(paySvc)
	handler := srv.Handler()

	// Direct mock top-up must be disabled when Omise is configured.
	topupReq := httptest.NewRequest(http.MethodPost, "/v1/wallet/topups", strings.NewReader(`{"amountSatang":10000,"idempotencyKey":"k1"}`))
	topupReq.Header.Set("X-User-ID", "u1")
	topupRec := httptest.NewRecorder()
	handler.ServeHTTP(topupRec, topupReq)
	if topupRec.Code != http.StatusForbidden {
		t.Fatalf("expected direct topup 403 when Omise enabled, got %d: %s", topupRec.Code, topupRec.Body.String())
	}

	// Create PromptPay intent.
	createReq := httptest.NewRequest(http.MethodPost, "/v1/payments/promptpay", strings.NewReader(`{"amountSatang":25000,"idempotencyKey":"pp-1"}`))
	createReq.Header.Set("X-User-ID", "u1")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 from promptpay create, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var intent domain.PaymentIntent
	if err := json.Unmarshal(createRec.Body.Bytes(), &intent); err != nil {
		t.Fatalf("decode intent: %v", err)
	}
	if intent.Status != "pending" || intent.GatewayRef != "chrg_srv_1" || intent.QRImageURL == "" {
		t.Fatalf("unexpected intent: %+v", intent)
	}

	// Webhook with invalid signature must be rejected.
	whPayload := []byte(`{"key":"charge.complete","data":{"object":"charge","id":"chrg_srv_1"}}`)
	badWhReq := httptest.NewRequest(http.MethodPost, "/v1/webhooks/omise", bytes.NewReader(whPayload))
	badWhReq.Header.Set("Omise-Signature", "invalid")
	badWhRec := httptest.NewRecorder()
	handler.ServeHTTP(badWhRec, badWhReq)
	if badWhRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad webhook signature, got %d", badWhRec.Code)
	}

	// Mark charge paid and send valid webhook.
	gw.mu.Lock()
	gw.charge.Status = "successful"
	gw.charge.Paid = true
	gw.mu.Unlock()

	ts := "1735300000"
	mac := hmac.New(sha256.New, []byte(gw.webhookSecret))
	mac.Write([]byte(ts + "." + string(whPayload)))
	sig := hex.EncodeToString(mac.Sum(nil))

	whReq := httptest.NewRequest(http.MethodPost, "/v1/webhooks/omise", bytes.NewReader(whPayload))
	whReq.Header.Set("Omise-Signature", sig)
	whReq.Header.Set("Omise-Signature-Timestamp", ts)
	whRec := httptest.NewRecorder()
	handler.ServeHTTP(whRec, whReq)
	if whRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid webhook, got %d: %s", whRec.Code, whRec.Body.String())
	}

	bal, _ := ledger.Wallet(context.Background(), "u1")
	if bal.Available != 25000 {
		t.Fatalf("expected wallet balance 25000, got %d", bal.Available)
	}

	// Poll status confirms succeeded.
	getReq := httptest.NewRequest(http.MethodGet, "/v1/payments/"+intent.ID, nil)
	getReq.Header.Set("X-User-ID", "u1")
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on get payment, got %d", getRec.Code)
	}
	var synced domain.PaymentIntent
	_ = json.Unmarshal(getRec.Body.Bytes(), &synced)
	if synced.Status != "succeeded" {
		t.Fatalf("expected succeeded status, got %s", synced.Status)
	}
}

func TestPaymentHandlersDevFallbackWhenUnconfigured(t *testing.T) {
	srv := New()
	handler := srv.Handler()

	ppReq := httptest.NewRequest(http.MethodPost, "/v1/payments/promptpay", strings.NewReader(`{"amountSatang":10000,"idempotencyKey":"k1"}`))
	ppReq.Header.Set("X-User-ID", "u1")
	ppRec := httptest.NewRecorder()
	handler.ServeHTTP(ppRec, ppReq)
	if ppRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when Omise unconfigured, got %d", ppRec.Code)
	}

	// Dev mock top-up continues to work when Omise is not configured.
	topupReq := httptest.NewRequest(http.MethodPost, "/v1/wallet/topups", strings.NewReader(`{"amountSatang":10000,"idempotencyKey":"k-dev-1"}`))
	topupReq.Header.Set("X-User-ID", "u1")
	topupRec := httptest.NewRecorder()
	handler.ServeHTTP(topupRec, topupReq)
	if topupRec.Code != http.StatusCreated {
		t.Fatalf("expected dev topup 201, got %d: %s", topupRec.Code, topupRec.Body.String())
	}
}

func TestPaymentHandlersMockOmiseFlow(t *testing.T) {
	ledger := wallet.NewLedger()
	paySvc := payment.NewService(paymentadapter.NewMockOmiseGateway(), payment.NewMemoryStore(), ledger)

	srv := New()
	srv.ledger = ledger
	srv.SetPaymentService(paySvc)
	handler := srv.Handler()

	createReq := httptest.NewRequest(http.MethodPost, "/v1/payments/promptpay", strings.NewReader(`{"amountSatang":15000,"idempotencyKey":"mock-1"}`))
	createReq.Header.Set("X-User-ID", "u1")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}
	var intent domain.PaymentIntent
	if err := json.Unmarshal(createRec.Body.Bytes(), &intent); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if intent.Provider != "omise_mock" || !strings.HasPrefix(intent.QRImageURL, "data:image/svg+xml;base64,") {
		t.Fatalf("expected mock provider and svg data uri qr, got %+v", intent)
	}

	simReq := httptest.NewRequest(http.MethodPost, "/v1/payments/"+intent.ID+"/simulate", strings.NewReader(`{"status":"successful"}`))
	simReq.Header.Set("X-User-ID", "u1")
	simRec := httptest.NewRecorder()
	handler.ServeHTTP(simRec, simReq)
	if simRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on simulate, got %d: %s", simRec.Code, simRec.Body.String())
	}
	var done domain.PaymentIntent
	_ = json.Unmarshal(simRec.Body.Bytes(), &done)
	if done.Status != "succeeded" {
		t.Fatalf("expected succeeded, got %s", done.Status)
	}

	// Simulate again must not double-credit.
	simReq2 := httptest.NewRequest(http.MethodPost, "/v1/payments/"+intent.ID+"/simulate", strings.NewReader(`{"status":"successful"}`))
	simReq2.Header.Set("X-User-ID", "u1")
	simRec2 := httptest.NewRecorder()
	handler.ServeHTTP(simRec2, simReq2)

	bal, _ := ledger.Wallet(context.Background(), "u1")
	if bal.Available != 15000 {
		t.Fatalf("expected wallet balance 15000, got %d", bal.Available)
	}

	// Real (non-mock) gateway rejects /simulate with 403.
	realSrv := New()
	realSrv.SetPaymentService(payment.NewService(&stubPaymentGateway{}, payment.NewMemoryStore(), wallet.NewLedger()))
	denyReq := httptest.NewRequest(http.MethodPost, "/v1/payments/"+intent.ID+"/simulate", strings.NewReader(`{"status":"successful"}`))
	denyReq.Header.Set("X-User-ID", "u1")
	denyRec := httptest.NewRecorder()
	realSrv.Handler().ServeHTTP(denyRec, denyReq)
	if denyRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when mock disabled, got %d", denyRec.Code)
	}
}
