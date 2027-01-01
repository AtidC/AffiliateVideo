package payment

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	paymentadapter "github.com/AtidC/AffiliateVideo/backend/internal/adapter/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type fakeGateway struct {
	mu          sync.Mutex
	createCalls int
	charge      paymentadapter.PromptPayCharge
	hasSecret   bool
	sigValid    bool
}

func (f *fakeGateway) CreatePromptPayCharge(_ context.Context, amount domain.Satang, _ map[string]string, _ string) (paymentadapter.PromptPayCharge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	exp := time.Now().UTC().Add(15 * time.Minute)
	f.charge = paymentadapter.PromptPayCharge{
		ChargeID:   fmt.Sprintf("chrg_fake_%d", f.createCalls),
		SourceID:   fmt.Sprintf("src_fake_%d", f.createCalls),
		Amount:     amount,
		Currency:   "THB",
		Status:     "pending",
		Paid:       false,
		QRImageURL: "https://example.test/qr.png",
		ExpiresAt:  &exp,
	}
	return f.charge, nil
}

func (f *fakeGateway) GetCharge(_ context.Context, _ string) (paymentadapter.PromptPayCharge, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.charge, nil
}

func (f *fakeGateway) VerifyWebhookSignature(_, _ string, _ []byte) bool { return f.sigValid }
func (f *fakeGateway) HasWebhookSecret() bool                            { return f.hasSecret }

func TestPaymentServiceAmountBoundsAndIdempotency(t *testing.T) {
	gw := &fakeGateway{}
	ledger := wallet.NewLedger()
	svc := NewService(gw, NewMemoryStore(), ledger)
	ctx := context.Background()

	if _, err := svc.CreatePromptPayTopup(ctx, "u1", 9999, "k1"); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount below min, got %v", err)
	}
	if _, err := svc.CreatePromptPayTopup(ctx, "u1", MaxPromptPaySatang+1, "k2"); !errors.Is(err, ErrInvalidAmount) {
		t.Fatalf("expected ErrInvalidAmount above max, got %v", err)
	}

	first, err := svc.CreatePromptPayTopup(ctx, "u1", 20000, "idem-1")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	second, err := svc.CreatePromptPayTopup(ctx, "u1", 20000, "idem-1")
	if err != nil {
		t.Fatalf("idempotent retry failed: %v", err)
	}
	if first.ID != second.ID || gw.createCalls != 1 {
		t.Fatalf("expected idempotent retry to reuse intent and single gateway call, got calls=%d", gw.createCalls)
	}
	if _, err := svc.CreatePromptPayTopup(ctx, "u2", 20000, "idem-1"); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey for different user, got %v", err)
	}
}

func TestPaymentServiceConcurrentReconcileCreditsOnce(t *testing.T) {
	gw := &fakeGateway{}
	ledger := wallet.NewLedger()
	svc := NewService(gw, NewMemoryStore(), ledger)
	ctx := context.Background()

	intent, err := svc.CreatePromptPayTopup(ctx, "u1", 30000, "idem-once")
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if _, err := svc.GetAndSync(ctx, "other-user", intent.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for wrong owner, got %v", err)
	}

	gw.mu.Lock()
	gw.charge.Status = "successful"
	gw.charge.Paid = true
	gw.mu.Unlock()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = svc.GetAndSync(ctx, "u1", intent.ID)
	}()
	go func() {
		defer wg.Done()
		_, _, _ = svc.HandleOmiseWebhook(ctx, intent.GatewayRef)
	}()
	wg.Wait()

	bal, err := ledger.Wallet(ctx, "u1")
	if err != nil {
		t.Fatalf("wallet read failed: %v", err)
	}
	if bal.Available != 30000 {
		t.Fatalf("expected wallet credited exactly once (30000), got %d", bal.Available)
	}
}

func TestPaymentServiceMismatchAndTerminalStatuses(t *testing.T) {
	ctx := context.Background()

	t.Run("amount mismatch does not credit", func(t *testing.T) {
		gw := &fakeGateway{}
		ledger := wallet.NewLedger()
		svc := NewService(gw, NewMemoryStore(), ledger)
		intent, _ := svc.CreatePromptPayTopup(ctx, "u1", 20000, "m1")
		gw.charge.Status = "successful"
		gw.charge.Paid = true
		gw.charge.Amount = 10000

		if _, _, err := svc.HandleOmiseWebhook(ctx, intent.GatewayRef); err == nil {
			t.Fatalf("expected error on amount mismatch")
		}
		bal, _ := ledger.Wallet(ctx, "u1")
		if bal.Available != 0 {
			t.Fatalf("expected 0 balance after mismatch, got %d", bal.Available)
		}
	})

	t.Run("expired and failed do not credit", func(t *testing.T) {
		gw := &fakeGateway{}
		ledger := wallet.NewLedger()
		svc := NewService(gw, NewMemoryStore(), ledger)
		intent, _ := svc.CreatePromptPayTopup(ctx, "u1", 20000, "e1")
		gw.charge.Status = "expired"
		got, err := svc.GetAndSync(ctx, "u1", intent.ID)
		if err != nil || got.Status != "expired" {
			t.Fatalf("expected expired status, got %+v err=%v", got, err)
		}
		bal, _ := ledger.Wallet(ctx, "u1")
		if bal.Available != 0 {
			t.Fatalf("expected 0 balance for expired, got %d", bal.Available)
		}

		intent2, _ := svc.CreatePromptPayTopup(ctx, "u1", 20000, "f1")
		gw.charge.Status = "failed"
		got2, err := svc.GetAndSync(ctx, "u1", intent2.ID)
		if err != nil || got2.Status != "failed" {
			t.Fatalf("expected failed status, got %+v err=%v", got2, err)
		}
	})
}
