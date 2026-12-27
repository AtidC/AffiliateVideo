package statestore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// mockStateServer emulates the Worker /state endpoints closely enough for
// ledger invariant tests: idempotency keys, balance checks, atomic updates.
type mockStateServer struct {
	mu     sync.Mutex
	srv    *httptest.Server
	wallet map[string]walletDTO
	keys   map[string]bool
}

func newMockStateServer(t *testing.T) *mockStateServer {
	m := &mockStateServer{
		wallet: map[string]walletDTO{},
		keys:   map[string]bool{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /state/wallet", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-State-Token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad token"}}`))
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		wallet, ok := m.wallet[r.URL.Query().Get("userId")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"not_found","message":"wallet not found"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(wallet)
	})
	mux.HandleFunc("POST /state/wallet/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-State-Token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad token"}}`))
			return
		}
		var body struct {
			UserId      string `json:"userId"`
			Amount      int64  `json:"amount"`
			Reserved    *int64 `json:"reserved"`
			Actual      *int64 `json:"actual"`
			Ref         string `json:"ref"`
			Key         string `json:"key"`
			Description string `json:"description"`
			Wallet      struct {
				Available int64 `json:"available"`
				Reserved  int64 `json:"reserved"`
			} `json:"wallet"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/capture") {
			if body.Reserved == nil || body.Actual == nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"code":"invalid_request","message":"integer reserved and actual are required"}}`))
				return
			}
			if *body.Actual < 0 || *body.Actual > *body.Reserved {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"error":{"code":"invalid_amount","message":"actual must be within [0, reserved]"}}`))
				return
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if body.Key != "" && m.keys[body.Key] {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"duplicate_key","message":"duplicate idempotency key"}}`))
			return
		}
		if body.Wallet.Available < 0 || body.Wallet.Reserved < 0 {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":{"code":"insufficient_funds","message":"negative balance"}}`))
			return
		}
		if body.Key != "" {
			m.keys[body.Key] = true
		}
		m.wallet[body.UserId] = walletDTO{
			UserID: body.UserId, Available: body.Wallet.Available,
			Reserved: body.Wallet.Reserved, UpdatedAt: "2026-12-18T00:00:00Z",
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func newTestLedger(t *testing.T) (*D1Ledger, *mockStateServer) {
	m := newMockStateServer(t)
	l := NewD1Ledger(m.srv.URL+"/state", "tok")
	return l, m
}

func TestD1LedgerTopupAndRead(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)

	if err := l.Topup(ctx, "u1", 25000, "t1", "k1"); err != nil {
		t.Fatal(err)
	}
	w, err := l.Wallet(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if w.Available != 25000 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
}

func TestD1LedgerMissingWalletReadsZero(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)
	w, err := l.Wallet(ctx, "nobody")
	if err != nil {
		t.Fatal(err)
	}
	if w.Available != 0 || w.Reserved != 0 {
		t.Fatalf("wallet = %+v", w)
	}
}

func TestD1LedgerReserveInsufficientFunds(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)
	if err := l.Reserve(ctx, "u1", 10000, "r1", "k1"); !errors.Is(err, ErrInsufficientFunds) {
		t.Fatalf("err = %v, want ErrInsufficientFunds", err)
	}
}

func TestD1LedgerReserveCaptureRelease(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)

	if err := l.Topup(ctx, "u1", 25000, "t1", "k-topup"); err != nil {
		t.Fatal(err)
	}
	if err := l.Reserve(ctx, "u1", 11000, "r1", "k-reserve"); err != nil {
		t.Fatal(err)
	}
	w, _ := l.Wallet(ctx, "u1")
	if w.Available != 14000 || w.Reserved != 11000 {
		t.Fatalf("after reserve: %+v", w)
	}
	released, err := l.Capture(ctx, "u1", 11000, 10400, "r1", "k-capture")
	if err != nil {
		t.Fatal(err)
	}
	if released != 600 {
		t.Fatalf("released = %d", released)
	}
	w, _ = l.Wallet(ctx, "u1")
	if w.Available != 14600 || w.Reserved != 0 {
		t.Fatalf("after capture: %+v", w)
	}
}

func TestD1LedgerDuplicateKey(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)
	if err := l.Topup(ctx, "u1", 10000, "t1", "same"); err != nil {
		t.Fatal(err)
	}
	if err := l.Topup(ctx, "u1", 10000, "t2", "same"); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("err = %v, want ErrDuplicateKey", err)
	}
	w, _ := l.Wallet(ctx, "u1")
	if w.Available != 10000 {
		t.Fatalf("duplicate topup credited twice: %+v", w)
	}
}

func TestD1LedgerMinTopup(t *testing.T) {
	ctx := context.Background()
	l, _ := newTestLedger(t)
	if err := l.Topup(ctx, "u1", 9900, "t1", "k1"); !errors.Is(err, domain.ErrInvalidAmount) {
		t.Fatalf("err = %v, want ErrInvalidAmount", err)
	}
}

func TestD1LedgerUnauthorized(t *testing.T) {
	ctx := context.Background()
	m := newMockStateServer(t)
	l := NewD1Ledger(m.srv.URL+"/state", "wrong-token")
	if _, err := l.Wallet(ctx, "u1"); !errors.Is(err, ErrStateUnavailable) && err == nil {
		t.Fatalf("err = %v, want error", err)
	}
}
