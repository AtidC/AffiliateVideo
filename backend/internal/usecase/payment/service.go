package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	paymentadapter "github.com/AtidC/AffiliateVideo/backend/internal/adapter/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

// MaxPromptPaySatang caps a single PromptPay top-up at ฿150,000.
const MaxPromptPaySatang domain.Satang = 15000000

var (
	ErrNotFound       = errors.New("payment intent not found")
	ErrForbidden      = errors.New("payment intent access denied")
	ErrDuplicateKey   = errors.New("duplicate payment idempotency key")
	ErrInvalidAmount  = errors.New("invalid top-up amount")
	ErrInvalidOutcome = errors.New("invalid simulated payment status")
	ErrNotConfigured  = errors.New("payment gateway not configured")
)

type mockSimulator interface {
	SimulateResult(chargeID, status string) error
}

type Service struct {
	gateway     paymentadapter.Gateway
	store       Store
	ledger      wallet.Store
	now         func() time.Time
	seq         atomic.Int64
	reconcileMu sync.Mutex
}

func NewService(gateway paymentadapter.Gateway, store Store, ledger wallet.Store) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	return &Service{
		gateway: gateway,
		store:   store,
		ledger:  ledger,
		now:     time.Now,
	}
}

func (s *Service) IsConfigured() bool {
	return s != nil && s.gateway != nil
}

func (s *Service) IsMock() bool {
	if !s.IsConfigured() {
		return false
	}
	_, ok := s.gateway.(mockSimulator)
	return ok
}

func (s *Service) SimulatePayment(ctx context.Context, userID, intentID, outcome string) (domain.PaymentIntent, error) {
	if !s.IsMock() {
		return domain.PaymentIntent{}, ErrForbidden
	}
	sim := s.gateway.(mockSimulator)
	normalized := strings.ToLower(strings.TrimSpace(outcome))
	if normalized == "" {
		normalized = "successful"
	}
	if normalized != "successful" && normalized != "failed" && normalized != "expired" {
		return domain.PaymentIntent{}, ErrInvalidOutcome
	}
	intent, err := s.store.Get(ctx, strings.TrimSpace(intentID))
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if intent.UserID != strings.TrimSpace(userID) {
		return domain.PaymentIntent{}, ErrForbidden
	}
	if err := sim.SimulateResult(intent.GatewayRef, normalized); err != nil {
		return domain.PaymentIntent{}, err
	}
	return s.GetAndSync(ctx, userID, intentID)
}

func (s *Service) HasWebhookSecret() bool {
	return s.IsConfigured() && s.gateway.HasWebhookSecret()
}

func (s *Service) VerifyWebhookSignature(signatureHeader, timestampHeader string, payload []byte) bool {
	if !s.IsConfigured() {
		return false
	}
	return s.gateway.VerifyWebhookSignature(signatureHeader, timestampHeader, payload)
}

func (s *Service) CreatePromptPayTopup(
	ctx context.Context,
	userID string,
	amount domain.Satang,
	idempotencyKey string,
) (domain.PaymentIntent, error) {
	if !s.IsConfigured() {
		return domain.PaymentIntent{}, ErrNotConfigured
	}
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return domain.PaymentIntent{}, ErrForbidden
	}
	if amount < domain.MinTopupSatang || amount > MaxPromptPaySatang {
		return domain.PaymentIntent{}, ErrInvalidAmount
	}
	idem := strings.TrimSpace(idempotencyKey)
	if idem != "" {
		existing, err := s.store.GetByIdempotencyKey(ctx, idem)
		if err == nil {
			if existing.UserID != uid {
				return domain.PaymentIntent{}, ErrDuplicateKey
			}
			return existing, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return domain.PaymentIntent{}, err
		}
	}

	now := s.now().UTC()
	id := fmt.Sprintf("pay-%d-%04d", now.UnixNano(), s.seq.Add(1))
	charge, err := s.gateway.CreatePromptPayCharge(ctx, amount, map[string]string{
		"payment_intent_id": id,
		"user_id":           uid,
	}, idem)
	if err != nil {
		if errors.Is(err, paymentadapter.ErrNotConfigured) {
			return domain.PaymentIntent{}, ErrNotConfigured
		}
		return domain.PaymentIntent{}, err
	}

	provider := "omise"
	if s.IsMock() {
		provider = "omise_mock"
	}
	intent := domain.PaymentIntent{
		ID:             id,
		UserID:         uid,
		Amount:         amount,
		Status:         "pending",
		Provider:       provider,
		GatewayRef:     charge.ChargeID,
		SourceID:       charge.SourceID,
		QRImageURL:     charge.QRImageURL,
		ExpiresAt:      charge.ExpiresAt,
		IdempotencyKey: idem,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.Save(ctx, intent); err != nil {
		return domain.PaymentIntent{}, err
	}
	return intent, nil
}

func (s *Service) GetAndSync(ctx context.Context, userID, intentID string) (domain.PaymentIntent, error) {
	if !s.IsConfigured() {
		return domain.PaymentIntent{}, ErrNotConfigured
	}
	intent, err := s.store.Get(ctx, strings.TrimSpace(intentID))
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if intent.UserID != strings.TrimSpace(userID) {
		return domain.PaymentIntent{}, ErrForbidden
	}
	if intent.Status == "pending" && intent.GatewayRef != "" {
		charge, err := s.gateway.GetCharge(ctx, intent.GatewayRef)
		if err != nil {
			// Return stored state rather than failing polling if Omise blips? Wait:
			// propagate provider error only if caller cares; returning stored intent keeps UI calm.
			return intent, nil
		}
		updated, _, err := s.reconcileCharge(ctx, intent, charge)
		if err != nil {
			return domain.PaymentIntent{}, err
		}
		return updated, nil
	}
	return intent, nil
}

// HandleOmiseWebhook processes an Omise charge webhook by always re-fetching
// the authoritative charge state from Omise before crediting the wallet.
// Returns (intent, creditedNow, err).
func (s *Service) HandleOmiseWebhook(ctx context.Context, chargeID string) (domain.PaymentIntent, bool, error) {
	if !s.IsConfigured() {
		return domain.PaymentIntent{}, false, ErrNotConfigured
	}
	id := strings.TrimSpace(chargeID)
	if id == "" {
		return domain.PaymentIntent{}, false, nil
	}
	intent, err := s.store.GetByChargeID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return domain.PaymentIntent{}, false, nil
		}
		return domain.PaymentIntent{}, false, err
	}
	if intent.Status == "succeeded" {
		return intent, false, nil
	}
	charge, err := s.gateway.GetCharge(ctx, id)
	if err != nil {
		return domain.PaymentIntent{}, false, err
	}
	return s.reconcileCharge(ctx, intent, charge)
}

func (s *Service) reconcileCharge(
	ctx context.Context,
	intent domain.PaymentIntent,
	charge paymentadapter.PromptPayCharge,
) (domain.PaymentIntent, bool, error) {
	s.reconcileMu.Lock()
	defer s.reconcileMu.Unlock()

	latest, err := s.store.Get(ctx, intent.ID)
	if err != nil {
		return domain.PaymentIntent{}, false, err
	}
	if latest.Status == "succeeded" {
		return latest, false, nil
	}

	switch strings.ToLower(strings.TrimSpace(charge.Status)) {
	case "successful":
		if !charge.Paid {
			return latest, false, nil
		}
		if charge.Amount != latest.Amount || !strings.EqualFold(charge.Currency, "THB") {
			return domain.PaymentIntent{}, false, fmt.Errorf(
				"payment amount mismatch: expected %d THB, got %d %s",
				latest.Amount, charge.Amount, charge.Currency,
			)
		}
		creditKey := "omise:" + latest.GatewayRef
		if err := s.ledger.Topup(ctx, latest.UserID, latest.Amount, latest.ID, creditKey); err != nil {
			if !errors.Is(err, wallet.ErrDuplicateKey) {
				return domain.PaymentIntent{}, false, err
			}
		}
		latest.Status = "succeeded"
		latest.UpdatedAt = s.now().UTC()
		if err := s.store.Save(ctx, latest); err != nil {
			return domain.PaymentIntent{}, false, err
		}
		return latest, true, nil
	case "expired":
		if latest.Status != "expired" {
			latest.Status = "expired"
			latest.UpdatedAt = s.now().UTC()
			if err := s.store.Save(ctx, latest); err != nil {
				return domain.PaymentIntent{}, false, err
			}
		}
		return latest, false, nil
	case "failed", "reversed":
		if latest.Status != "failed" {
			latest.Status = "failed"
			latest.UpdatedAt = s.now().UTC()
			if err := s.store.Save(ctx, latest); err != nil {
				return domain.PaymentIntent{}, false, err
			}
		}
		return latest, false, nil
	default:
		return latest, false, nil
	}
}
