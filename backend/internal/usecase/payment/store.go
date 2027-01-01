package payment

import (
	"context"
	"sync"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// Store persists PromptPay PaymentIntents.
type Store interface {
	Save(ctx context.Context, intent domain.PaymentIntent) error
	Get(ctx context.Context, id string) (domain.PaymentIntent, error)
	GetByChargeID(ctx context.Context, chargeID string) (domain.PaymentIntent, error)
	GetByIdempotencyKey(ctx context.Context, key string) (domain.PaymentIntent, error)
}

// MemoryStore is a thread-safe in-memory Store for local dev and unit tests.
type MemoryStore struct {
	mu      sync.RWMutex
	byID    map[string]domain.PaymentIntent
	byChrg  map[string]string
	byIdem  map[string]string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID:   map[string]domain.PaymentIntent{},
		byChrg: map[string]string{},
		byIdem: map[string]string{},
	}
}

func (m *MemoryStore) Save(_ context.Context, intent domain.PaymentIntent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if intent.IdempotencyKey != "" {
		if existingID, ok := m.byIdem[intent.IdempotencyKey]; ok && existingID != intent.ID {
			return ErrDuplicateKey
		}
	}
	if intent.GatewayRef != "" {
		if existingID, ok := m.byChrg[intent.GatewayRef]; ok && existingID != intent.ID {
			return ErrDuplicateKey
		}
	}
	m.byID[intent.ID] = intent
	if intent.GatewayRef != "" {
		m.byChrg[intent.GatewayRef] = intent.ID
	}
	if intent.IdempotencyKey != "" {
		m.byIdem[intent.IdempotencyKey] = intent.ID
	}
	return nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (domain.PaymentIntent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	intent, ok := m.byID[id]
	if !ok {
		return domain.PaymentIntent{}, ErrNotFound
	}
	return intent, nil
}

func (m *MemoryStore) GetByChargeID(_ context.Context, chargeID string) (domain.PaymentIntent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.byChrg[chargeID]
	if !ok {
		return domain.PaymentIntent{}, ErrNotFound
	}
	intent, ok := m.byID[id]
	if !ok {
		return domain.PaymentIntent{}, ErrNotFound
	}
	return intent, nil
}

func (m *MemoryStore) GetByIdempotencyKey(_ context.Context, key string) (domain.PaymentIntent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.byIdem[key]
	if !ok {
		return domain.PaymentIntent{}, ErrNotFound
	}
	intent, ok := m.byID[id]
	if !ok {
		return domain.PaymentIntent{}, ErrNotFound
	}
	return intent, nil
}
