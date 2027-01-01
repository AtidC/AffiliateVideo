package statestore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/payment"
)

// D1PaymentStore implements payment.Store over the Worker state API
// (/state/payment-intent).
type D1PaymentStore struct {
	Ledger *D1Ledger
}

func NewD1PaymentStore(baseURL, token string) *D1PaymentStore {
	return &D1PaymentStore{Ledger: NewD1Ledger(baseURL, token)}
}

func (s *D1PaymentStore) Save(ctx context.Context, intent domain.PaymentIntent) error {
	var expiresAt any
	if intent.ExpiresAt != nil && !intent.ExpiresAt.IsZero() {
		expiresAt = intent.ExpiresAt.UTC().Format(time.RFC3339)
	}
	body := map[string]any{
		"id":             intent.ID,
		"userId":         intent.UserID,
		"amount":         int64(intent.Amount),
		"status":         intent.Status,
		"provider":       intent.Provider,
		"gatewayRef":     intent.GatewayRef,
		"sourceId":       intent.SourceID,
		"qrImageUrl":     intent.QRImageURL,
		"expiresAt":      expiresAt,
		"idempotencyKey": intent.IdempotencyKey,
		"createdAt":      intent.CreatedAt.UTC().Format(time.RFC3339),
		"updatedAt":      intent.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if _, err := s.Ledger.do(ctx, http.MethodPost, "/payment-intent", body); err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusConflict {
			return payment.ErrDuplicateKey
		}
		return err
	}
	return nil
}

func (s *D1PaymentStore) Get(ctx context.Context, id string) (domain.PaymentIntent, error) {
	return s.fetch(ctx, "id", id)
}

func (s *D1PaymentStore) GetByChargeID(ctx context.Context, chargeID string) (domain.PaymentIntent, error) {
	return s.fetch(ctx, "chargeId", chargeID)
}

func (s *D1PaymentStore) GetByIdempotencyKey(ctx context.Context, key string) (domain.PaymentIntent, error) {
	return s.fetch(ctx, "key", key)
}

func (s *D1PaymentStore) fetch(ctx context.Context, param, value string) (domain.PaymentIntent, error) {
	raw, err := s.Ledger.do(ctx, http.MethodGet, "/payment-intent?"+param+"="+url.QueryEscape(value), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.PaymentIntent{}, payment.ErrNotFound
		}
		return domain.PaymentIntent{}, err
	}
	var intent domain.PaymentIntent
	if err := json.Unmarshal(raw, &intent); err != nil {
		return domain.PaymentIntent{}, err
	}
	if intent.ID == "" {
		return domain.PaymentIntent{}, fmt.Errorf("state: payment intent payload missing id")
	}
	return intent, nil
}
