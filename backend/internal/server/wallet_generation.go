package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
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
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		}
		return
	}
	bal, err := s.ledger.Wallet(r.Context(), userID)
	if err != nil {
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
		writeGenerationError(w, err)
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

func (s *Server) handleConfirmAndGenerate(w http.ResponseWriter, r *http.Request) {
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
	plan, err := s.creative.Plan(projectID, req.PlanRevision)
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	if plan.Status != "approved" {
		writeError(w, http.StatusUnprocessableEntity, "plan_not_approved", "creative plan must be approved before generation")
		return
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
		writeGenerationError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.generation.Run(r.PathValue("id"))
	if err != nil {
		writeGenerationError(w, err)
		return
	}
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func (s *Server) handlePollRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.generation.Poll(r.Context(), r.PathValue("id"))
	if err != nil {
		writeGenerationError(w, err)
		return
	}
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func (s *Server) handleRetryScene(w http.ResponseWriter, r *http.Request) {
	run, err := s.generation.RetryScene(r.Context(), r.PathValue("id"), r.PathValue("sceneId"))
	if err != nil {
		writeGenerationError(w, err)
		return
	}
	scenes, _ := s.generation.Scenes(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
}

func writeGenerationError(w http.ResponseWriter, err error) {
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
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}
