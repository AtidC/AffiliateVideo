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
	"video_prompt": true,
}

// Service owns creative plan revisions and per-component version history.
// Reads and writes are delegated to a Store: the default MemoryStore keeps
// the previous behavior; D1-backed stores persist across restarts (ADR-05).
type Service struct {
	llm      llm.CreativeLLM
	store    Store
	qaMu     sync.Mutex
	qaCache  map[string]domain.PromptQAReport // key: projectID + ":" + revision
	now      func() time.Time
}

func NewService(client llm.CreativeLLM) *Service {
	return NewServiceWithStore(client, NewMemoryStore())
}

func NewServiceWithStore(client llm.CreativeLLM, store Store) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	return &Service{
		llm:     client,
		store:   store,
		qaCache: map[string]domain.PromptQAReport{},
		now:     time.Now,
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
	plan.ProductTitle = req.ProductTitle
	plan.Revision = 1
	plan.Status = "draft"
	plan.CreatedAt = s.now().UTC()
	if len(plan.Product.Facts) == 0 {
		plan.Product.Facts = req.ProductFacts
	}
	if len(plan.Product.Unknown) == 0 {
		plan.Product.Unknown = req.Unknowns
	}
	if strings.TrimSpace(plan.VideoPrompt) == "" {
		plan.VideoPrompt = deriveVideoPrompt(plan)
	}
	if err := plan.Validate(); err != nil {
		return domain.CreativePlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	components := make([]domain.CreativeComponent, 0, len(componentContents(plan)))
	for kind, content := range componentContents(plan) {
		components = append(components, domain.CreativeComponent{
			ID:        projectID + ":" + kind,
			ProjectID: projectID,
			Kind:      kind,
			Version:   1,
			Content:   content,
			UpdatedAt: plan.CreatedAt,
		})
	}
	if err := s.store.SavePlan(plan, components); err != nil {
		return domain.CreativePlan{}, err
	}
	return plan, nil
}

// Refine creates a new draft revision from the latest plan and user feedback.
func (s *Service) Refine(ctx context.Context, projectID, feedback string) (domain.CreativePlan, error) {
	if s.llm == nil {
		return domain.CreativePlan{}, llm.ErrNotConfigured
	}
	if strings.TrimSpace(feedback) == "" {
		return domain.CreativePlan{}, ErrInvalidEdit
	}
	latest, err := s.Plan(projectID, 0)
	if err != nil {
		return domain.CreativePlan{}, err
	}
	if latest.Status == "approved" {
		return domain.CreativePlan{}, ErrInvalidEdit
	}
	currentPlan, err := json.Marshal(latest)
	if err != nil {
		return domain.CreativePlan{}, err
	}

	raw, err := s.llm.GenerateCreativePlan(ctx, llm.CreativeRequest{
		Feedback:    feedback,
		CurrentPlan: string(currentPlan),
	})
	if err != nil {
		return domain.CreativePlan{}, err
	}
	next, err := parsePlan(raw)
	if err != nil {
		return domain.CreativePlan{}, err
	}
	next.SchemaVersion = domain.CreativePlanSchemaVersion
	next.ProjectID = projectID
	next.ProductTitle = latest.ProductTitle
	next.Revision = latest.Revision + 1
	next.Status = "draft"
	next.CreatedAt = s.now().UTC()
	if len(next.Product.Facts) == 0 {
		next.Product.Facts = latest.Product.Facts
	}
	if len(next.Product.Unknown) == 0 {
		next.Product.Unknown = latest.Product.Unknown
	}
	if strings.TrimSpace(next.VideoPrompt) == "" {
		next.VideoPrompt = deriveVideoPrompt(next)
	}
	if err := next.Validate(); err != nil {
		return domain.CreativePlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	components := make([]domain.CreativeComponent, 0, len(componentContents(next)))
	for kind, content := range componentContents(next) {
		versions, err := s.store.ComponentHistory(projectID, kind)
		if err != nil {
			return domain.CreativePlan{}, err
		}
		currentVersion := 1
		if len(versions) > 0 {
			currentVersion = versions[len(versions)-1].Version + 1
		}
		components = append(components, domain.CreativeComponent{
			ID:        projectID + ":" + kind,
			ProjectID: projectID,
			Kind:      kind,
			Version:   currentVersion,
			Content:   content,
			UpdatedAt: next.CreatedAt,
		})
	}
	if err := s.store.SavePlan(next, components); err != nil {
		return domain.CreativePlan{}, err
	}
	return next, nil
}

// Plan returns a specific revision (1-based). revision 0 returns the latest.
func (s *Service) Plan(projectID string, revision int) (domain.CreativePlan, error) {
	return s.store.Plan(projectID, revision)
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
	latest, err := s.Plan(projectID, 0)
	if err != nil {
		return domain.CreativePlan{}, domain.CreativeComponent{}, err
	}
	if latest.Status == "approved" {
		return domain.CreativePlan{}, domain.CreativeComponent{}, ErrInvalidEdit
	}
	versions, err := s.store.ComponentHistory(projectID, kind)
	if err != nil {
		return domain.CreativePlan{}, domain.CreativeComponent{}, err
	}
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
	case "video_prompt":
		next.VideoPrompt = content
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
	if err := s.store.SavePlan(next, []domain.CreativeComponent{component}); err != nil {
		return domain.CreativePlan{}, domain.CreativeComponent{}, err
	}
	return next, component, nil
}

// Components returns the latest version of every component for a project.
func (s *Service) Components(projectID string) ([]domain.CreativeComponent, error) {
	return s.store.Components(projectID)
}

// ComponentHistory returns all versions of one component.
func (s *Service) ComponentHistory(projectID, kind string) ([]domain.CreativeComponent, error) {
	return s.store.ComponentHistory(projectID, kind)
}

// Approve marks the latest revision as approved. Approved revisions are
// immutable: further edits are rejected.
func (s *Service) Approve(projectID string) (domain.CreativePlan, error) {
	return s.store.ApprovePlan(projectID)
}

// ErrQANotSupported is returned when the LLM adapter cannot run the
// Layer 2 Critic QA.
var ErrQANotSupported = errors.New("llm adapter does not support prompt QA")

// CheckPromptQA runs the Layer 2 Critic LLM QA for a plan revision and
// caches the result per (projectId, revision). revision 0 uses the latest.
func (s *Service) CheckPromptQA(ctx context.Context, projectID string, revision int) (domain.PromptQAReport, error) {
	checker, ok := s.llm.(llm.QAChecker)
	if !ok {
		return domain.PromptQAReport{}, ErrQANotSupported
	}
	plan, err := s.Plan(projectID, revision)
	if err != nil {
		return domain.PromptQAReport{}, err
	}
	key := projectID + ":" + fmt.Sprint(plan.Revision)
	s.qaMu.Lock()
	if cached, ok := s.qaCache[key]; ok {
		s.qaMu.Unlock()
		cached.Cached = true
		return cached, nil
	}
	s.qaMu.Unlock()

	if strings.TrimSpace(plan.VideoPrompt) == "" {
		return domain.PromptQAReport{}, ErrNotFound
	}
	raw, err := checker.CheckPromptQA(ctx, llm.QACheckRequest{
		ProductTitle:    plan.ProductTitle,
		VideoPrompt:     plan.VideoPrompt,
		DurationSeconds: totalPlanSeconds(plan),
		ReferenceCount:  len(plan.Product.Facts),
	})
	if err != nil {
		return domain.PromptQAReport{}, err
	}
	report, err := parseQAReport(raw)
	if err != nil {
		return domain.PromptQAReport{}, err
	}
	report.ProjectID = projectID
	report.Revision = plan.Revision
	report.CheckedAt = s.now().UTC()
	report.Cached = false
	s.qaMu.Lock()
	s.qaCache[key] = report
	s.qaMu.Unlock()
	return report, nil
}

func totalPlanSeconds(p domain.CreativePlan) int {
	total := 0
	for _, scene := range p.Scenes {
		total += scene.DurationSeconds
	}
	return total
}

func parseQAReport(raw string) (domain.PromptQAReport, error) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)
	var report domain.PromptQAReport
	if err := json.Unmarshal([]byte(trimmed), &report); err != nil {
		return domain.PromptQAReport{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}
	if report.Status == "" {
		return domain.PromptQAReport{}, fmt.Errorf("%w: missing status", llm.ErrInvalidOutput)
	}
	return report, nil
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
		"concept":      p.Concept,
		"audience":     p.Audience,
		"character":    p.Character,
		"visual":       p.Visual,
		"hook":         p.Hook,
		"script":       p.Script,
		"audio":        p.Audio,
		"cta":          p.CTA,
		"video_prompt": p.VideoPrompt,
	}
}

func deriveVideoPrompt(p domain.CreativePlan) string {
	prompts := make([]string, 0, len(p.Scenes))
	for _, scene := range p.Scenes {
		if strings.TrimSpace(scene.R2VPrompt) != "" {
			prompts = append(prompts, scene.R2VPrompt)
		}
	}
	return strings.Join(prompts, "\n\n")
}
