package prompt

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
	llm     llm.PromptLLM
	store   Store
	qaMu    sync.Mutex
	qaCache map[string]domain.PromptQAReport // key: projectID + ":" + revision
	now     func() time.Time
}

func NewService(client llm.PromptLLM) *Service {
	return NewServiceWithStore(client, NewMemoryStore())
}

func NewServiceWithStore(client llm.PromptLLM, store Store) *Service {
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

// LLM returns the underlying PromptLLM client.
func (s *Service) LLM() llm.PromptLLM { return s.llm }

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

// SetLLMStream toggles SSE streaming on the adapter when supported.
func (s *Service) SetLLMStream(enabled bool) {
	if c, ok := s.llm.(interface{ SetStream(bool) }); ok {
		c.SetStream(enabled)
	}
}

// SetLLMMaxThinkingTokens forwards a reasoning-token cap to the adapter when
// supported.
func (s *Service) SetLLMMaxThinkingTokens(n int) {
	if c, ok := s.llm.(interface{ SetMaxThinkingTokens(int) }); ok {
		c.SetMaxThinkingTokens(n)
	}
}

// SetLLMTimeouts forwards per-call total/idle timeouts to the adapter when
// supported.
func (s *Service) SetLLMTimeouts(total, idle time.Duration) {
	if c, ok := s.llm.(interface {
		SetTimeouts(time.Duration, time.Duration)
	}); ok {
		c.SetTimeouts(total, idle)
	}
}

// Generate calls PromptLLM, parses and validates the plan, and stores it as
// revision 1 (draft) with initial component versions.
func (s *Service) Generate(ctx context.Context, projectID string, req llm.PromptRequest) (domain.VideoPromptPlan, error) {
	if s.llm == nil {
		return domain.VideoPromptPlan{}, llm.ErrNotConfigured
	}
	raw, err := s.llm.GenerateVideoPromptPlan(ctx, req)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	plan, err := parsePlan(raw)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	targetDuration := req.DurationSeconds
	if targetDuration < 2 || targetDuration > 45 {
		targetDuration = 15
	}
	refCount := 0
	for _, u := range req.ProductImages {
		if strings.TrimSpace(u) != "" {
			refCount++
		}
	}
	if strings.TrimSpace(req.CharacterImageURL) != "" {
		refCount++
	}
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
	normalizePlanVersion(&plan)
	if plan.SchemaVersion == domain.PromptPlanSchemaVersion {
		plan.TargetDurationSec = targetDuration
		plan.ReferenceCount = refCount
		SanitizePlan(&plan)
		if strings.TrimSpace(plan.Concept) == "" {
			plan.Concept = plan.Overview
		}
		if len(plan.Scenes) == 0 {
			plan.Scenes = scenesFromShots(plan.Shots, plan.Audio)
		}
		// The HappyWan videoPrompt is assembled deterministically by the
		// backend — never trust an LLM-written videoPrompt.
		plan.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(plan))
	} else if strings.TrimSpace(plan.VideoPrompt) == "" {
		plan.VideoPrompt = deriveVideoPrompt(plan)
	}
	if err := plan.Validate(); err != nil {
		return domain.VideoPromptPlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	components := make([]domain.PromptComponent, 0, len(componentContents(plan)))
	for kind, content := range componentContents(plan) {
		components = append(components, domain.PromptComponent{
			ID:        projectID + ":" + kind,
			ProjectID: projectID,
			Kind:      kind,
			Version:   1,
			Content:   content,
			UpdatedAt: plan.CreatedAt,
		})
	}
	if err := s.store.SavePlan(plan, components); err != nil {
		return domain.VideoPromptPlan{}, err
	}
	return plan, nil
}

// normalizePlanVersion infers the schema version when an LLM omits it:
// shots present → v2.0; legacy scenes only → v1.4; otherwise v2.0.
func normalizePlanVersion(plan *domain.VideoPromptPlan) {
	if plan.SchemaVersion == "" {
		if len(plan.Shots) == 0 && len(plan.Scenes) > 0 {
			plan.SchemaVersion = domain.LegacyPromptPlanSchemaVersion
		} else {
			plan.SchemaVersion = domain.PromptPlanSchemaVersion
		}
	}
}

// slimPlanJSON marshals a v2.0 plan without the assembled videoPrompt and
// legacy bloat so Refine sends only the fields the LLM may change. A
// dedicated struct keeps the omitted keys out of the JSON entirely.
func slimPlanJSON(p domain.VideoPromptPlan) (string, error) {
	raw, err := json.Marshal(struct {
		SchemaVersion     string                    `json:"schemaVersion"`
		Overview          string                    `json:"overview,omitempty"`
		VisualDirection   string                    `json:"visualDirection"`
		Character         string                    `json:"character"`
		ReferenceMappings []domain.ReferenceMapping `json:"referenceMappings,omitempty"`
		ObjectInventory   []string                  `json:"objectInventory,omitempty"`
		Shots             []domain.PromptShot       `json:"shots,omitempty"`
		TargetDurationSec int                       `json:"targetDurationSeconds,omitempty"`
	}{
		SchemaVersion:     p.SchemaVersion,
		Overview:          p.Overview,
		VisualDirection:   p.Visual,
		Character:         p.Character,
		ReferenceMappings: p.ReferenceMappings,
		ObjectInventory:   p.ObjectInventory,
		Shots:             p.Shots,
		TargetDurationSec: p.TargetDurationSec,
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// Refine creates a new draft revision from the latest plan and user feedback.
func (s *Service) Refine(ctx context.Context, projectID, feedback string) (domain.VideoPromptPlan, error) {
	return s.RefineWithMedia(ctx, projectID, feedback, nil, "")
}

// RefineWithMedia creates a new draft revision (including from an approved
// revision, keeping the approved revision immutable) and optionally sends an
// updated set of product/character reference images to multimodal Refine.
func (s *Service) RefineWithMedia(ctx context.Context, projectID, feedback string, productImages []string, characterImageURL string) (domain.VideoPromptPlan, error) {
	if s.llm == nil {
		return domain.VideoPromptPlan{}, llm.ErrNotConfigured
	}
	if strings.TrimSpace(feedback) == "" {
		return domain.VideoPromptPlan{}, ErrInvalidEdit
	}
	latest, err := s.Plan(projectID, 0)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	currentPlan := ""
	if latest.SchemaVersion == domain.PromptPlanSchemaVersion {
		currentPlan, err = slimPlanJSON(latest)
		if err != nil {
			return domain.VideoPromptPlan{}, err
		}
	} else {
		raw, marshalErr := json.Marshal(latest)
		if marshalErr != nil {
			return domain.VideoPromptPlan{}, marshalErr
		}
		currentPlan = string(raw)
	}

	raw, err := s.llm.GenerateVideoPromptPlan(ctx, llm.PromptRequest{
		Feedback:          feedback,
		CurrentPlan:       currentPlan,
		ProductImages:     productImages,
		CharacterImageURL: characterImageURL,
		IsRefine:          true,
		DurationSeconds:   latest.TargetDurationSec,
	})
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	next, err := parsePlan(raw)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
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
	normalizePlanVersion(&next)
	if next.SchemaVersion == domain.PromptPlanSchemaVersion {
		next.TargetDurationSec = latest.TargetDurationSec
		if len(productImages) > 0 || strings.TrimSpace(characterImageURL) != "" {
			refCount := 0
			for _, u := range productImages {
				if strings.TrimSpace(u) != "" {
					refCount++
				}
			}
			if strings.TrimSpace(characterImageURL) != "" {
				refCount++
			}
			next.ReferenceCount = refCount
		} else {
			next.ReferenceCount = latest.ReferenceCount
		}
		SanitizePlan(&next)
		if strings.TrimSpace(next.Concept) == "" {
			next.Concept = next.Overview
		}
		if len(next.Scenes) == 0 {
			next.Scenes = scenesFromShots(next.Shots, next.Audio)
		}
		next.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(next))
	} else if strings.TrimSpace(next.VideoPrompt) == "" {
		next.VideoPrompt = deriveVideoPrompt(next)
	}
	if err := next.Validate(); err != nil {
		return domain.VideoPromptPlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	components := make([]domain.PromptComponent, 0, len(componentContents(next)))
	for kind, content := range componentContents(next) {
		versions, err := s.store.ComponentHistory(projectID, kind)
		if err != nil {
			return domain.VideoPromptPlan{}, err
		}
		currentVersion := 1
		if len(versions) > 0 {
			currentVersion = versions[len(versions)-1].Version + 1
		}
		components = append(components, domain.PromptComponent{
			ID:        projectID + ":" + kind,
			ProjectID: projectID,
			Kind:      kind,
			Version:   currentVersion,
			Content:   content,
			UpdatedAt: next.CreatedAt,
		})
	}
	if err := s.store.SavePlan(next, components); err != nil {
		return domain.VideoPromptPlan{}, err
	}
	return next, nil
}

// Plan returns a specific revision (1-based). revision 0 returns the latest.
func (s *Service) Plan(projectID string, revision int) (domain.VideoPromptPlan, error) {
	return s.store.Plan(projectID, revision)
}

// EditComponent creates a new draft revision where only the targeted
// component changes. All other components keep their previous version and
// content. expectedVersion must match the current component version.
func (s *Service) EditComponent(projectID, kind, content string, expectedVersion int) (domain.VideoPromptPlan, domain.PromptComponent, error) {
	if !editableKinds[kind] {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrInvalidEdit
	}
	if strings.TrimSpace(content) == "" {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrInvalidEdit
	}
	latest, err := s.Plan(projectID, 0)
	if err != nil {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, err
	}
	versions, err := s.store.ComponentHistory(projectID, kind)
	if err != nil {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, err
	}
	if len(versions) == 0 {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrNotFound
	}
	current := versions[len(versions)-1]
	if expectedVersion != 0 && expectedVersion != current.Version {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrVersionConflict
	}

	next := latest
	next.Revision = latest.Revision + 1
	next.Status = "draft"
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
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: %v", ErrInvalidEdit, err)
	}
	component := domain.PromptComponent{
		ID:        current.ID,
		ProjectID: projectID,
		Kind:      kind,
		Version:   current.Version + 1,
		Content:   content,
		UpdatedAt: next.CreatedAt,
	}
	if err := s.store.SavePlan(next, []domain.PromptComponent{component}); err != nil {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, err
	}
	return next, component, nil
}

// Components returns the latest version of every component for a project.
func (s *Service) Components(projectID string) ([]domain.PromptComponent, error) {
	return s.store.Components(projectID)
}

// ComponentHistory returns all versions of one component.
func (s *Service) ComponentHistory(projectID, kind string) ([]domain.PromptComponent, error) {
	return s.store.ComponentHistory(projectID, kind)
}

// Approve marks the latest revision as approved. Approved revisions are
// immutable: further edits are rejected.
func (s *Service) Approve(projectID string) (domain.VideoPromptPlan, error) {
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
	refCount := plan.ReferenceCount
	if refCount <= 0 {
		refCount = len(plan.ReferenceMappings)
	}
	raw, err := checker.CheckPromptQA(ctx, llm.QACheckRequest{
		ProductTitle:    plan.ProductTitle,
		VideoPrompt:     plan.VideoPrompt,
		DurationSeconds: totalPlanSeconds(plan),
		ReferenceCount:  refCount,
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

func totalPlanSeconds(p domain.VideoPromptPlan) int {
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

func parsePlan(raw string) (domain.VideoPromptPlan, error) {
	trimmed := strings.TrimSpace(raw)
	// Tolerate markdown code fences around JSON.
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)
	var plan domain.VideoPromptPlan
	if err := json.Unmarshal([]byte(trimmed), &plan); err != nil {
		return domain.VideoPromptPlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}
	return plan, nil
}

func componentContents(p domain.VideoPromptPlan) map[string]string {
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

func deriveVideoPrompt(p domain.VideoPromptPlan) string {
	prompts := make([]string, 0, len(p.Scenes))
	for _, scene := range p.Scenes {
		if strings.TrimSpace(scene.R2VPrompt) != "" {
			prompts = append(prompts, scene.R2VPrompt)
		}
	}
	return strings.Join(prompts, "\n\n")
}
