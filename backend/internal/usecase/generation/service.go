package generation

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrInvalidState      = errors.New("invalid state")
	ErrDuplicateKey      = errors.New("duplicate idempotency key")
	ErrInsufficientFunds = wallet.ErrInsufficientFunds
)

// ScenePlan is the minimal scene input needed to create a generation run.
type ScenePlan struct {
	SceneID         string
	DurationSeconds int
	R2VPrompt       string
}

// ConfirmRequest is the single confirmation from Creative Preview.
type ConfirmRequest struct {
	ProjectID      string
	OwnerID        string
	PlanRevision   int
	Scenes         []ScenePlan
	References     []video.ReferenceInput
	AspectRatio    string
	Resolution     string
	GenerateAudio  bool
	IdempotencyKey string
}

// Service orchestrates generation runs: reserve funds, submit each scene as
// an independent R2V job, poll, retry only failed scenes, and reconcile the
// actual charge against the reservation.
type Service struct {
	mu        sync.Mutex
	ledger    wallet.Store
	generator video.Generator
	pricing   pricing.Config
	runs      map[string]*runState
	byKey     map[string]string // idempotency key -> run ID
	now       func() time.Time
	seq       int
}

type runState struct {
	run              domain.GenerationRun
	scenes           []domain.GenerationScene
	req              ConfirmRequest
	outstanding      domain.Satang // funds currently reserved in the wallet for this run
	reconciledActual domain.Satang // actual cost already captured in the ledger
}

func NewService(ledger wallet.Store, generator video.Generator, cfg pricing.Config) *Service {
	return &Service{
		ledger:    ledger,
		generator: generator,
		pricing:   cfg,
		runs:      map[string]*runState{},
		byKey:     map[string]string{},
		now:       time.Now,
	}
}

// Estimate returns the backend-authoritative cost for a requested duration
// and resolution. It does not reserve funds.
func (s *Service) Estimate(durationSeconds int, resolution string) (domain.Satang, error) {
	if durationSeconds < 2 || durationSeconds > 45 {
		return 0, fmt.Errorf("%w: duration %d out of range 2-45", ErrInvalidState, durationSeconds)
	}
	if resolution != "480p" && resolution != "720p" {
		return 0, fmt.Errorf("%w: resolution %s is not supported", ErrInvalidState, resolution)
	}
	estimate := domain.Satang(s.pricing.EstimateTHBForResolution(durationSeconds, resolution))
	if estimate <= 0 {
		return 0, fmt.Errorf("%w: estimate must be positive", ErrInvalidState)
	}
	return estimate, nil
}

// ConfirmAndGenerate validates the estimate, atomically reserves funds, and
// creates a generation run with one independent scene job per storyboard
// scene. Repeating the same idempotency key returns the existing run.
func (s *Service) ConfirmAndGenerate(ctx context.Context, req ConfirmRequest) (domain.GenerationRun, error) {
	if len(req.Scenes) == 0 {
		return domain.GenerationRun{}, fmt.Errorf("%w: no scenes", ErrInvalidState)
	}
	if len(req.References) == 0 {
		return domain.GenerationRun{}, fmt.Errorf("%w: R2V requires at least one reference input", ErrInvalidState)
	}
	totalSeconds := 0
	for _, sc := range req.Scenes {
		if sc.DurationSeconds < 2 || sc.DurationSeconds > 45 {
			return domain.GenerationRun{}, fmt.Errorf("%w: scene %s duration %d out of range 2-45", ErrInvalidState, sc.SceneID, sc.DurationSeconds)
		}
		totalSeconds += sc.DurationSeconds
	}
	if req.Resolution != "480p" && req.Resolution != "720p" {
		return domain.GenerationRun{}, fmt.Errorf("%w: resolution %s is not supported", ErrInvalidState, req.Resolution)
	}
	estimate, err := s.Estimate(totalSeconds, req.Resolution)
	if err != nil {
		return domain.GenerationRun{}, err
	}

	s.mu.Lock()
	if req.IdempotencyKey != "" {
		if id, ok := s.byKey[req.IdempotencyKey]; ok {
			run := s.runs[id].run
			s.mu.Unlock()
			return run, nil
		}
	}
	s.seq++
	runID := fmt.Sprintf("run-%04d", s.seq)
	now := s.now().UTC()
	run := domain.GenerationRun{
		ID:             runID,
		ProjectID:      req.ProjectID,
		OwnerID:        req.OwnerID,
		PlanRevision:   req.PlanRevision,
		Estimate:       estimate,
		Reserved:       estimate,
		Status:         domain.RunReserved,
		IdempotencyKey: req.IdempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	scenes := make([]domain.GenerationScene, 0, len(req.Scenes))
	for i, sc := range req.Scenes {
		scenes = append(scenes, domain.GenerationScene{
			ID:          fmt.Sprintf("%s-%s", runID, sc.SceneID),
			RunID:       runID,
			SceneID:     sc.SceneID,
			Status:      domain.SceneQueued,
			DurationSec: sc.DurationSeconds,
			UpdatedAt:   now,
		})
		_ = i
	}
	state := &runState{run: run, scenes: scenes, req: req, outstanding: estimate}
	s.runs[runID] = state
	if req.IdempotencyKey != "" {
		s.byKey[req.IdempotencyKey] = runID
	}
	s.mu.Unlock()

	if err := s.ledger.Reserve(ctx, req.OwnerID, estimate, runID, "reserve:"+runID); err != nil {
		s.mu.Lock()
		delete(s.runs, runID)
		if req.IdempotencyKey != "" {
			delete(s.byKey, req.IdempotencyKey)
		}
		s.mu.Unlock()
		return domain.GenerationRun{}, err
	}

	// Submit each scene independently. A failure in one scene does not stop
	// the others.
	for i := range scenes {
		s.submitScene(ctx, runID, i)
	}
	s.refreshRunStatus(ctx, runID)
	return s.Run(runID)
}

func (s *Service) submitScene(ctx context.Context, runID string, index int) {
	s.mu.Lock()
	state := s.runs[runID]
	scene := state.scenes[index]
	req := state.req
	plan := req.Scenes[index]
	s.mu.Unlock()

	job, err := s.generator.Submit(ctx, video.SceneRequest{
		Prompt:          plan.R2VPrompt,
		DurationSeconds: plan.DurationSeconds,
		AspectRatio:     req.AspectRatio,
		Resolution:      req.Resolution,
		References:      req.References,
		GenerateAudio:   req.GenerateAudio,
		IdempotencyKey:  runID + ":" + scene.SceneID,
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	state = s.runs[runID]
	sc := &state.scenes[index]
	sc.UpdatedAt = s.now().UTC()
	if err != nil {
		sc.Status = domain.SceneFailed
		sc.ErrorMessage = err.Error()
		return
	}
	sc.ProviderJobID = job.ProviderJobID
	switch job.Status {
	case "succeeded":
		sc.Status = domain.SceneSucceeded
		sc.OutputURI = job.OutputURL
	case "failed":
		sc.Status = domain.SceneFailed
		sc.ErrorMessage = job.ErrorMessage
	case "processing":
		sc.Status = domain.SceneProcessing
	default:
		sc.Status = domain.SceneSubmitted
	}
}

// Poll refreshes all non-terminal scenes from the provider.
func (s *Service) Poll(ctx context.Context, runID string) (domain.GenerationRun, error) {
	s.mu.Lock()
	state, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return domain.GenerationRun{}, ErrNotFound
	}
	ids := make([]string, len(state.scenes))
	for i, sc := range state.scenes {
		ids[i] = sc.ProviderJobID
	}
	s.mu.Unlock()

	for i, jobID := range ids {
		if jobID == "" {
			continue
		}
		s.mu.Lock()
		status := s.runs[runID].scenes[i].Status
		s.mu.Unlock()
		if status == domain.SceneSucceeded || status == domain.SceneFailed || status == domain.SceneCancelled {
			continue
		}
		job, err := s.generator.Poll(ctx, jobID)
		s.mu.Lock()
		sc := &s.runs[runID].scenes[i]
		sc.UpdatedAt = s.now().UTC()
		if err != nil {
			sc.Status = domain.SceneFailed
			sc.ErrorMessage = err.Error()
		} else {
			switch job.Status {
			case "succeeded":
				sc.Status = domain.SceneSucceeded
				sc.OutputURI = job.OutputURL
			case "failed":
				sc.Status = domain.SceneFailed
				sc.ErrorMessage = job.ErrorMessage
			case "processing":
				sc.Status = domain.SceneProcessing
			default:
				sc.Status = domain.SceneSubmitted
			}
		}
		s.mu.Unlock()
	}
	s.refreshRunStatus(ctx, runID)
	return s.Run(runID)
}

// RetryScene resubmits only a failed scene. Successful scenes are reused and
// never regenerated. Retrying creates new billable usage, so the caller must
// have confirmed the extra cost; the estimate is reserved again for the scene.
func (s *Service) RetryScene(ctx context.Context, runID, sceneID string) (domain.GenerationRun, error) {
	s.mu.Lock()
	state, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return domain.GenerationRun{}, ErrNotFound
	}
	index := -1
	for i, sc := range state.scenes {
		if sc.SceneID == sceneID {
			index = i
			break
		}
	}
	if index < 0 {
		s.mu.Unlock()
		return domain.GenerationRun{}, ErrNotFound
	}
	sc := state.scenes[index]
	if sc.Status != domain.SceneFailed {
		s.mu.Unlock()
		return domain.GenerationRun{}, fmt.Errorf("%w: only failed scenes can be retried", ErrInvalidState)
	}
	extra := domain.Satang(s.pricing.EstimateTHBForResolution(sc.DurationSec, state.req.Resolution))
	owner := state.run.OwnerID
	s.mu.Unlock()

	if err := s.ledger.Reserve(ctx, owner, extra, runID+":"+sceneID+":retry", fmt.Sprintf("retry:%s:%s:%d", runID, sceneID, s.now().UnixNano())); err != nil {
		return domain.GenerationRun{}, err
	}
	s.mu.Lock()
	state = s.runs[runID]
	state.run.Reserved += extra
	state.run.Estimate += extra
	state.outstanding += extra
	state.scenes[index].Status = domain.SceneQueued
	state.scenes[index].ErrorMessage = ""
	state.scenes[index].ProviderJobID = ""
	state.run.Status = domain.RunProcessing
	state.run.UpdatedAt = s.now().UTC()
	s.mu.Unlock()

	s.submitScene(ctx, runID, index)
	s.refreshRunStatus(ctx, runID)
	return s.Run(runID)
}

// refreshRunStatus derives the run status from its scenes and reconciles the
// wallet when all scenes reach a terminal state.
func (s *Service) refreshRunStatus(ctx context.Context, runID string) {
	s.mu.Lock()
	state := s.runs[runID]
	now := s.now().UTC()
	state.run.UpdatedAt = now
	succeeded, failed, pending, processing := 0, 0, 0, 0
	for _, sc := range state.scenes {
		switch sc.Status {
		case domain.SceneSucceeded:
			succeeded++
		case domain.SceneFailed, domain.SceneCancelled:
			failed++
		default:
			pending++
			if sc.Status == domain.SceneProcessing {
				processing++
			}
		}
	}
	switch {
	case pending > 0:
		if processing > 0 || succeeded > 0 || failed > 0 {
			state.run.Status = domain.RunProcessing
		} else {
			state.run.Status = domain.RunSubmitted
		}
	case failed == 0:
		state.run.Status = domain.RunSucceeded
	default:
		state.run.Status = domain.RunFailed
	}
	terminal := pending == 0
	run := state.run
	owner := run.OwnerID
	reserved := state.outstanding
	if !terminal {
		s.mu.Unlock()
		return
	}
	// Actual cost = sum of succeeded scene durations at the configured rate.
	// The ledger captures the reserved amount for this reconciliation against
	// the newly succeeded cost; the difference is released back to available.
	totalActual := domain.Satang(0)
	for _, sc := range state.scenes {
		if sc.Status == domain.SceneSucceeded {
			totalActual += domain.Satang(s.pricing.EstimateTHBForResolution(sc.DurationSec, state.req.Resolution))
		}
	}
	deltaActual := totalActual - state.reconciledActual
	if deltaActual < 0 {
		deltaActual = 0
	}
	state.run.Actual = totalActual
	state.run.UpdatedAt = s.now().UTC()
	state.outstanding = 0
	state.reconciledActual = totalActual
	s.mu.Unlock()

	if reserved > 0 {
		// Each reconciliation uses a unique key so a retry after a partial
		// failure can capture the newly reserved amount.
		key := fmt.Sprintf("capture:%s:%d", runID, s.now().UnixNano())
		if _, err := s.ledger.Capture(ctx, owner, reserved, deltaActual, runID, key); err != nil {
			// Capture failed (e.g. ledger inconsistency): mark for manual
			// reconciliation instead of silently leaving funds reserved.
			s.mu.Lock()
			s.runs[runID].run.Status = domain.RunReconciliationRequired
			s.mu.Unlock()
		}
	}
}

func (s *Service) Run(runID string) (domain.GenerationRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[runID]
	if !ok {
		return domain.GenerationRun{}, ErrNotFound
	}
	return state.run, nil
}

func (s *Service) Scenes(runID string) ([]domain.GenerationScene, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, ErrNotFound
	}
	out := make([]domain.GenerationScene, len(state.scenes))
	copy(out, state.scenes)
	return out, nil
}
