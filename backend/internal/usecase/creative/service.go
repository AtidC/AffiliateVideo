package creative

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrVersionConflict = errors.New("component version conflict")
	ErrInvalidEdit     = errors.New("invalid component edit")
)

// Component kinds that can be edited independently.
var editableKinds = map[string]bool{
	"concept": true, "audience": true, "character": true, "visual": true,
	"hook": true, "script": true, "audio": true, "cta": true,
}

// Service owns creative plan revisions and per-component version history.
// It is in-memory for local development; production uses Firestore with the
// same invariants (approved revisions immutable, edits touch one component).
type Service struct {
	mu       sync.Mutex
	llm      llm.CreativeLLM
	plans    map[string][]domain.CreativePlan                 // projectID -> revisions (index 0 = rev 1)
	versions map[string]map[string][]domain.CreativeComponent // projectID -> kind -> versions
	now      func() time.Time
}

func NewService(client llm.CreativeLLM) *Service {
	return &Service{
		llm:      client,
		plans:    map[string][]domain.CreativePlan{},
		versions: map[string]map[string][]domain.CreativeComponent{},
		now:      time.Now,
	}
}

// SetLLMJSONMode toggles response_format json_object on the adapter when it
// supports the llm.JSONModeSetter interface; otherwise it is a no-op.
func (s *Service) SetLLMJSONMode(enabled bool) {
	if setter, ok := s.llm.(llm.JSONModeSetter); ok {
		setter.SetJSONMode(enabled)
	}
}

// LLM returns the underlying CreativeLLM client.
func (s *Service) LLM() llm.CreativeLLM { return s.llm }

// SetLLMReasoningEffort forwards reasoning_effort to the adapter when
// supported (limits thinking-token spend on Deploy.com reasoning models).
func (s *Service) SetLLMReasoningEffort(effort string) {
	if c, ok := s.llm.(interface{ SetReasoningEffort(string) }); ok {
		c.SetReasoningEffort(effort)
	}
}

// SetLLMMaxCompletionTokens forwards an output token cap to the adapter when
// supported.
func (s *Service) SetLLMMaxCompletionTokens(n int) {
	if c, ok := s.llm.(interface{ SetMaxCompletionTokens(int) }); ok {
		c.SetMaxCompletionTokens(n)
	}
}

// SetLLMSamplingParams forwards anti-repetition sampling params to the
// adapter when supported (nil = omit, provider default applies).
func (s *Service) SetLLMSamplingParams(frequency, presence, temperature *float64) {
	if c, ok := s.llm.(interface {
		SetSamplingParams(*float64, *float64, *float64)
	}); ok {
		c.SetSamplingParams(frequency, presence, temperature)
	}
}

// Generate calls CreativeLLM, parses and validates the plan, and stores it as
// revision 1 (draft) with initial component versions.
func (s *Service) Generate(ctx context.Context, projectID string, req llm.CreativeRequest) (domain.CreativePlan, error) {
	if s.llm == nil {
		return domain.CreativePlan{}, llm.ErrNotConfigured
	}
	raw, err := s.llm.GenerateCreativePlan(ctx, req)
	if err != nil {
		return domain.CreativePlan{}, err
	}
	plan, err := parsePlan(raw)
	if err != nil {
		return domain.CreativePlan{}, err
	}
	plan.SchemaVersion = domain.CreativePlanSchemaVersion
	plan.ProjectID = projectID
	plan.Revision = 1
	plan.Status = "draft"
	plan.CreatedAt = s.now().UTC()
	if len(plan.Product.Facts) == 0 {
		plan.Product.Facts = req.ProductFacts
	}
	if len(plan.Product.Unknown) == 0 {
		plan.Product.Unknown = req.Unknowns
	}
	if err := plan.Validate(); err != nil {
		return domain.CreativePlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[projectID] = []domain.CreativePlan{plan}
	s.versions[projectID] = map[string][]domain.CreativeComponent{}
	for kind, content := range componentContents(plan) {
		s.versions[projectID][kind] = []domain.CreativeComponent{{
			ID:        projectID + ":" + kind,
			ProjectID: projectID,
			Kind:      kind,
			Version:   1,
			Content:   content,
			UpdatedAt: plan.CreatedAt,
		}}
	}
	return plan, nil
}

// Plan returns a specific revision (1-based). revision 0 returns the latest.
func (s *Service) Plan(projectID string, revision int) (domain.CreativePlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	revs, ok := s.plans[projectID]
	if !ok || len(revs) == 0 {
		return domain.CreativePlan{}, ErrNotFound
	}
	if revision == 0 {
		return revs[len(revs)-1], nil
	}
	if revision < 1 || revision > len(revs) {
		return domain.CreativePlan{}, ErrNotFound
	}
	return revs[revision-1], nil
}

// EditComponent creates a new draft revision where only the targeted
// component changes. All other components keep their previous version and
// content. expectedVersion must match the current component version.
func (s *Service) EditComponent(projectID, kind, content string, expectedVersion int) (domain.CreativePlan, domain.CreativeComponent, error) {
	if !editableKinds[kind] {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrInvalidEdit
	}
	if strings.TrimSpace(content) == "" {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrInvalidEdit
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	revs, ok := s.plans[projectID]
	if !ok || len(revs) == 0 {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrNotFound
	}
	latest := revs[len(revs)-1]
	if latest.Status == "approved" {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrInvalidEdit
	}
	versions := s.versions[projectID][kind]
	if len(versions) == 0 {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrNotFound
	}
	current := versions[len(versions)-1]
	if expectedVersion != 0 && expectedVersion != current.Version {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrVersionConflict
	}

	next := latest
	next.Revision = latest.Revision + 1
	next.CreatedAt = s.now().UTC()
	switch kind {
	case "concept":
		next.Concept = content
	case "audience":
		next.Audience = content
	case "character":
		next.Character = content
	case "visual":
		next.Visual = content
	case "hook":
		next.Hook = content
	case "script":
		next.Script = content
	case "audio":
		next.Audio = content
	case "cta":
		next.CTA = content
	}
	if err := next.Validate(); err != nil {
		return domain.CreativePlan{}, domain.CreativeComponent{}, fmt.Errorf("%w: %v", ErrInvalidEdit, err)
	}
	component := domain.CreativeComponent{
		ID:        current.ID,
		ProjectID: projectID,
		Kind:      kind,
		Version:   current.Version + 1,
		Content:   content,
		UpdatedAt: next.CreatedAt,
	}
	s.plans[projectID] = append(revs, next)
	s.versions[projectID][kind] = append(versions, component)
	return next, component, nil
}

// Components returns the latest version of every component for a project.
func (s *Service) Components(projectID string) ([]domain.CreativeComponent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byKind, ok := s.versions[projectID]
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]domain.CreativeComponent, 0, len(byKind))
	for _, versions := range byKind {
		out = append(out, versions[len(versions)-1])
	}
	return out, nil
}

// ComponentHistory returns all versions of one component.
func (s *Service) ComponentHistory(projectID, kind string) ([]domain.CreativeComponent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	versions := s.versions[projectID][kind]
	if len(versions) == 0 {
		return nil, ErrNotFound
	}
	out := make([]domain.CreativeComponent, len(versions))
	copy(out, versions)
	return out, nil
}

// Approve marks the latest revision as approved. Approved revisions are
// immutable: further edits are rejected.
func (s *Service) Approve(projectID string) (domain.CreativePlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	revs, ok := s.plans[projectID]
	if !ok || len(revs) == 0 {
		return domain.CreativePlan{}, ErrNotFound
	}
	latest := revs[len(revs)-1]
	if latest.Status == "approved" {
		return latest, nil
	}
	latest.Status = "approved"
	revs[len(revs)-1] = latest
	s.plans[projectID] = revs
	return latest, nil
}

func parsePlan(raw string) (domain.CreativePlan, error) {
	trimmed := strings.TrimSpace(raw)
	// Tolerate markdown code fences around JSON.
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)
	var plan domain.CreativePlan
	if err := json.Unmarshal([]byte(trimmed), &plan); err != nil {
		return domain.CreativePlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}
	return plan, nil
}

func componentContents(p domain.CreativePlan) map[string]string {
	return map[string]string{
		"concept":   p.Concept,
		"audience":  p.Audience,
		"character": p.Character,
		"visual":    p.Visual,
		"hook":      p.Hook,
		"script":    p.Script,
		"audio":     p.Audio,
		"cta":       p.CTA,
	}
}
