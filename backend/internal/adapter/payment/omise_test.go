package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestOmiseCreatePromptPayAndGetCharge(t *testing.T) {
	var sawSource, sawCharge, sawGet bool
	var gotIdem string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "skey_test_abc" || pass != "" {
			t.Errorf("unexpected basic auth: ok=%v user=%q pass=%q", ok, user, pass)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/sources":
			sawSource = true
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode source body: %v", err)
			}
			if body["type"] != "promptpay" || body["currency"] != "THB" || body["amount"] != float64(15000) {
				t.Errorf("unexpected source payload: %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "src_test_1"})
		case r.Method == http.MethodPost && r.URL.Path == "/charges":
			sawCharge = true
			gotIdem = r.Header.Get("Idempotency-Key")
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode charge body: %v", err)
			}
			if body["source"] != "src_test_1" || body["amount"] != float64(15000) {
				t.Errorf("unexpected charge payload: %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         "chrg_test_1",
				"amount":     15000,
				"currency":   "THB",
				"status":     "pending",
				"paid":       false,
				"expires_at": "2026-12-27T12:30:00Z",
				"source": map[string]any{
					"id": "src_test_1",
					"scannable_code": map[string]any{
						"image": map[string]any{
							"download_uri": "https://api.omise.co/charges/chrg_test_1/documents/qr",
						},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/charges/chrg_test_1":
			sawGet = true
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":       "chrg_test_1",
				"amount":   15000,
				"currency": "THB",
				"status":   "successful",
				"paid":     true,
				"source":   map[string]any{"id": "src_test_1"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewOmiseClient("skey_test_abc", "whsec_test_xyz")
	client.SetBaseURL(srv.URL)

	charge, err := client.CreatePromptPayCharge(
		context.Background(),
		domain.Satang(15000),
		map[string]string{"payment_intent_id": "pay-1"},
		"idem-key-1",
	)
	if err != nil {
		t.Fatalf("CreatePromptPayCharge failed: %v", err)
	}
	if !sawSource || !sawCharge {
		t.Fatalf("expected both /sources and /charges calls")
	}
	if gotIdem != "idem-key-1" {
		t.Fatalf("expected Idempotency-Key header, got %q", gotIdem)
	}
	if charge.ChargeID != "chrg_test_1" || charge.SourceID != "src_test_1" {
		t.Fatalf("unexpected charge ids: %+v", charge)
	}
	if !strings.Contains(charge.QRImageURL, "documents/qr") || charge.ExpiresAt == nil {
		t.Fatalf("expected qr url and expiresAt, got %+v", charge)
	}

	got, err := client.GetCharge(context.Background(), "chrg_test_1")
	if err != nil {
		t.Fatalf("GetCharge failed: %v", err)
	}
	if !sawGet || got.Status != "successful" || !got.Paid {
		t.Fatalf("unexpected GetCharge result: %+v", got)
	}
}

func TestOmiseVerifyWebhookSignature(t *testing.T) {
	secret := "whsec_test_secret"
	client := NewOmiseClient("skey_test", secret)
	payload := []byte(`{"key":"charge.complete","data":{"id":"chrg_test_1"}}`)

	sign := func(msg []byte) string {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(msg)
		return hex.EncodeToString(mac.Sum(nil))
	}

	ts := "1735300000"
	sigWithTS := sign([]byte(ts + "." + string(payload)))
	if !client.VerifyWebhookSignature(sigWithTS, ts, payload) {
		t.Fatalf("expected valid signature with timestamp")
	}
	if !client.VerifyWebhookSignature("deadbeef,v1="+sigWithTS, ts, payload) {
		t.Fatalf("expected valid rotated signature with v1= prefix")
	}

	sigRaw := sign(payload)
	if !client.VerifyWebhookSignature(sigRaw, "", payload) {
		t.Fatalf("expected valid signature without timestamp")
	}

	if client.VerifyWebhookSignature(sigWithTS, ts, []byte(`{"tampered":true}`)) {
		t.Fatalf("expected tampered payload to fail verification")
	}
	if client.VerifyWebhookSignature("bad", ts, payload) {
		t.Fatalf("expected invalid signature to fail verification")
	}
}
