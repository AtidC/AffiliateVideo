package prompt

import (
	"sync"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// Store persists creative plans and component versions. The in-memory
// implementation keeps the previous behavior; D1-backed implementations
// survive restarts (ADR-05).
type Store interface {
	// SavePlan upserts a plan revision and its component versions.
	SavePlan(plan domain.VideoPromptPlan, components []domain.PromptComponent) error
	// Plan returns one revision; revision 0 means the latest.
	Plan(projectID string, revision int) (domain.VideoPromptPlan, error)
	// ApprovePlan marks the latest revision approved.
	ApprovePlan(projectID string) (domain.VideoPromptPlan, error)
	// Components returns the latest version of every component.
	Components(projectID string) ([]domain.PromptComponent, error)
	// ComponentHistory returns all versions of one component.
	ComponentHistory(projectID, kind string) ([]domain.PromptComponent, error)
}

// MemoryStore is the default thread-safe in-memory Store.
type MemoryStore struct {
	mu       sync.Mutex
	plans    map[string][]domain.VideoPromptPlan                 // projectID -> revisions (index 0 = rev 1)
	versions map[string]map[string][]domain.PromptComponent // projectID -> kind -> versions
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		plans:    map[string][]domain.VideoPromptPlan{},
		versions: map[string]map[string][]domain.PromptComponent{},
	}
}

func (m *MemoryStore) SavePlan(plan domain.VideoPromptPlan, components []domain.PromptComponent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	revs := m.plans[plan.ProjectID]
	if plan.Revision <= len(revs) {
		revs[plan.Revision-1] = plan
	} else {
		m.plans[plan.ProjectID] = append(revs, plan)
	}
	if m.versions[plan.ProjectID] == nil {
		m.versions[plan.ProjectID] = map[string][]domain.PromptComponent{}
	}
	for _, c := range components {
		versions := m.versions[plan.ProjectID][c.Kind]
		replaced := false
		for i := range versions {
			if versions[i].Version == c.Version {
				versions[i] = c
				replaced = true
				break
			}
		}
		if !replaced {
			m.versions[plan.ProjectID][c.Kind] = append(versions, c)
		}
	}
	return nil
}

func (m *MemoryStore) Plan(projectID string, revision int) (domain.VideoPromptPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	revs, ok := m.plans[projectID]
	if !ok || len(revs) == 0 {
		return domain.VideoPromptPlan{}, ErrNotFound
	}
	if revision == 0 {
		return revs[len(revs)-1], nil
	}
	if revision < 1 || revision > len(revs) {
		return domain.VideoPromptPlan{}, ErrNotFound
	}
	return revs[revision-1], nil
}

func (m *MemoryStore) ApprovePlan(projectID string) (domain.VideoPromptPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	revs, ok := m.plans[projectID]
	if !ok || len(revs) == 0 {
		return domain.VideoPromptPlan{}, ErrNotFound
	}
	latest := revs[len(revs)-1]
	if latest.Status == "approved" {
		return latest, nil
	}
	latest.Status = "approved"
	revs[len(revs)-1] = latest
	m.plans[projectID] = revs
	return latest, nil
}

func (m *MemoryStore) Components(projectID string) ([]domain.PromptComponent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	byKind, ok := m.versions[projectID]
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]domain.PromptComponent, 0, len(byKind))
	for _, versions := range byKind {
		out = append(out, versions[len(versions)-1])
	}
	return out, nil
}

func (m *MemoryStore) ComponentHistory(projectID, kind string) ([]domain.PromptComponent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	versions := m.versions[projectID][kind]
	if len(versions) == 0 {
		return nil, ErrNotFound
	}
	out := make([]domain.PromptComponent, len(versions))
	copy(out, versions)
	return out, nil
}
