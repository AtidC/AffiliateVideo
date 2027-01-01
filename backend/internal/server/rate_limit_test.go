package server

import (
	"net/http"
	"testing"
	"time"
)

func TestDailyRateLimiterFreePaidAndRollover(t *testing.T) {
	now := time.Date(2026, 12, 27, 23, 50, 0, 0, time.UTC)
	l := NewDailyRateLimiter(2, 5)
	l.now = func() time.Time { return now }

	if ok, rem, lim := l.Allow("u-free", false); !ok || rem != 1 || lim != 2 {
		t.Fatalf("call 1 = (%v, %d, %d)", ok, rem, lim)
	}
	if ok, rem, lim := l.Allow("u-free", false); !ok || rem != 0 || lim != 2 {
		t.Fatalf("call 2 = (%v, %d, %d)", ok, rem, lim)
	}
	if ok, rem, lim := l.Allow("u-free", false); ok || rem != 0 || lim != 2 {
		t.Fatalf("call 3 should be blocked = (%v, %d, %d)", ok, rem, lim)
	}
	// Paid user gets higher limit immediately.
	if ok, rem, lim := l.Allow("u-free", true); !ok || rem != 2 || lim != 5 {
		t.Fatalf("paid upgrade call = (%v, %d, %d)", ok, rem, lim)
	}
	// Next UTC day resets counters.
	now = now.Add(20 * time.Minute)
	if ok, rem, lim := l.Allow("u-free", false); !ok || rem != 1 || lim != 2 {
		t.Fatalf("next day call = (%v, %d, %d)", ok, rem, lim)
	}
}

func TestLLMRateLimitMiddlewareOnPromptEndpoints(t *testing.T) {
	s := newCreativeServer()
	s.SetLLMRateLimiter(2, 5)
	h := s.Handler()

	// Invalid request (missing productTitle) returns 400 and must NOT consume quota.
	if rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad request status = %d", rec.Code)
	}

	// First call: generate prompt (1/2).
	rec := doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt", "u1", map[string]any{"productTitle": "Serum"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-RateLimit-Remaining") != "1" {
		t.Fatalf("remaining = %q, want 1", rec.Header().Get("X-RateLimit-Remaining"))
	}

	// Second call: refine prompt (2/2).
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt/refine", "u1", map[string]any{"feedback": "shorter hook"})
	if rec.Code != http.StatusOK {
		t.Fatalf("refine status = %d body=%s", rec.Code, rec.Body.String())
	}

	// Third call: QA check exceeds free limit (429).
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt/qa-check", "u1", map[string]any{})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("qa-check over limit status = %d body=%s", rec.Code, rec.Body.String())
	}

	// After top-up, user becomes paid and can make calls up to paid limit (5).
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/wallet/topups", "u1", map[string]any{
		"amountSatang": 10000, "idempotencyKey": "rl-topup",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("topup status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doJSONWithUser(t, h, http.MethodPost, "/v1/projects/p1/prompt/qa-check", "u1", map[string]any{})
	if rec.Code == http.StatusTooManyRequests {
		t.Fatalf("paid user should not be rate-limited: body=%s", rec.Body.String())
	}
}
