package server

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func generateTestCertAndKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test-firebase"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return key, string(pemBytes)
}

func signTestJWT(t *testing.T, key *rsa.PrivateKey, kid string, payload map[string]any) string {
	t.Helper()
	hdrJSON, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	payJSON, _ := json.Marshal(payload)
	h := base64.RawURLEncoding.EncodeToString(hdrJSON)
	p := base64.RawURLEncoding.EncodeToString(payJSON)
	sum := sha256.Sum256([]byte(h + "." + p))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return h + "." + p + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestFirebaseAuthMiddleware(t *testing.T) {
	privKey, certPEM := generateTestCertAndKey(t)
	otherKey, _ := generateTestCertAndKey(t)

	certsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_ = json.NewEncoder(w).Encode(map[string]string{"kid-1": certPEM})
	}))
	defer certsSrv.Close()

	srv := New()
	srv.SetAuthVerifier(newFirebaseVerifierWithSource("aff-test-proj", certsSrv.URL, certsSrv.Client(), time.Now))
	handler := srv.Handler()

	now := time.Now().Unix()
	validToken := signTestJWT(t, privKey, "kid-1", map[string]any{
		"iss":   "https://securetoken.google.com/aff-test-proj",
		"aud":   "aff-test-proj",
		"sub":   "firebase-uid-123",
		"exp":   now + 3600,
		"iat":   now - 10,
		"email": "user@example.com",
	})

	t.Run("valid token overrides spoofed X-User-ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		req.Header.Set("X-User-ID", "spoofed-user")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body["userId"] != "firebase-uid-123" {
			t.Fatalf("expected userId firebase-uid-123, got %v", body["userId"])
		}
	})

	t.Run("missing bearer header returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("X-User-ID", "demo-user")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("expired token returns 401", func(t *testing.T) {
		tok := signTestJWT(t, privKey, "kid-1", map[string]any{
			"iss": "https://securetoken.google.com/aff-test-proj",
			"aud": "aff-test-proj",
			"sub": "u1",
			"exp": now - 120,
			"iat": now - 3600,
		})
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("wrong audience returns 401", func(t *testing.T) {
		tok := signTestJWT(t, privKey, "kid-1", map[string]any{
			"iss": "https://securetoken.google.com/aff-test-proj",
			"aud": "other-proj",
			"sub": "u1",
			"exp": now + 3600,
			"iat": now - 10,
		})
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("wrong issuer returns 401", func(t *testing.T) {
		tok := signTestJWT(t, privKey, "kid-1", map[string]any{
			"iss": "https://evil.example.com/aff-test-proj",
			"aud": "aff-test-proj",
			"sub": "u1",
			"exp": now + 3600,
			"iat": now - 10,
		})
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("invalid signature returns 401", func(t *testing.T) {
		tok := signTestJWT(t, otherKey, "kid-1", map[string]any{
			"iss": "https://securetoken.google.com/aff-test-proj",
			"aud": "aff-test-proj",
			"sub": "u1",
			"exp": now + 3600,
			"iat": now - 10,
		})
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("healthz and omise webhook bypass auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected /healthz 200, got %d", rec.Code)
		}

		whReq := httptest.NewRequest(http.MethodPost, "/v1/webhooks/omise", strings.NewReader(`{}`))
		whRec := httptest.NewRecorder()
		handler.ServeHTTP(whRec, whReq)
		// Without Omise configured, returns 503 (NOT 401 from auth middleware).
		if whRec.Code == http.StatusUnauthorized {
			t.Fatalf("expected webhook to bypass bearer auth, got 401")
		}
	})

	t.Run("CORS preflight allows Authorization header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodOptions, "/v1/wallet", nil)
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set("Access-Control-Request-Method", "GET")
		req.Header.Set("Access-Control-Request-Headers", "Authorization")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}
		allowHeaders := rec.Header().Get("Access-Control-Allow-Headers")
		if !strings.Contains(allowHeaders, "Authorization") {
			t.Fatalf("expected Authorization in Access-Control-Allow-Headers, got %q", allowHeaders)
		}
	})

	t.Run("dev mode works without verifier", func(t *testing.T) {
		devSrv := New()
		req := httptest.NewRequest(http.MethodGet, "/v1/wallet", nil)
		req.Header.Set("X-User-ID", "dev-user")
		rec := httptest.NewRecorder()
		devSrv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})
}
