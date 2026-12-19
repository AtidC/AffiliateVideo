package wallet

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

var (
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrDuplicateKey      = errors.New("duplicate idempotency key")
)

// Ledger is an in-memory append-only wallet ledger used for tests and local dev.
// Production implementation uses Firestore transactions with the same invariants.
type Ledger struct {
	mu      sync.Mutex
	wallets map[string]*domain.Wallet
	entries []domain.WalletTransaction
	keys    map[string]bool
	now     func() time.Time
}

func NewLedger() *Ledger {
	return &Ledger{
		wallets: map[string]*domain.Wallet{},
		keys:    map[string]bool{},
		now:     time.Now,
	}
}

func (l *Ledger) wallet(userID string) *domain.Wallet {
	w, ok := l.wallets[userID]
	if !ok {
		w = &domain.Wallet{UserID: userID}
		l.wallets[userID] = w
	}
	return w
}

func (l *Ledger) appendLocked(userID string, typ domain.LedgerEntryType, amount domain.Satang, ref, key, desc string) error {
	if key != "" && l.keys[key] {
		return ErrDuplicateKey
	}
	if key != "" {
		l.keys[key] = true
	}
	l.entries = append(l.entries, domain.WalletTransaction{
		ID:             ref,
		UserID:         userID,
		Type:           typ,
		Amount:         amount,
		ReferenceID:    ref,
		IdempotencyKey: key,
		Description:    desc,
		CreatedAt:      l.now(),
	})
	return nil
}

func (l *Ledger) Topup(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount < domain.MinTopupSatang {
		return domain.ErrInvalidAmount
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.wallet(userID)
	if err := l.appendLocked(userID, domain.LedgerTopup, amount, ref, key, "top-up"); err != nil {
		return err
	}
	w.Available += amount
	w.UpdatedAt = l.now()
	return nil
}

func (l *Ledger) Reserve(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount <= 0 {
		return domain.ErrInvalidAmount
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.wallet(userID)
	if w.Available < amount {
		return ErrInsufficientFunds
	}
	if err := l.appendLocked(userID, domain.LedgerReserve, -amount, ref, key, "reserve for generation"); err != nil {
		return err
	}
	w.Available -= amount
	w.Reserved += amount
	w.UpdatedAt = l.now()
	return nil
}

func (l *Ledger) Capture(ctx context.Context, userID string, reserved, actual domain.Satang, ref, key string) (released domain.Satang, err error) {
	if actual < 0 || actual > reserved {
		return 0, domain.ErrInvalidAmount
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.wallet(userID)
	if w.Reserved < reserved {
		return 0, ErrInsufficientFunds
	}
	if err := l.appendLocked(userID, domain.LedgerCapture, -actual, ref, key, "capture actual usage"); err != nil {
		return 0, err
	}
	released = reserved - actual
	if released > 0 {
		if err := l.appendLocked(userID, domain.LedgerRelease, released, ref, key+":release", "release unused reservation"); err != nil {
			return 0, err
		}
	}
	w.Reserved -= reserved
	w.Available += released
	w.UpdatedAt = l.now()
	return released, nil
}

func (l *Ledger) Release(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount <= 0 {
		return domain.ErrInvalidAmount
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.wallet(userID)
	if w.Reserved < amount {
		return ErrInsufficientFunds
	}
	if err := l.appendLocked(userID, domain.LedgerRelease, amount, ref, key, "release reservation"); err != nil {
		return err
	}
	w.Reserved -= amount
	w.Available += amount
	w.UpdatedAt = l.now()
	return nil
}

func (l *Ledger) Wallet(ctx context.Context, userID string) (domain.Wallet, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return *l.wallet(userID), nil
}

func (l *Ledger) Entries(ctx context.Context, userID string) ([]domain.WalletTransaction, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]domain.WalletTransaction, 0)
	for _, e := range l.entries {
		if e.UserID == userID {
			out = append(out, e)
		}
	}
	return out, nil
}
