package generation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrForbidden         = errors.New("forbidden")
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
	UserNote       string `json:"userNote,omitempty"`
}

// Service orchestrates generation runs: reserve funds, submit each scene as
// an independent R2V job, poll, retry only failed scenes, and reconcile the
// actual charge against the reservation. State is persisted through a Store:
// the default MemoryStore keeps the previous behavior; D1-backed stores
// survive restarts (ADR-05).
type Service struct {
	mu              sync.Mutex
	ledger          wallet.Store
	generator       video.Generator
	pricing         pricing.Config
	store           Store
	runs            map[string]*runState
	byKey           map[string]string // idempotency key -> run ID
	minPollInterval time.Duration
	terminalTTL     time.Duration
	now             func() time.Time
	seq             int
}

type runState struct {
	run              domain.GenerationRun
	scenes           []domain.GenerationScene
	req              ConfirmRequest
	outstanding      domain.Satang // funds currently reserved in the wallet for this run
	reconciledActual domain.Satang // actual cost already captured in the ledger
	lastPolledAt     time.Time
}

// SetPollThrottle sets the minimum interval between outbound provider Poll
// calls for the same run (0 disables throttling).
func (s *Service) SetPollThrottle(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d < 0 {
		d = 0
	}
	s.minPollInterval = d
}

// SetTerminalCacheTTL sets how long terminal runs remain in RAM after their
// last update before eviction (0 disables eviction). Only enable when backed
// by a durable Store so evicted runs can be rehydrated via loadState.
func (s *Service) SetTerminalCacheTTL(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d < 0 {
		d = 0
	}
	s.terminalTTL = d
}

func isTerminalRunStatus(st domain.RunStatus) bool {
	return st == domain.RunSucceeded ||
		st == domain.RunFailed ||
		st == domain.RunCancelled ||
		st == domain.RunReconciliationRequired
}

func (s *Service) evictExpiredTerminalLocked(now time.Time) {
	if s.terminalTTL <= 0 {
		return
	}
	for id, st := range s.runs {
		if !isTerminalRunStatus(st.run.Status) {
			continue
		}
		if now.Sub(st.run.UpdatedAt) >= s.terminalTTL {
			if st.run.IdempotencyKey != "" && s.byKey[st.run.IdempotencyKey] == id {
				delete(s.byKey, st.run.IdempotencyKey)
			}
			delete(s.runs, id)
		}
	}
}

func NewService(ledger wallet.Store, generator video.Generator, cfg pricing.Config) *Service {
	return NewServiceWithStore(ledger, generator, cfg, NewMemoryStore())
}

func NewServiceWithStore(ledger wallet.Store, generator video.Generator, cfg pricing.Config, store Store) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	return &Service{
		ledger:    ledger,
		generator: generator,
		pricing:   cfg,
		store:     store,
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
	// Default to 720p to match HiggsfieldGenerator.Submit, which also
	// defaults an empty resolution to 720p.
	if req.Resolution == "" {
		req.Resolution = "720p"
	}
	if req.Resolution != "480p" && req.Resolution != "720p" {
		return domain.GenerationRun{}, fmt.Errorf("%w: resolution %s is not supported", ErrInvalidState, req.Resolution)
	}
	// ADR-06 reference image quota invariant: 1-49 product images, at most
	// one character image, 50 image_urls total (Happy Wan API spec).
	if err := validateReferenceQuota(req.References); err != nil {
		return domain.GenerationRun{}, err
	}
	estimate, err := s.Estimate(totalSeconds, req.Resolution)
	if err != nil {
		return domain.GenerationRun{}, err
	}

	s.mu.Lock()
	s.evictExpiredTerminalLocked(s.now().UTC())
	if req.IdempotencyKey != "" {
		if id, ok := s.byKey[req.IdempotencyKey]; ok {
			run := s.runs[id].run
			s.mu.Unlock()
			return run, nil
		}
	}
	s.mu.Unlock()
	// After a restart the in-memory index is empty; the Store still knows
	// the idempotency key, so a repeat confirm must not charge again.
	if req.IdempotencyKey != "" {
		if rec, err := s.store.GetByKey(req.IdempotencyKey); err == nil {
			if _, loadErr := s.loadState(rec.Run.ID); loadErr == nil {
				return rec.Run, nil
			}
		}
	}
	s.mu.Lock()
	s.seq++
	// Collision-resistant run ID: the sequence alone can collide after a
	// restart, so the creation timestamp is part of the ID.
	runID := fmt.Sprintf("run-%d-%04d", s.now().UnixNano(), s.seq)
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
	if err := s.persist(ctx, runID); err != nil {
		// The reservation succeeded but persistence failed: release the
		// reserved funds and drop the in-memory entry so no money is stuck.
		_ = s.ledger.Release(ctx, req.OwnerID, estimate, runID, "release:"+runID)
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

// validateReferenceQuota enforces the app quota: 1-10 product images,
// at most 5 character images, 15 image_urls total (provider cap is 50),
// at most 3 reference_video clips, at most 7 voice_audio references,
// and at most 10 total audio references.
func validateReferenceQuota(refs []video.ReferenceInput) error {
	productCount, charCount, videoCount, voiceCount, audioCount := 0, 0, 0, 0, 0
	for _, ref := range refs {
		if strings.TrimSpace(ref.URL) == "" {
			continue
		}
		switch ref.Type {
		case "product_image":
			productCount++
		case "character_image":
			charCount++
		case "reference_video":
			videoCount++
		case "voice_audio":
			voiceCount++
			audioCount++
		case "bgm_audio", "audio_reference":
			audioCount++
		}
	}
	if productCount < 1 || productCount > 10 {
		return fmt.Errorf("%w: product reference images must be between 1 and 10 (got %d)", ErrInvalidState, productCount)
	}
	if charCount > 5 {
		return fmt.Errorf("%w: at most 5 character reference images are allowed (got %d)", ErrInvalidState, charCount)
	}
	if productCount+charCount > 15 {
		return fmt.Errorf("%w: total reference images must not exceed 15 (got %d)", ErrInvalidState, productCount+charCount)
	}
	if videoCount > 3 {
		return fmt.Errorf("%w: at most 3 reference videos are allowed (got %d)", ErrInvalidState, videoCount)
	}
	if voiceCount > 7 {
		return fmt.Errorf("%w: at most 7 voice reference audios are allowed (got %d)", ErrInvalidState, voiceCount)
	}
	if audioCount > 10 {
		return fmt.Errorf("%w: at most 10 audio references are allowed (got %d)", ErrInvalidState, audioCount)
	}
	return nil
}

// persist writes the current run state to the Store.
func (s *Service) persist(_ context.Context, runID string) error {
	s.mu.Lock()
	state, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	rec := RunRecord{
		Run:              state.run,
		Scenes:           append([]domain.GenerationScene(nil), state.scenes...),
		Request:          state.req,
		Outstanding:      state.outstanding,
		ReconciledActual: state.reconciledActual,
	}
	s.mu.Unlock()
	if err := s.store.Save(rec); err != nil {
		return err
	}
	return nil
}

// persistUpdate overwrites an existing run in the Store.
func (s *Service) persistUpdate(_ context.Context, runID string) error {
	s.mu.Lock()
	state, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return nil
	}
	rec := RunRecord{
		Run:              state.run,
		Scenes:           append([]domain.GenerationScene(nil), state.scenes...),
		Request:          state.req,
		Outstanding:      state.outstanding,
		ReconciledActual: state.reconciledActual,
	}
	s.mu.Unlock()
	return s.store.Update(rec)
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
	state = s.runs[runID]
	sc := &state.scenes[index]
	sc.UpdatedAt = s.now().UTC()
	if err != nil {
		sc.Status = domain.SceneFailed
		sc.ErrorMessage = err.Error()
		s.mu.Unlock()
		_ = s.persistUpdate(ctx, runID)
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
	s.mu.Unlock()
	_ = s.persistUpdate(ctx, runID)
}

// Poll refreshes all non-terminal scenes from the provider.
func (s *Service) Poll(ctx context.Context, runID string) (domain.GenerationRun, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return domain.GenerationRun{}, err
	}
	s.mu.Lock()
	now := s.now().UTC()
	s.evictExpiredTerminalLocked(now)
	if s.minPollInterval > 0 && !state.lastPolledAt.IsZero() && now.Sub(state.lastPolledAt) < s.minPollInterval {
		cached := state.run
		s.mu.Unlock()
		return cached, nil
	}
	state.lastPolledAt = now
	ids := make([]string, len(state.scenes))
	for i, sc := range state.scenes {
		ids[i] = sc.ProviderJobID
	}
	s.mu.Unlock()

	anyChanged := false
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
		prevStatus := sc.Status
		prevOutput := sc.OutputURI
		prevErr := sc.ErrorMessage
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
		if sc.Status != prevStatus || sc.OutputURI != prevOutput || sc.ErrorMessage != prevErr {
			sc.UpdatedAt = s.now().UTC()
			anyChanged = true
		}
		s.mu.Unlock()
	}
	s.refreshRunStatusWithDirty(ctx, runID, anyChanged)
	return s.Run(runID)
}

// RetryScene resubmits only a failed scene. Successful scenes are reused and
// never regenerated. Retrying creates new billable usage, so the caller must
// have confirmed the extra cost; the estimate is reserved again for the scene.
func (s *Service) RetryScene(ctx context.Context, runID, sceneID string) (domain.GenerationRun, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return domain.GenerationRun{}, err
	}
	s.mu.Lock()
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
	_ = s.persistUpdate(ctx, runID)

	s.submitScene(ctx, runID, index)
	s.refreshRunStatus(ctx, runID)
	return s.Run(runID)
}

// refreshRunStatus derives the run status from its scenes and reconciles the
// wallet when all scenes reach a terminal state.
func (s *Service) refreshRunStatus(ctx context.Context, runID string) {
	s.refreshRunStatusWithDirty(ctx, runID, true)
}

func (s *Service) refreshRunStatusWithDirty(ctx context.Context, runID string, dirty bool) {
	s.mu.Lock()
	state := s.runs[runID]
	prevRunStatus := state.run.Status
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
	changed := dirty || state.run.Status != prevRunStatus
	if changed {
		state.run.UpdatedAt = s.now().UTC()
	}
	run := state.run
	owner := run.OwnerID
	reserved := state.outstanding
	if !terminal {
		s.mu.Unlock()
		if changed {
			_ = s.persistUpdate(ctx, runID)
		}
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
	_ = s.persistUpdate(ctx, runID)
}

// loadState returns the in-memory run state, hydrating it from the Store
// when the process has restarted (ADR-05).
func (s *Service) loadState(runID string) (*runState, error) {
	s.mu.Lock()
	s.evictExpiredTerminalLocked(s.now().UTC())
	state, ok := s.runs[runID]
	s.mu.Unlock()
	if ok {
		return state, nil
	}
	rec, err := s.store.Get(runID)
	if err != nil {
		return nil, ErrNotFound
	}
	hydrated := &runState{
		run:              rec.Run,
		scenes:           append([]domain.GenerationScene(nil), rec.Scenes...),
		req:              rec.Request,
		outstanding:      rec.Outstanding,
		reconciledActual: rec.ReconciledActual,
	}
	s.mu.Lock()
	if existing, ok := s.runs[runID]; ok {
		s.mu.Unlock()
		return existing, nil
	}
	s.runs[runID] = hydrated
	if hydrated.run.IdempotencyKey != "" {
		s.byKey[hydrated.run.IdempotencyKey] = runID
	}
	s.mu.Unlock()
	return hydrated, nil
}

func (s *Service) Run(runID string) (domain.GenerationRun, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return domain.GenerationRun{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return state.run, nil
}

// Record returns the full snapshot of a generation run including its original
// request parameters (resolution, aspect ratio, references, userNote).
func (s *Service) Record(runID string) (RunRecord, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return RunRecord{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return RunRecord{
		Run:              state.run,
		Scenes:           append([]domain.GenerationScene(nil), state.scenes...),
		Request:          state.req,
		Outstanding:      state.outstanding,
		ReconciledActual: state.reconciledActual,
	}, nil
}

const maxRunNoteRunes = 2000

// UpdateNote saves a user's feedback/note on a specific generation run (take).
func (s *Service) UpdateNote(ctx context.Context, runID, ownerID, note string) (RunRecord, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return RunRecord{}, err
	}
	trimmed := strings.TrimSpace(note)
	if runes := []rune(trimmed); len(runes) > maxRunNoteRunes {
		trimmed = string(runes[:maxRunNoteRunes])
	}
	s.mu.Lock()
	if state.run.OwnerID != ownerID {
		s.mu.Unlock()
		return RunRecord{}, ErrForbidden
	}
	state.req.UserNote = trimmed
	state.run.UpdatedAt = s.now().UTC()
	rec := RunRecord{
		Run:              state.run,
		Scenes:           append([]domain.GenerationScene(nil), state.scenes...),
		Request:          state.req,
		Outstanding:      state.outstanding,
		ReconciledActual: state.reconciledActual,
	}
	s.mu.Unlock()
	if err := s.persistUpdate(ctx, runID); err != nil {
		return RunRecord{}, err
	}
	return rec, nil
}

func (s *Service) Scenes(runID string) ([]domain.GenerationScene, error) {
	state, err := s.loadState(runID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.GenerationScene, len(state.scenes))
	copy(out, state.scenes)
	return out, nil
}

// ListByProject returns all generation runs belonging to ownerID for a
// project (newest first), overlaying in-memory state when fresher.
func (s *Service) ListByProject(projectID, ownerID string) ([]RunRecord, error) {
	records, err := s.store.ListByProject(projectID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RunRecord, 0, len(records))
	for _, rec := range records {
		if live, ok := s.runs[rec.Run.ID]; ok {
			rec = RunRecord{
				Run:              live.run,
				Scenes:           append([]domain.GenerationScene(nil), live.scenes...),
				Request:          live.req,
				Outstanding:      live.outstanding,
				ReconciledActual: live.reconciledActual,
			}
		}
		if rec.Run.OwnerID != ownerID {
			continue
		}
		out = append(out, rec)
	}
	return out, nil
}
