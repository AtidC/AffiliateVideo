package project

import (
	"context"
	"sync"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// Store persists projects across restarts (ADR-05).
type Store interface {
	Save(ctx context.Context, p domain.Project) error
	Get(ctx context.Context, id string) (domain.Project, error)
	ListByOwner(ctx context.Context, ownerID, status, query string) ([]domain.Project, error)
}

// MemoryStore is the default thread-safe in-memory Store.
type MemoryStore struct {
	mu       sync.Mutex
	projects map[string]domain.Project
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{projects: map[string]domain.Project{}}
}

func (m *MemoryStore) Save(_ context.Context, p domain.Project) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Copy the reference image slice to avoid aliasing between callers.
	if p.ReferenceImages != nil {
		p.ReferenceImages = append([]string(nil), p.ReferenceImages...)
	}
	m.projects[p.ID] = p
	return nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (domain.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[id]
	if !ok {
		return domain.Project{}, ErrNotFound
	}
	if p.ReferenceImages != nil {
		p.ReferenceImages = append([]string(nil), p.ReferenceImages...)
	}
	return p, nil
}

func (m *MemoryStore) ListByOwner(_ context.Context, ownerID, status, query string) ([]domain.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]domain.Project, 0, len(m.projects))
	for _, p := range m.projects {
		if p.OwnerID != ownerID {
			continue
		}
		if status != "" && string(p.Status) != status {
			continue
		}
		if query != "" && !containsFold(p.ProductTitle, query) {
			continue
		}
		if p.ReferenceImages != nil {
			p.ReferenceImages = append([]string(nil), p.ReferenceImages...)
		}
		out = append(out, p)
	}
	// Newest updated first.
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].UpdatedAt.After(out[i].UpdatedAt) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

func containsFold(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	h := []rune(haystack)
	n := []rune(needle)
	for i := 0; i+len(n) <= len(h); i++ {
		match := true
		for j := range n {
			if lower(h[i+j]) != lower(n[j]) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func lower(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}
