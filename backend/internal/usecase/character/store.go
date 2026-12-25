package character

import (
	"context"
	"sync"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// Store persists character assets across restarts (ADR-05). The library is
// character-only (AGENTS.md §3.9): no scene/style/props assets exist here.
type Store interface {
	Save(ctx context.Context, c domain.CharacterAsset) error
	Get(ctx context.Context, id string) (domain.CharacterAsset, error)
	ListByOwner(ctx context.Context, ownerID string) ([]domain.CharacterAsset, error)
}

// MemoryStore is the default thread-safe in-memory Store.
type MemoryStore struct {
	mu         sync.Mutex
	characters map[string]domain.CharacterAsset
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{characters: map[string]domain.CharacterAsset{}}
}

func (m *MemoryStore) Save(_ context.Context, c domain.CharacterAsset) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.characters[c.ID] = c
	return nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (domain.CharacterAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.characters[id]
	if !ok {
		return domain.CharacterAsset{}, ErrNotFound
	}
	return c, nil
}

func (m *MemoryStore) ListByOwner(_ context.Context, ownerID string) ([]domain.CharacterAsset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.CharacterAsset, 0, len(m.characters))
	for _, c := range m.characters {
		if c.OwnerID != ownerID {
			continue
		}
		// Soft-deleted assets never appear in listings.
		if c.DeletedAt != nil || c.Status == "deleted" {
			continue
		}
		out = append(out, c)
	}
	// Newest created first.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].CreatedAt.After(out[i].CreatedAt) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}
