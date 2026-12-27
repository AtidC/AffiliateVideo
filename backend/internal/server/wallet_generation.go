package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

// --- Wallet endpoints ---

func (s *Server) handleGetWallet(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	bal, err := s.ledger.Wallet(r.Context(), userID)
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to read wallet")
		return
	}
	writeJSON(w, http.StatusOK, bal)
}

func (s *Server) handleWalletTransactions(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	entries, err := s.ledger.Entries(r.Context(), userID)
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to read transactions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": entries})
}

type topupRequest struct {
	AmountSatang   int64  `json:"amountSatang"`
	IdempotencyKey string `json:"idempotencyKey"`
}

func (s *Server) handleTopup(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req topupRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if req.AmountSatang < int64(domain.MinTopupSatang) {
		writeError(w, http.StatusUnprocessableEntity, "invalid_amount", "minimum top-up is ฿100 (10000 satang)")
		return
	}
	ref := "topup-" + userID + "-" + req.IdempotencyKey
	if err := s.ledger.Topup(r.Context(), userID, domain.Satang(req.AmountSatang), ref, req.IdempotencyKey); err != nil {
		switch {
		case errors.Is(err, wallet.ErrDuplicateKey):
			writeError(w, http.StatusConflict, "duplicate_key", "duplicate idempotency key")
		case errors.Is(err, domain.ErrInvalidAmount):
			writeError(w, http.StatusUnprocessableEntity, "invalid_amount", "invalid amount")
		default:
			logger.RecordError(r.Context(), err)
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		}
		return
	}
	bal, err := s.ledger.Wallet(r.Context(), userID)
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to read wallet")
		return
	}
	writeJSON(w, http.StatusCreated, bal)
}

// --- Generation endpoints ---

func (s *Server) handleEstimate(w http.ResponseWriter, r *http.Request) {
	duration, err := strconv.Atoi(r.URL.Query().Get("durationSeconds"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_duration", "durationSeconds must be an integer")
		return
	}
	resolution := r.URL.Query().Get("resolution")
	estimate, err := s.generation.Estimate(duration, resolution)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"durationSeconds": duration,
		"resolution":      resolution,
		"estimateSatang":  estimate,
	})
}

type confirmGenerateRequest struct {
	PlanRevision    int    `json:"planRevision"`
	IdempotencyKey  string `json:"idempotencyKey"`
	AspectRatio     string `json:"aspectRatio"`
	Resolution      string `json:"resolution"`
	GenerateAudio   bool   `json:"generateAudio"`
	DurationSeconds int    `json:"durationSeconds"`
	References      []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"references"`
}

func (s *Server) handleCreateGenerationRun(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	projectID := r.PathValue("id")
	var req confirmGenerateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	plan, err := s.prompts.Plan(projectID, req.PlanRevision)
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	// ADR-04 single CTA: a draft plan is approved only after the generation
	// confirm succeeds, so a 402/422 failure leaves the draft editable. When
	// the caller pins an older revision, reject with a version conflict
	// instead of approving the wrong revision.
	if plan.Status != "approved" && req.PlanRevision > 0 {
		latest, err := s.prompts.Plan(projectID, 0)
		if err != nil {
			writePromptError(w, r, err)
			return
		}
		if latest.Revision != plan.Revision {
			writeError(w, http.StatusConflict, "version_conflict", "plan revision is stale")
			return
		}
	}
	scenes := make([]generation.ScenePlan, 0, len(plan.Scenes))
	if req.DurationSeconds > 0 {
		scenes = append(scenes, generation.ScenePlan{
			SceneID:         "scene-01",
			DurationSeconds: req.DurationSeconds,
			R2VPrompt:       plan.VideoPrompt,
		})
	} else {
		for _, sc := range plan.Scenes {
			scenes = append(scenes, generation.ScenePlan{
				SceneID:         sc.SceneID,
				DurationSeconds: sc.DurationSeconds,
				R2VPrompt:       sc.R2VPrompt,
			})
		}
	}
	refs := make([]video.ReferenceInput, 0, len(req.References))
	for _, ref := range req.References {
		refs = append(refs, video.ReferenceInput{Type: ref.Type, URL: ref.URL})
	}
	run, err := s.generation.ConfirmAndGenerate(r.Context(), generation.ConfirmRequest{
		ProjectID:      projectID,
		OwnerID:        userID,
		PlanRevision:   plan.Revision,
		Scenes:         scenes,
		References:     refs,
		AspectRatio:    req.AspectRatio,
		Resolution:     req.Resolution,
		GenerateAudio:  req.GenerateAudio,
		IdempotencyKey: req.IdempotencyKey,
	})
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	// Approve only after the confirm succeeded so a failed confirm (402/422)
	// leaves the draft editable.
	if plan.Status != "approved" {
		if _, err := s.prompts.Approve(projectID); err != nil {
			writePromptError(w, r, err)
			return
		}
	}
	// Best-effort: keep the project's latest run pointer and status in sync
	// with the actual run status (a terminal run must not leave the project
	// stuck on "generating").
	s.syncProjectLatest(r.Context(), userID, projectID, plan.Revision, run.ID, projectStatusForRun(run.Status))
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	run, err := s.generation.Run(r.PathValue("id"))
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	if run.OwnerID != userID {
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this run")
		return
	}
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func (s *Server) handleListProjectRuns(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	records, err := s.generation.ListByProject(r.PathValue("id"), userID)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(records))
	for _, rec := range records {
		out = append(out, map[string]any{
			"run":    rec.Run,
			"scenes": rec.Scenes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (s *Server) handleSyncRun(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	runID := r.PathValue("id")
	owned, err := s.generation.Run(runID)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	if owned.OwnerID != userID {
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this run")
		return
	}
	prevStatus := owned.Status
	run, err := s.generation.Poll(r.Context(), runID)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	// Best-effort: reflect the run status on the owning project only when it changed.
	if run.Status != prevStatus {
		s.syncProjectLatest(r.Context(), userID, run.ProjectID, 0, run.ID, projectStatusForRun(run.Status))
	}
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func (s *Server) handleRetryScene(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	runID := r.PathValue("id")
	if owned, err := s.generation.Run(runID); err != nil {
		writeGenerationError(w, r, err)
		return
	} else if owned.OwnerID != userID {
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this run")
		return
	}
	run, err := s.generation.RetryScene(r.Context(), runID, r.PathValue("sceneId"))
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	// Best-effort: keep the project status in sync after a retry.
	s.syncProjectLatest(r.Context(), userID, run.ProjectID, 0, run.ID, projectStatusForRun(run.Status))
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func writeGenerationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, generation.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, generation.ErrInsufficientFunds):
		writeError(w, http.StatusPaymentRequired, "insufficient_funds", "wallet balance is insufficient")
	case errors.Is(err, generation.ErrInvalidState):
		writeError(w, http.StatusUnprocessableEntity, "invalid_state", err.Error())
	case errors.Is(err, video.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "video provider is not configured")
	default:
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}
