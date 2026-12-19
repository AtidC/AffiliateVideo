package wallet

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

func TestReserveCaptureRelease(t *testing.T) {
	ctx := context.Background()
	l := NewLedger()
	if err := l.Topup(ctx, "u1", 25000, "t1", "k-topup"); err != nil {
		t.Fatal(err)
	}
	if err := l.Reserve(ctx, "u1", 11000, "r1", "k-reserve"); err != nil {
		t.Fatal(err)
	}
	w, err := l.Wallet(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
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
	w, err = l.Wallet(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if w.Available != 14600 || w.Reserved != 0 {
		t.Fatalf("after capture: %+v", w)
	}
}

func TestInsufficientFunds(t *testing.T) {
	ctx := context.Background()
	l := NewLedger()
	if err := l.Reserve(ctx, "u1", 100, "r1", "k1"); err != ErrInsufficientFunds {
		t.Fatalf("got %v", err)
	}
}

func TestDuplicateIdempotencyKey(t *testing.T) {
	ctx := context.Background()
	l := NewLedger()
	if err := l.Topup(ctx, "u1", 10000, "t1", "same"); err != nil {
		t.Fatal(err)
	}
	if err := l.Topup(ctx, "u1", 10000, "t2", "same"); err != ErrDuplicateKey {
		t.Fatalf("got %v", err)
	}
	if w, err := l.Wallet(ctx, "u1"); err != nil {
		t.Fatal(err)
	} else if w.Available != 10000 {
		t.Fatal("duplicate topup credited twice")
	}
}

func TestConcurrentReserveNoOverspend(t *testing.T) {
	ctx := context.Background()
	l := NewLedger()
	_ = l.Topup(ctx, "u1", 10000, "t1", "k-topup")
	var wg sync.WaitGroup
	var mu sync.Mutex
	success := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := l.Reserve(ctx, "u1", 1000, fmt.Sprintf("r-%d", i), fmt.Sprintf("k-reserve-%d", i)); err == nil {
				mu.Lock()
				success++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if success != 10 {
		t.Fatalf("success = %d, want 10", success)
	}
	w, err := l.Wallet(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if w.Available != 0 {
		t.Fatalf("available = %d", w.Available)
	}
}

func TestMinTopup(t *testing.T) {
	ctx := context.Background()
	l := NewLedger()
	if err := l.Topup(ctx, "u1", 9900, "t1", "k1"); err != domain.ErrInvalidAmount {
		t.Fatalf("got %v", err)
	}
}
