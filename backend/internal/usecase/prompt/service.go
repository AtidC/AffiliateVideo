package prompt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/image"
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
	"voice_direction": true, "reference_mapping": true,
	"hook": true, "script": true, "audio": true, "cta": true,
	"video_prompt": true,
}

// Service owns creative plan revisions and per-component version history.
// Reads and writes are delegated to a Store: the default MemoryStore keeps
// the previous behavior; D1-backed stores persist across restarts (ADR-05).
type Service struct {
	llm              llm.PromptLLM
	socialLLM        llm.PromptLLM
	storyLLM         llm.PromptLLM
	compiler         llm.PromptCompiler
	qaLLM            llm.QAChecker
	imageGen         image.Generator
	store            Store
	qaMu                  sync.Mutex
	qaCache               map[string]domain.PromptQAReport // key: projectID + ":" + revision
	gridMu                sync.Mutex
	gridPollLast          map[string]time.Time
	gridPollLastByProject map[string]time.Time
	gridAsyncActive       map[string]bool
	gridPollInterval      time.Duration
	gridAsyncTimeout      time.Duration
	now                   func() time.Time
}

// SetCompilerLLM attaches a Stage 2 HappyWan English compiler. When set,
// Generate/Refine produce Stage 1 Thai storyboards (stage="storyboard") and
// Compile produces the compiled English HappyWan videoPrompt (stage="compiled").
func (s *Service) SetCompilerLLM(c llm.PromptCompiler) {
	s.compiler = c
}

// SetSocialLLM attaches a Tier 2 creative model used for Thai social/POV
// presets (pov-review, problem-compare, and legacy lifestyle-grwm/edutainment-tips).
// Falls back to s.llm when nil.
func (s *Service) SetSocialLLM(c llm.PromptLLM) {
	s.socialLLM = c
}

// SetStoryLLM attaches a Tier 3 creative model used for legacy emotion/humor
// presets (emotional-drama, relatable-comedy, dialogue_skit). Falls back to
// s.llm when nil.
func (s *Service) SetStoryLLM(c llm.PromptLLM) {
	s.storyLLM = c
}

// SetQALLM attaches a dedicated Layer 2 Visual QA Critic (e.g. GLM with video
// support). Falls back to s.llm.(llm.QAChecker) when nil.
func (s *Service) SetQALLM(q llm.QAChecker) {
	s.qaLLM = q
}

// SetImageGenerator attaches a Higgsfield Storyboard Shot Grid image generator.
// When set, Generate automatically submits one grid job after rev 1 is saved.
func (s *Service) SetImageGenerator(g image.Generator) {
	s.imageGen = g
}

// SetStoryboardGridTiming overrides poll throttle and async timeout (used in tests).
func (s *Service) SetStoryboardGridTiming(pollInterval, asyncTimeout time.Duration) {
	if pollInterval >= 0 {
		s.gridPollInterval = pollInterval
	}
	if asyncTimeout > 0 {
		s.gridAsyncTimeout = asyncTimeout
	}
}

func (s *Service) creativeClientFor(presetID, archetype string) llm.PromptLLM {
	switch domain.ResolveModelTier(presetID, archetype) {
	case 3:
		if s.storyLLM != nil {
			return s.storyLLM
		}
	case 2:
		if s.socialLLM != nil {
			return s.socialLLM
		}
	}
	return s.llm
}

func NewService(client llm.PromptLLM) *Service {
	return NewServiceWithStore(client, NewMemoryStore())
}

func NewServiceWithStore(client llm.PromptLLM, store Store) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	return &Service{
		llm:                   client,
		store:                 store,
		qaCache:               map[string]domain.PromptQAReport{},
		gridPollLast:          map[string]time.Time{},
		gridPollLastByProject: map[string]time.Time{},
		gridAsyncActive:       map[string]bool{},
		gridPollInterval:      3 * time.Second,
		gridAsyncTimeout:      120 * time.Second,
		now:                   time.Now,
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

func videoRefsToSpecs(refs []domain.VideoReference) []llm.VideoRefSpec {
	if len(refs) == 0 {
		return nil
	}
	specs := make([]llm.VideoRefSpec, 0, len(refs))
	for _, r := range refs {
		specs = append(specs, llm.VideoRefSpec{
			URL:        strings.TrimSpace(r.URL),
			StartSec:   r.StartSec,
			EndSec:     r.EndSec,
			Purpose:    strings.TrimSpace(r.Purpose),
			Note:       strings.TrimSpace(r.Note),
			TimingHint: strings.TrimSpace(r.TimingHint),
		})
	}
	return specs
}

func videoSpecsToRefs(specs []llm.VideoRefSpec) []domain.VideoReference {
	if len(specs) == 0 {
		return nil
	}
	refs := make([]domain.VideoReference, 0, len(specs))
	for _, s := range specs {
		refs = append(refs, domain.VideoReference{
			URL:        strings.TrimSpace(s.URL),
			StartSec:   s.StartSec,
			EndSec:     s.EndSec,
			Purpose:    strings.TrimSpace(s.Purpose),
			Note:       strings.TrimSpace(s.Note),
			TimingHint: strings.TrimSpace(s.TimingHint),
		})
	}
	return refs
}

func firstCastImageURL(cast []domain.CastMemberSpec) string {
	for _, c := range cast {
		if strings.ToLower(strings.TrimSpace(c.VisualSource)) == domain.VisualSourceOffscreen {
			continue
		}
		if u := strings.TrimSpace(c.ImageURL); u != "" {
			return u
		}
	}
	return ""
}

// Generate calls the tier-appropriate PromptLLM (Tier 3 storyLLM, Tier 2
// socialLLM, or Tier 1/fallback s.llm), parses and validates the plan, and
// stores it as revision 1 (draft).
func (s *Service) Generate(ctx context.Context, projectID string, req llm.PromptRequest) (domain.VideoPromptPlan, error) {
	archetype := domain.ResolveArchetype(req.PresetID, req.Archetype)
	useCast := domain.HasCastOrClipAudio(req.Cast, req.ClipAudio)
	voiceMode := domain.NormalizeVoiceMode(req.VoiceMode)
	if useCast {
		voiceMode = domain.DeriveVoiceModeFromCast(req.Cast, req.ClipAudio)
		if strings.TrimSpace(req.CharacterImageURL) == "" {
			req.CharacterImageURL = firstCastImageURL(req.Cast)
		}
	}
	req.Archetype = archetype
	req.VoiceMode = voiceMode

	writer := s.creativeClientFor(req.PresetID, archetype)
	if writer == nil {
		return domain.VideoPromptPlan{}, llm.ErrNotConfigured
	}
	raw, err := writer.GenerateVideoPromptPlan(ctx, req)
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
	if useCast {
		if castImgCount := domain.CountCastImageRefs(req.Cast); castImgCount > 0 {
			refCount += castImgCount
		} else if strings.TrimSpace(req.CharacterImageURL) != "" {
			refCount++
		}
	} else if strings.TrimSpace(req.CharacterImageURL) != "" {
		refCount++
	}
	if strings.TrimSpace(req.SceneImageURL) != "" {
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
		plan.VoiceMode = voiceMode
		plan.PresetID = strings.TrimSpace(req.PresetID)
		plan.Archetype = archetype
		plan.Cast = req.Cast
		plan.ClipAudio = req.ClipAudio
		plan.ProductImageEdits = append([]string(nil), req.ProductImageEdits...)
		plan.SceneImageURL = strings.TrimSpace(req.SceneImageURL)
		plan.SceneDescription = strings.TrimSpace(req.SceneDescription)
		if domain.IsNoSpeech(req.ClipAudio) || (!useCast && voiceMode == domain.VoiceModeNone) {
			plan.VoiceAudioURL = ""
			plan.SecondaryVoiceAudioURL = ""
		} else {
			plan.VoiceAudioURL = strings.TrimSpace(req.VoiceAudioURL)
			plan.SecondaryVoiceAudioURL = strings.TrimSpace(req.SecondaryVoiceAudioURL)
		}
		plan.VideoReferences = videoSpecsToRefs(req.VideoRefs)
		if s.compiler != nil {
			plan.Stage = domain.PromptStageStoryboard
		}
		SanitizePlan(&plan)
		EnforceCastTraitMappings(&plan)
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
	var gridReq image.GridRequest
	launchGrid := false
	if s.imageGen != nil && len(plan.Shots) > 0 {
		gridReq = BuildStoryboardGridRequest(plan, req.ProductImages, req.CharacterImageURL)
		if len(gridReq.ImageURLs) > 0 {
			plan.StoryboardGridStatus = domain.StoryboardGridGenerating
			plan.StoryboardGridModel = s.imageGen.ModelName()
			plan.StoryboardGridError = ""
			launchGrid = true
		}
	}
	if err := s.store.SavePlan(plan, components); err != nil {
		return domain.VideoPromptPlan{}, err
	}
	// Auto-trigger Storyboard Shot Grid ONCE on initial rev 1 generation
	// without blocking the HTTP response on Higgsfield Submit.
	if launchGrid {
		s.gridMu.Lock()
		if s.gridAsyncActive == nil {
			s.gridAsyncActive = map[string]bool{}
		}
		s.gridAsyncActive[projectID] = true
		s.gridMu.Unlock()
		go s.submitAndPollStoryboardGridAsync(projectID, gridReq)
	}
	return plan, nil
}

// SyncStoryboardGrid polls the image generator (throttled) when the latest
// plan has an in-flight Storyboard Shot Grid job, updating only the grid
// fields on the latest revision so concurrent edits remain intact.
// When the background submit/poll goroutine is already active for this project,
// SyncStoryboardGrid skips polling Higgsfield to avoid double-polling.
func (s *Service) SyncStoryboardGrid(ctx context.Context, projectID string) (domain.VideoPromptPlan, error) {
	s.gridMu.Lock()
	active := s.gridAsyncActive[projectID]
	s.gridMu.Unlock()
	if active {
		return s.Plan(projectID, 0)
	}
	plan, err := s.Plan(projectID, 0)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	if s.imageGen == nil || plan.StoryboardGridStatus != domain.StoryboardGridGenerating || strings.TrimSpace(plan.StoryboardGridJobID) == "" {
		return plan, nil
	}
	jobID := strings.TrimSpace(plan.StoryboardGridJobID)
	s.gridMu.Lock()
	if s.gridPollLast == nil {
		s.gridPollLast = map[string]time.Time{}
	}
	if s.gridPollLastByProject == nil {
		s.gridPollLastByProject = map[string]time.Time{}
	}
	now := s.now()
	lastJob := s.gridPollLast[jobID]
	lastProj := s.gridPollLastByProject[projectID]
	if s.gridPollInterval > 0 && ((!lastJob.IsZero() && now.Sub(lastJob) < s.gridPollInterval) || (!lastProj.IsZero() && now.Sub(lastProj) < s.gridPollInterval)) {
		s.gridMu.Unlock()
		return plan, nil
	}
	s.gridPollLast[jobID] = now
	s.gridPollLastByProject[projectID] = now
	s.gridMu.Unlock()

	updated, pollErr := s.pollStoryboardGridOnce(ctx, projectID, jobID)
	if pollErr != nil {
		return plan, nil
	}
	return updated, nil
}

func (s *Service) pollStoryboardGridOnce(ctx context.Context, projectID, jobID string) (domain.VideoPromptPlan, error) {
	pollCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	job, pollErr := s.imageGen.Poll(pollCtx, jobID)
	cancel()
	if pollErr != nil || job == nil {
		if pollErr != nil {
			return domain.VideoPromptPlan{}, pollErr
		}
		return s.Plan(projectID, 0)
	}
	switch job.Status {
	case "succeeded":
		if strings.TrimSpace(job.OutputURL) != "" {
			return s.applyStoryboardGridOutcome(projectID, jobID, domain.StoryboardGridReady, strings.TrimSpace(job.OutputURL), "")
		}
		return s.applyStoryboardGridOutcome(projectID, jobID, domain.StoryboardGridFailed, "", "completed response missing image url")
	case "failed":
		msg := strings.TrimSpace(job.ErrorMessage)
		if msg == "" {
			msg = "สร้างภาพ Storyboard Grid ไม่สำเร็จ"
		}
		return s.applyStoryboardGridOutcome(projectID, jobID, domain.StoryboardGridFailed, "", msg)
	default:
		return s.Plan(projectID, 0)
	}
}

func (s *Service) applyStoryboardGridOutcome(projectID, jobID, status, url, errMsg string) (domain.VideoPromptPlan, error) {
	s.gridMu.Lock()
	defer s.gridMu.Unlock()
	latest, err := s.store.Plan(projectID, 0)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	jobMatches := strings.TrimSpace(latest.StoryboardGridJobID) == jobID
	// A revision created while the async Submit was still in flight (e.g. the
	// user edited a shot or refined during the 1–3s submit window) carries
	// generating status with an empty job ID — it must still receive the
	// outcome so it never stays stuck in "generating".
	adoptedEmptyJob := latest.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(latest.StoryboardGridJobID) == ""
	if !jobMatches && !adoptedEmptyJob {
		return latest, nil
	}
	if adoptedEmptyJob {
		latest.StoryboardGridJobID = jobID
	}
	if latest.StoryboardGridStatus == domain.StoryboardGridReady && status != domain.StoryboardGridReady {
		return latest, nil
	}
	latest.StoryboardGridStatus = status
	if status == domain.StoryboardGridReady {
		latest.StoryboardGridURL = url
		latest.StoryboardGridError = ""
	} else {
		latest.StoryboardGridError = errMsg
	}
	if err := s.store.SavePlan(latest, nil); err != nil {
		return domain.VideoPromptPlan{}, err
	}
	return latest, nil
}

func (s *Service) submitAndPollStoryboardGridAsync(projectID string, gridReq image.GridRequest) {
	defer func() {
		s.gridMu.Lock()
		delete(s.gridAsyncActive, projectID)
		s.gridMu.Unlock()
	}()

	submitCtx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	job, submitErr := s.imageGen.Submit(submitCtx, gridReq)
	cancel()

	if submitErr != nil || job == nil || strings.TrimSpace(job.ProviderJobID) == "" {
		errMsg := "สร้างภาพ Storyboard Grid ไม่สำเร็จ"
		if submitErr != nil {
			errMsg = submitErr.Error()
		}
		s.gridMu.Lock()
		latest, err := s.store.Plan(projectID, 0)
		if err == nil && latest.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(latest.StoryboardGridJobID) == "" {
			latest.StoryboardGridStatus = domain.StoryboardGridFailed
			latest.StoryboardGridError = errMsg
			_ = s.store.SavePlan(latest, nil)
		}
		s.gridMu.Unlock()
		return
	}

	jobID := strings.TrimSpace(job.ProviderJobID)
	s.gridMu.Lock()
	latest, err := s.store.Plan(projectID, 0)
	if err == nil && latest.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(latest.StoryboardGridJobID) == "" {
		latest.StoryboardGridJobID = jobID
		latest.StoryboardGridError = ""
		saveErr := s.store.SavePlan(latest, nil)
		s.gridMu.Unlock()
		if saveErr != nil {
			return
		}
	} else {
		s.gridMu.Unlock()
		if err != nil {
			return
		}
	}

	s.pollStoryboardGridLoop(projectID, jobID)
}

func (s *Service) pollStoryboardGridLoop(projectID, jobID string) {
	timeout := s.gridAsyncTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	interval := s.gridPollInterval
	if interval <= 0 {
		interval = 20 * time.Millisecond
	}
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for time.Now().Before(deadline) {
		<-ticker.C
		plan, err := s.pollStoryboardGridOnce(context.Background(), projectID, jobID)
		if err != nil {
			// Check whether plan still belongs to this job on transient poll error.
			continue
		}
		if strings.TrimSpace(plan.StoryboardGridJobID) != jobID || plan.StoryboardGridStatus != domain.StoryboardGridGenerating {
			return
		}
	}
	_, _ = s.applyStoryboardGridOutcome(projectID, jobID, domain.StoryboardGridFailed, "", "สร้างภาพ Storyboard Grid ใช้เวลานานเกินกำหนด")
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
		SchemaVersion        string                      `json:"schemaVersion"`
		PresetID             string                      `json:"presetId,omitempty"`
		Archetype            string                      `json:"archetype,omitempty"`
		Overview             string                      `json:"overview,omitempty"`
		VisualDirection      string                      `json:"visualDirection"`
		Character            string                      `json:"character"`
		Characters           []domain.CharacterVoiceSpec `json:"characters,omitempty"`
		VoiceDirection       string                      `json:"voiceDirection,omitempty"`
		PerformanceDirection string                      `json:"performanceDirection,omitempty"`
		SoundPolicy          string                      `json:"soundPolicy,omitempty"`
		CameraGrammar        string                      `json:"cameraGrammar,omitempty"`
		Ending               string                      `json:"ending,omitempty"`
		Cast                 []domain.CastMemberSpec     `json:"cast,omitempty"`
		ClipAudio            *domain.ClipAudioSpec       `json:"clipAudio,omitempty"`
		ReferenceMappings    []domain.ReferenceMapping   `json:"referenceMappings,omitempty"`
		ObjectInventory      []string                    `json:"objectInventory,omitempty"`
		Shots                []domain.PromptShot         `json:"shots,omitempty"`
		TargetDurationSec    int                         `json:"targetDurationSeconds,omitempty"`
	}{
		SchemaVersion:        p.SchemaVersion,
		PresetID:             p.PresetID,
		Archetype:            p.Archetype,
		Overview:             p.Overview,
		VisualDirection:      p.Visual,
		Character:            p.Character,
		Characters:           p.Characters,
		VoiceDirection:       p.VoiceDirection,
		PerformanceDirection: p.PerformanceDirection,
		SoundPolicy:          p.SoundPolicy,
		CameraGrammar:        p.CameraGrammar,
		Ending:               p.Ending,
		Cast:                 p.Cast,
		ClipAudio:            p.ClipAudio,
		ReferenceMappings:    p.ReferenceMappings,
		ObjectInventory:      p.ObjectInventory,
		Shots:                p.Shots,
		TargetDurationSec:    p.TargetDurationSec,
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
	return s.RefineWithOptions(ctx, projectID, feedback, productImages, characterImageURL, nil)
}

// RefineWithOptions extends RefineWithMedia with an optional voiceAudioURL
// pointer (nil = preserve existing, pointer to "" = clear, non-empty = replace).
func (s *Service) RefineWithOptions(ctx context.Context, projectID, feedback string, productImages []string, characterImageURL string, voiceAudioURL *string, videoRefs ...[]domain.VideoReference) (domain.VideoPromptPlan, error) {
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
	resolvedVoiceURL := latest.VoiceAudioURL
	if voiceAudioURL != nil {
		resolvedVoiceURL = strings.TrimSpace(*voiceAudioURL)
	}
	resolvedVoiceMode := domain.NormalizeVoiceMode(latest.VoiceMode)
	if domain.HasCastOrClipAudio(latest.Cast, latest.ClipAudio) {
		resolvedVoiceMode = domain.DeriveVoiceModeFromCast(latest.Cast, latest.ClipAudio)
	}
	resolvedArchetype := domain.ResolveArchetype(latest.PresetID, latest.Archetype)
	resolvedVideoRefs := latest.VideoReferences
	if len(videoRefs) > 0 {
		resolvedVideoRefs = videoRefs[0]
	}

	writer := s.creativeClientFor(latest.PresetID, resolvedArchetype)
	if writer == nil {
		return domain.VideoPromptPlan{}, llm.ErrNotConfigured
	}
	raw, err := writer.GenerateVideoPromptPlan(ctx, llm.PromptRequest{
		Feedback:               feedback,
		CurrentPlan:            currentPlan,
		ProductImages:          productImages,
		CharacterImageURL:      characterImageURL,
		SceneImageURL:          latest.SceneImageURL,
		SceneDescription:       latest.SceneDescription,
		VoiceAudioURL:          resolvedVoiceURL,
		SecondaryVoiceAudioURL: latest.SecondaryVoiceAudioURL,
		VoiceMode:              resolvedVoiceMode,
		Cast:                   latest.Cast,
		ClipAudio:              latest.ClipAudio,
		ProductImageEdits:      latest.ProductImageEdits,
		PresetID:               latest.PresetID,
		Archetype:              resolvedArchetype,
		VideoRefs:              videoRefsToSpecs(resolvedVideoRefs),
		IsRefine:               true,
		DurationSeconds:        latest.TargetDurationSec,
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
	next.VoiceAudioURL = resolvedVoiceURL
	next.SecondaryVoiceAudioURL = latest.SecondaryVoiceAudioURL
	next.VoiceMode = resolvedVoiceMode
	next.Cast = latest.Cast
	next.ClipAudio = latest.ClipAudio
	next.ProductImageEdits = append([]string(nil), latest.ProductImageEdits...)
	next.SceneImageURL = latest.SceneImageURL
	next.SceneDescription = latest.SceneDescription
	next.PresetID = latest.PresetID
	next.Archetype = resolvedArchetype
	next.VideoReferences = resolvedVideoRefs
	// Preserve initial Storyboard Shot Grid fields across Refine — never re-generate on edits/refines.
	next.StoryboardGridURL = latest.StoryboardGridURL
	next.StoryboardGridStatus = latest.StoryboardGridStatus
	next.StoryboardGridJobID = latest.StoryboardGridJobID
	next.StoryboardGridModel = latest.StoryboardGridModel
	next.StoryboardGridError = latest.StoryboardGridError
	next.CompiledWithStoryboardGrid = false
	if len(next.Characters) == 0 {
		next.Characters = latest.Characters
	}
	if strings.TrimSpace(next.VoiceDirection) == "" {
		next.VoiceDirection = latest.VoiceDirection
	}
	if strings.TrimSpace(next.PerformanceDirection) == "" {
		next.PerformanceDirection = latest.PerformanceDirection
	}
	if strings.TrimSpace(next.SoundPolicy) == "" {
		next.SoundPolicy = latest.SoundPolicy
	}
	if strings.TrimSpace(next.CameraGrammar) == "" {
		next.CameraGrammar = latest.CameraGrammar
	}
	if strings.TrimSpace(next.Ending) == "" {
		next.Ending = latest.Ending
	}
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
			if strings.TrimSpace(next.SceneImageURL) != "" {
				refCount++
			}
			next.ReferenceCount = refCount
		} else {
			next.ReferenceCount = latest.ReferenceCount
		}
		if s.compiler != nil {
			next.Stage = domain.PromptStageStoryboard
		}
		// Preserve user-edited reference mappings across Refine: the lean
		// Stage 1 schema omits referenceMappings, so when the LLM returned
		// none and the reference images did not change, carry the latest
		// revision's Retain/Ignore edits (UI v2 "จัดการ ›") forward instead
		// of letting the sanitizer regenerate defaults over them.
		if len(next.ReferenceMappings) == 0 && len(productImages) == 0 && strings.TrimSpace(characterImageURL) == "" && len(latest.ReferenceMappings) > 0 {
			next.ReferenceMappings = make([]domain.ReferenceMapping, len(latest.ReferenceMappings))
			copy(next.ReferenceMappings, latest.ReferenceMappings)
		}
		SanitizePlan(&next)
		EnforceCastTraitMappings(&next)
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

// Compile runs Stage 2 (HappyWan English Cinematographer & Physics Compiler)
// on a Stage 1 Thai storyboard revision, preserving all Thai storyboard fields
// while writing the compiled English videoPrompt and setting stage="compiled".
// It is a no-op when no compiler is configured or the revision is already compiled.
func (s *Service) Compile(
	ctx context.Context,
	projectID string,
	revision int,
	productImages []string,
	characterImageURL string,
	voiceAudioURL ...string,
) (domain.VideoPromptPlan, error) {
	plan, err := s.Plan(projectID, revision)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	resolvedVoiceURL := strings.TrimSpace(plan.VoiceAudioURL)
	resolvedSecondaryVoiceURL := strings.TrimSpace(plan.SecondaryVoiceAudioURL)
	voiceChanged := false
	if domain.IsNoSpeech(plan.ClipAudio) {
		resolvedVoiceURL = ""
		resolvedSecondaryVoiceURL = ""
	} else {
		if len(voiceAudioURL) > 0 {
			nextVoice := strings.TrimSpace(voiceAudioURL[0])
			if nextVoice != resolvedVoiceURL {
				voiceChanged = true
			}
			resolvedVoiceURL = nextVoice
		}
		if len(voiceAudioURL) > 1 {
			nextSecondary := strings.TrimSpace(voiceAudioURL[1])
			if nextSecondary != resolvedSecondaryVoiceURL {
				voiceChanged = true
			}
			resolvedSecondaryVoiceURL = nextSecondary
		}
	}
	gridURL := strings.TrimSpace(plan.StoryboardGridURL)
	useGrid := gridURL != ""
	gridMismatch := useGrid != plan.CompiledWithStoryboardGrid
	if s.compiler == nil || (plan.Stage != domain.PromptStageStoryboard && !voiceChanged && !gridMismatch) {
		return plan, nil
	}
	sbJSON, err := slimPlanJSON(plan)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	compileProdImgs := productImages
	compileCharImg := characterImageURL
	compileSceneImg := plan.SceneImageURL
	compileSceneDesc := plan.SceneDescription
	gridPanels := 0
	if useGrid {
		compileProdImgs = []string{gridURL}
		compileCharImg = ""
		compileSceneImg = ""
		compileSceneDesc = ""
		gridPanels = len(plan.Shots)
	}
	raw, err := s.compiler.CompileHappyWanPrompt(ctx, llm.CompileRequest{
		ProductTitle:           plan.ProductTitle,
		StoryboardJSON:         sbJSON,
		ProductImages:          compileProdImgs,
		CharacterImageURL:      compileCharImg,
		VoiceAudioURL:          resolvedVoiceURL,
		SecondaryVoiceAudioURL: resolvedSecondaryVoiceURL,
		VoiceMode:              plan.VoiceMode,
		Cast:                   plan.Cast,
		ClipAudio:              plan.ClipAudio,
		ProductImageEdits:      plan.ProductImageEdits,
		PresetID:               plan.PresetID,
		Archetype:              plan.Archetype,
		VideoRefs:              videoRefsToSpecs(plan.VideoReferences),
		DurationSeconds:        plan.TargetDurationSec,
		SceneImageURL:          compileSceneImg,
		SceneDescription:       compileSceneDesc,
		StoryboardGridURL:      gridURL,
		StoryboardGridPanels:   gridPanels,
	})
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	compiled, err := parsePlan(raw)
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	compiled.SchemaVersion = domain.PromptPlanSchemaVersion
	compiled.ProjectID = projectID
	compiled.TargetDurationSec = plan.TargetDurationSec
	compiled.VoiceAudioURL = resolvedVoiceURL
	compiled.SecondaryVoiceAudioURL = resolvedSecondaryVoiceURL
	compiled.Cast = plan.Cast
	compiled.ClipAudio = plan.ClipAudio
	compiled.ProductImageEdits = append([]string(nil), plan.ProductImageEdits...)
	compiled.SceneImageURL = plan.SceneImageURL
	compiled.SceneDescription = plan.SceneDescription
	compiled.VoiceMode = plan.VoiceMode
	if domain.HasCastOrClipAudio(plan.Cast, plan.ClipAudio) {
		compiled.VoiceMode = domain.DeriveVoiceModeFromCast(plan.Cast, plan.ClipAudio)
	}
	compiled.PresetID = plan.PresetID
	compiled.Archetype = plan.Archetype
	compiled.VideoReferences = plan.VideoReferences
	if len(compiled.Characters) == 0 {
		compiled.Characters = plan.Characters
	}
	if strings.TrimSpace(compiled.VoiceDirection) == "" {
		compiled.VoiceDirection = plan.VoiceDirection
	}
	if strings.TrimSpace(compiled.PerformanceDirection) == "" {
		compiled.PerformanceDirection = plan.PerformanceDirection
	}
	if strings.TrimSpace(compiled.SoundPolicy) == "" {
		compiled.SoundPolicy = plan.SoundPolicy
	}
	if strings.TrimSpace(compiled.CameraGrammar) == "" {
		compiled.CameraGrammar = plan.CameraGrammar
	}
	if strings.TrimSpace(compiled.Ending) == "" {
		compiled.Ending = plan.Ending
	}
	refCount := 0
	if useGrid {
		refCount = 1
	} else {
		for _, u := range productImages {
			if strings.TrimSpace(u) != "" {
				refCount++
			}
		}
		if domain.HasCastOrClipAudio(plan.Cast, plan.ClipAudio) {
			if castImgCount := domain.CountCastImageRefs(plan.Cast); castImgCount > 0 {
				refCount += castImgCount
			} else if strings.TrimSpace(characterImageURL) != "" {
				refCount++
			}
		} else if strings.TrimSpace(characterImageURL) != "" {
			refCount++
		}
		if strings.TrimSpace(plan.SceneImageURL) != "" {
			refCount++
		}
	}
	if refCount > 0 {
		compiled.ReferenceCount = refCount
	} else {
		compiled.ReferenceCount = plan.ReferenceCount
	}
	// Preserve the user's approved Thai dialogue lines verbatim. For
	// multi-speaker lines with speaker tags, keep the compiler's English
	// bracketed tags when every Thai spoken chunk matches verbatim.
	// For beats[], match line beats sequentially per shot so Thai dialogue stays
	// 100% verbatim even if the Stage 2 compiler merges or splits direction beats.
	if len(compiled.Shots) == len(plan.Shots) {
		for i := range compiled.Shots {
			if strings.TrimSpace(plan.Shots[i].Dialogue) != "" {
				compiled.Shots[i].Dialogue = preserveThaiDialogue(plan.Shots[i].Dialogue, compiled.Shots[i].Dialogue)
			}
			origLineTexts := make([]string, 0, len(plan.Shots[i].Beats))
			for _, b := range plan.Shots[i].Beats {
				if strings.EqualFold(strings.TrimSpace(b.Type), domain.BeatTypeLine) && strings.TrimSpace(b.Text) != "" {
					origLineTexts = append(origLineTexts, b.Text)
				}
			}
			lineIdx := 0
			for j := range compiled.Shots[i].Beats {
				if strings.EqualFold(strings.TrimSpace(compiled.Shots[i].Beats[j].Type), domain.BeatTypeLine) {
					if lineIdx < len(origLineTexts) {
						compiled.Shots[i].Beats[j].Text = origLineTexts[lineIdx]
						lineIdx++
					}
				}
			}
		}
	}
	compiled.Stage = domain.PromptStageCompiled
	SanitizePlan(&compiled)
	if useGrid {
		compiled.StoryboardGridURL = gridURL
		compiled.CompiledWithStoryboardGrid = true
		enforceStoryboardGridMapping(&compiled)
	} else {
		EnforceCastTraitMappings(&compiled)
	}
	englishPrompt := ClampVideoPromptLength(AssembleHappyWanPrompt(compiled))
	if strings.TrimSpace(englishPrompt) == "" {
		return domain.VideoPromptPlan{}, fmt.Errorf("%w: empty compiled prompt", llm.ErrInvalidOutput)
	}
	// Keep all Thai storyboard fields intact; only videoPrompt, voiceAudioUrls, grid flag & stage change.
	plan.VideoPrompt = englishPrompt
	plan.VoiceAudioURL = resolvedVoiceURL
	plan.SecondaryVoiceAudioURL = resolvedSecondaryVoiceURL
	plan.Stage = domain.PromptStageCompiled
	plan.CompiledWithStoryboardGrid = useGrid
	if refCount > 0 {
		plan.ReferenceCount = refCount
	}
	if err := plan.Validate(); err != nil {
		return domain.VideoPromptPlan{}, fmt.Errorf("%w: %v", llm.ErrInvalidOutput, err)
	}

	versions, err := s.store.ComponentHistory(projectID, "video_prompt")
	if err != nil {
		return domain.VideoPromptPlan{}, err
	}
	nextVer := 1
	if len(versions) > 0 {
		nextVer = versions[len(versions)-1].Version + 1
	}
	vpComp := domain.PromptComponent{
		ID:        projectID + ":video_prompt",
		ProjectID: projectID,
		Kind:      "video_prompt",
		Version:   nextVer,
		Content:   plan.VideoPrompt,
		UpdatedAt: s.now().UTC(),
	}
	if err := s.store.SavePlan(plan, []domain.PromptComponent{vpComp}); err != nil {
		return domain.VideoPromptPlan{}, err
	}
	return plan, nil
}

// Plan returns a specific revision (1-based). revision 0 returns the latest.
func (s *Service) Plan(projectID string, revision int) (domain.VideoPromptPlan, error) {
	return s.store.Plan(projectID, revision)
}

type shotPatch struct {
	Beats    *[]domain.ShotBeat `json:"beats"`
	Action   *string            `json:"action"`
	Camera   *string            `json:"camera"`
	Dialogue *string            `json:"dialogue"`
}

type refMappingPatch struct {
	Code   string  `json:"code"`
	Role   *string `json:"role,omitempty"`
	Retain *string `json:"retain,omitempty"`
	Ignore *string `json:"ignore,omitempty"`
}

// EditComponent creates a new draft revision where only the targeted
// component changes. Supports "shot-N" JSON patches to edit a single Thai
// storyboard shot cleanly without clobbering other shots, and
// "reference_mapping" JSON patches to update one @Image/@Video/@Audio entry.
func (s *Service) EditComponent(projectID, kind, content string, expectedVersion int) (domain.VideoPromptPlan, domain.PromptComponent, error) {
	isShot := strings.HasPrefix(kind, "shot-")
	isRefMapping := kind == "reference_mapping"
	if !editableKinds[kind] && !isShot {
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
	if err != nil && ((!isShot && !isRefMapping) || !errors.Is(err, ErrNotFound)) {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, err
	}
	if !isShot && !isRefMapping && len(versions) == 0 {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrNotFound
	}
	currentID := projectID + ":" + kind
	currentVer := 0
	if len(versions) > 0 {
		current := versions[len(versions)-1]
		currentID = current.ID
		currentVer = current.Version
		if expectedVersion != 0 && expectedVersion != current.Version {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrVersionConflict
		}
	}

	next := latest
	next.Revision = latest.Revision + 1
	next.Status = "draft"
	next.CreatedAt = s.now().UTC()
	if isShot {
		shotIdx, parseErr := strconv.Atoi(strings.TrimPrefix(kind, "shot-"))
		if parseErr != nil || shotIdx < 1 {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrInvalidEdit
		}
		var patch shotPatch
		if err := json.Unmarshal([]byte(content), &patch); err != nil {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: invalid shot patch json", ErrInvalidEdit)
		}
		shotsCopy := make([]domain.PromptShot, len(latest.Shots))
		copy(shotsCopy, latest.Shots)
		found := false
		for i := range shotsCopy {
			if shotsCopy[i].Index != shotIdx {
				continue
			}
			found = true
			if patch.Beats != nil {
				normalized := make([]domain.ShotBeat, 0, len(*patch.Beats))
				for _, rawBeat := range *patch.Beats {
					bt := strings.ToLower(strings.TrimSpace(rawBeat.Type))
					txt := strings.TrimSpace(rawBeat.Text)
					mode := strings.ToLower(strings.TrimSpace(rawBeat.Mode))
					speaker := strings.TrimSpace(rawBeat.Speaker)
					delivery := strings.TrimSpace(rawBeat.Delivery)
					switch bt {
					case domain.BeatTypeDirection:
					case domain.BeatTypeAction:
						bt = domain.BeatTypeDirection
					case domain.BeatTypeSFX:
						bt = domain.BeatTypeDirection
						if txt != "" && !(strings.HasPrefix(txt, "{") && strings.HasSuffix(txt, "}")) {
							txt = "{" + txt + "}"
						}
					case domain.BeatTypeLine:
					default:
						return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: invalid beat type %q", ErrInvalidEdit, rawBeat.Type)
					}
					if txt == "" {
						return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: beat text is required", ErrInvalidEdit)
					}
					if mode != "" {
						switch mode {
						case domain.BeatModeSynced, domain.BeatModeOffscreen, domain.BeatModeVO, domain.BeatModeInnerMonologue:
						default:
							return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: invalid beat mode %q", ErrInvalidEdit, rawBeat.Mode)
						}
					}
					normalized = append(normalized, domain.ShotBeat{
						Type:     bt,
						Speaker:  speaker,
						Delivery: delivery,
						Mode:     mode,
						Text:     txt,
					})
				}
				if len(normalized) == 0 {
					return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: at least one beat is required", ErrInvalidEdit)
				}
				shotsCopy[i].Beats = normalized
				shotsCopy[i].Action = ""
				shotsCopy[i].Camera = ""
				shotsCopy[i].Dialogue = ""
				shotsCopy[i].Audio = ""
			} else {
				if patch.Action != nil && strings.TrimSpace(*patch.Action) != "" {
					shotsCopy[i].Action = strings.TrimSpace(*patch.Action)
				}
				if patch.Camera != nil && strings.TrimSpace(*patch.Camera) != "" {
					shotsCopy[i].Camera = strings.TrimSpace(*patch.Camera)
				}
				if patch.Dialogue != nil {
					shotsCopy[i].Dialogue = strings.TrimSpace(*patch.Dialogue)
					// Clear stale line beats when user manually edits shot dialogue
					// so the assembled screenplay never contradicts the edited line.
					if len(shotsCopy[i].Beats) > 0 {
						kept := make([]domain.ShotBeat, 0, len(shotsCopy[i].Beats))
						for _, b := range shotsCopy[i].Beats {
							if strings.EqualFold(strings.TrimSpace(b.Type), domain.BeatTypeLine) {
								continue
							}
							kept = append(kept, b)
						}
						shotsCopy[i].Beats = kept
					}
				}
			}
			break
		}
		if !found {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, ErrNotFound
		}
		next.Shots = shotsCopy
		SanitizePlan(&next)
		next.Scenes = scenesFromShots(next.Shots, next.Audio)
		if s.compiler != nil {
			next.Stage = domain.PromptStageStoryboard
			next.CompiledWithStoryboardGrid = false
		}
		next.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(next))
	} else if isRefMapping {
		var patch refMappingPatch
		if err := json.Unmarshal([]byte(content), &patch); err != nil {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: invalid reference_mapping patch json", ErrInvalidEdit)
		}
		code := strings.TrimSpace(patch.Code)
		if code == "" {
			return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: reference_mapping code is required", ErrInvalidEdit)
		}
		mappingsCopy := make([]domain.ReferenceMapping, len(latest.ReferenceMappings))
		copy(mappingsCopy, latest.ReferenceMappings)
		found := false
		for i := range mappingsCopy {
			if strings.EqualFold(strings.TrimSpace(mappingsCopy[i].Code), code) {
				found = true
				if patch.Role != nil {
					mappingsCopy[i].Role = strings.TrimSpace(*patch.Role)
				}
				if patch.Retain != nil {
					mappingsCopy[i].Retain = strings.TrimSpace(*patch.Retain)
				}
				if patch.Ignore != nil {
					mappingsCopy[i].Ignore = strings.TrimSpace(*patch.Ignore)
				}
				break
			}
		}
		if !found {
			entry := domain.ReferenceMapping{Code: code}
			if patch.Role != nil {
				entry.Role = strings.TrimSpace(*patch.Role)
			}
			if patch.Retain != nil {
				entry.Retain = strings.TrimSpace(*patch.Retain)
			}
			if patch.Ignore != nil {
				entry.Ignore = strings.TrimSpace(*patch.Ignore)
			}
			mappingsCopy = append(mappingsCopy, entry)
		}
		next.ReferenceMappings = mappingsCopy
		SanitizePlan(&next)
		if s.compiler != nil {
			next.Stage = domain.PromptStageStoryboard
			next.CompiledWithStoryboardGrid = false
		}
		next.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(next))
	} else {
		switch kind {
		case "concept":
			next.Concept = content
		case "audience":
			next.Audience = content
		case "character":
			next.Character = content
		case "visual":
			next.Visual = content
		case "voice_direction":
			next.VoiceDirection = strings.TrimSpace(content)
			if s.compiler != nil {
				next.Stage = domain.PromptStageStoryboard
				next.CompiledWithStoryboardGrid = false
			}
			if next.SchemaVersion == domain.PromptPlanSchemaVersion {
				next.VideoPrompt = ClampVideoPromptLength(AssembleHappyWanPrompt(next))
			}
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
			if s.compiler != nil {
				// Direct Raw Prompt edits bypass recompilation on Generate.
				next.Stage = domain.PromptStageCompiled
			}
		}
	}
	if err := next.Validate(); err != nil {
		return domain.VideoPromptPlan{}, domain.PromptComponent{}, fmt.Errorf("%w: %v", ErrInvalidEdit, err)
	}
	component := domain.PromptComponent{
		ID:        currentID,
		ProjectID: projectID,
		Kind:      kind,
		Version:   currentVer + 1,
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
	return s.CheckPromptQAWithImages(ctx, projectID, revision, nil)
}

// CheckPromptQAWithImages runs the Layer 2 Critic LLM QA with product
// reference images attached so the critic can verify factuality against real photos.
func (s *Service) CheckPromptQAWithImages(ctx context.Context, projectID string, revision int, productImages []string) (domain.PromptQAReport, error) {
	checker := s.qaLLM
	if checker == nil {
		var ok bool
		checker, ok = s.llm.(llm.QAChecker)
		if !ok {
			return domain.PromptQAReport{}, ErrQANotSupported
		}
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
		ProductImages:   productImages,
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
		"concept":         p.Concept,
		"audience":        p.Audience,
		"character":       p.Character,
		"visual":          p.Visual,
		"voice_direction": p.VoiceDirection,
		"hook":            p.Hook,
		"script":          p.Script,
		"audio":           p.Audio,
		"cta":             p.CTA,
		"video_prompt":    p.VideoPrompt,
	}
}

// preserveThaiDialogue keeps the compiler's English speaker tags for
// multi-speaker dialogue when every spoken Thai line from orig appears
// verbatim in compiled; otherwise falls back to orig so Thai lines are never
// translated, altered, or dropped.
func preserveThaiDialogue(orig, compiled string) string {
	origTrim := strings.TrimSpace(orig)
	compiledTrim := strings.TrimSpace(compiled)
	if origTrim == "" || compiledTrim == "" || !hasSpeakerLabels(origTrim) {
		return origTrim
	}
	parts := speakerTurnSplitRe.Split(origTrim, -1)
	foundChunk := false
	for _, part := range parts {
		chunk := strings.TrimSpace(stripSpeakerLabels(part))
		chunk = strings.Trim(chunk, `"'“”`)
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		foundChunk = true
		if !strings.Contains(compiledTrim, chunk) {
			return origTrim
		}
	}
	if !foundChunk {
		return origTrim
	}
	return compiledTrim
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
