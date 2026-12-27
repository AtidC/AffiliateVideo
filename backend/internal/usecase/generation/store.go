package generation

import (
	"sort"
	"sync"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// RunRecord is the full persisted state of one generation run.
type RunRecord struct {
	Run              domain.GenerationRun
	Scenes           []domain.GenerationScene
	Request          ConfirmRequest
	Outstanding      domain.Satang
	ReconciledActual domain.Satang
}

// Store persists generation runs across restarts (ADR-05). The in-memory
// implementation keeps the previous behavior; D1-backed implementations
// survive restarts and instances.
type Store interface {
	Save(rec RunRecord) error
	Update(rec RunRecord) error
	Get(runID string) (RunRecord, error)
	GetByKey(idempotencyKey string) (RunRecord, error)
	ListByProject(projectID string) ([]RunRecord, error)
}

// MemoryStore is the default thread-safe in-memory Store.
type MemoryStore struct {
	mu    sync.Mutex
	runs  map[string]RunRecord
	byKey map[string]string // idempotency key -> run ID
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		runs:  map[string]RunRecord{},
		byKey: map[string]string{},
	}
}

func (m *MemoryStore) Save(rec RunRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.runs[rec.Run.ID]; exists {
		return ErrDuplicateKey
	}
	m.runs[rec.Run.ID] = rec
	if rec.Run.IdempotencyKey != "" {
		m.byKey[rec.Run.IdempotencyKey] = rec.Run.ID
	}
	return nil
}

func (m *MemoryStore) Update(rec RunRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.runs[rec.Run.ID]; !exists {
		return ErrNotFound
	}
	m.runs[rec.Run.ID] = rec
	return nil
}

func (m *MemoryStore) Get(runID string) (RunRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.runs[runID]
	if !ok {
		return RunRecord{}, ErrNotFound
	}
	return rec, nil
}

func (m *MemoryStore) GetByKey(idempotencyKey string) (RunRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byKey[idempotencyKey]
	if !ok {
		return RunRecord{}, ErrNotFound
	}
	rec, ok := m.runs[id]
	if !ok {
		return RunRecord{}, ErrNotFound
	}
	return rec, nil
}

func (m *MemoryStore) ListByProject(projectID string) ([]RunRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]RunRecord, 0)
	for _, rec := range m.runs {
		if rec.Run.ProjectID == projectID {
			out = append(out, rec)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Run.CreatedAt.Equal(out[j].Run.CreatedAt) {
			return out[i].Run.ID > out[j].Run.ID
		}
		return out[i].Run.CreatedAt.After(out[j].Run.CreatedAt)
	})
	return out, nil
}
