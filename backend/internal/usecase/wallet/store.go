package wallet

import (
	"context"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// Store is the persistence interface for the wallet ledger. The in-memory
// Ledger and the D1-backed D1Ledger both satisfy it.
type Store interface {
	Topup(ctx context.Context, userID string, amount domain.Satang, ref, key string) error
	Reserve(ctx context.Context, userID string, amount domain.Satang, ref, key string) error
	Capture(ctx context.Context, userID string, reserved, actual domain.Satang, ref, key string) (released domain.Satang, err error)
	Release(ctx context.Context, userID string, amount domain.Satang, ref, key string) error
	Wallet(ctx context.Context, userID string) (domain.Wallet, error)
	Entries(ctx context.Context, userID string) ([]domain.WalletTransaction, error)
}

// compile-time checks
var (
	_ Store = (*Ledger)(nil)
)
