package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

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
	if s.payments != nil && s.payments.IsConfigured() {
		writeError(w, http.StatusForbidden, "direct_topup_disabled", "กรุณาเติมเงินผ่าน PromptPay QR")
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
	s.markUserPaid(userID)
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

func isActiveRunStatus(st domain.RunStatus) bool {
	return st == domain.RunReserved ||
		st == domain.RunQueued ||
		st == domain.RunSubmitted ||
		st == domain.RunProcessing
}

func pickSingleProjectRun(records []generation.RunRecord, latestRunID string) (generation.RunRecord, bool) {
	if len(records) == 0 {
		return generation.RunRecord{}, false
	}
	if latestRunID != "" {
		for _, rec := range records {
			if rec.Run.ID == latestRunID {
				return rec, true
			}
		}
	}
	return records[0], true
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
	// 1 project = 1 video: return idempotent replay immediately and block
	// concurrent active runs on the same project before compiling or charging.
	if existing, listErr := s.generation.ListByProject(projectID, userID); listErr == nil {
		if req.IdempotencyKey != "" {
			for _, rec := range existing {
				if rec.Run.IdempotencyKey == req.IdempotencyKey {
					writeJSON(w, http.StatusCreated, rec.Run)
					return
				}
			}
		}
		for _, rec := range existing {
			if isActiveRunStatus(rec.Run.Status) {
				writeError(w, http.StatusConflict, "already_generating", "this project is already generating a video")
				return
			}
		}
	}
	// Stage 2: compile a Thai storyboard into an English HappyWan videoPrompt
	// BEFORE reserving wallet funds, so compiler errors never hold user money.
	// Also recompile if the caller attached/changed/removed a voice reference.
	var prodImgs []string
	var charImg string
	var videoURLs []string
	var voiceAudioURL string
	var secondaryVoiceAudioURL string
	var allAudioURLs []string
	noSpeech := domain.IsNoSpeech(plan.ClipAudio)
	for _, ref := range req.References {
		switch ref.Type {
		case "product_image":
			prodImgs = append(prodImgs, ref.URL)
		case "character_image":
			if charImg == "" {
				charImg = ref.URL
			}
		case "reference_video":
			if trimmed := strings.TrimSpace(ref.URL); trimmed != "" {
				videoURLs = append(videoURLs, trimmed)
			}
		case "voice_audio":
			if noSpeech {
				continue
			}
			trimmed := strings.TrimSpace(ref.URL)
			if trimmed == "" {
				continue
			}
			allAudioURLs = append(allAudioURLs, trimmed)
			if voiceAudioURL == "" {
				voiceAudioURL = trimmed
			} else if secondaryVoiceAudioURL == "" {
				secondaryVoiceAudioURL = trimmed
			}
		case "bgm_audio", "audio_reference":
			if trimmed := strings.TrimSpace(ref.URL); trimmed != "" {
				allAudioURLs = append(allAudioURLs, trimmed)
			}
		}
	}
	voiceChanged := false
	if domain.HasCastOrClipAudio(plan.Cast, plan.ClipAudio) {
		expectedAudios := expectedCastAudioURLs(plan.Cast, plan.ClipAudio)
		if len(expectedAudios) != len(allAudioURLs) {
			voiceChanged = true
		} else {
			for i := range expectedAudios {
				if expectedAudios[i] != allAudioURLs[i] {
					voiceChanged = true
					break
				}
			}
		}
	} else {
		voiceChanged = strings.TrimSpace(plan.VoiceAudioURL) != voiceAudioURL ||
			strings.TrimSpace(plan.SecondaryVoiceAudioURL) != secondaryVoiceAudioURL
	}
	videoChanged := len(videoURLs) != len(plan.VideoReferences)
	if !videoChanged {
		for i, u := range videoURLs {
			if strings.TrimSpace(plan.VideoReferences[i].URL) != u {
				videoChanged = true
				break
			}
		}
	}
	if plan.StoryboardGridStatus == domain.StoryboardGridGenerating && strings.TrimSpace(plan.StoryboardGridJobID) != "" {
		if synced, syncErr := s.prompts.SyncStoryboardGrid(r.Context(), projectID); syncErr == nil {
			plan = synced
		}
	}
	gridURL := strings.TrimSpace(plan.StoryboardGridURL)
	gridMismatch := (gridURL != "") != plan.CompiledWithStoryboardGrid
	if plan.Stage == domain.PromptStageStoryboard || (plan.Stage == domain.PromptStageCompiled && (voiceChanged || videoChanged || gridMismatch)) {
		compiled, err := s.prompts.Compile(r.Context(), projectID, plan.Revision, prodImgs, charImg, voiceAudioURL, secondaryVoiceAudioURL)
		if err != nil {
			writePromptError(w, r, err)
			return
		}
		plan = compiled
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
	refs := make([]video.ReferenceInput, 0, len(req.References)+2)
	if gridURL != "" {
		// Feed the Storyboard Shot Grid as the sole @Image1 keyframe reference
		// so HappyWan locks onto the character's real body shape instead of
		// borrowing proportions from raw store-model product images.
		refs = append(refs, video.ReferenceInput{Type: "product_image", URL: gridURL})
		for _, ref := range req.References {
			if ref.Type == "product_image" || ref.Type == "character_image" || ref.Type == "scene_image" {
				continue
			}
			if noSpeech && ref.Type == "voice_audio" {
				continue
			}
			refs = append(refs, video.ReferenceInput{Type: ref.Type, URL: ref.URL})
		}
	} else {
		hasSceneRef := false
		for _, ref := range req.References {
			if ref.Type == "scene_image" && strings.TrimSpace(ref.URL) != "" {
				hasSceneRef = true
				break
			}
		}
		sceneFallback := strings.TrimSpace(plan.SceneImageURL)
		insertScene := !hasSceneRef && sceneFallback != ""
		inserted := false
		for _, ref := range req.References {
			if noSpeech && ref.Type == "voice_audio" {
				continue
			}
			if insertScene && !inserted && ref.Type != "product_image" && ref.Type != "character_image" {
				refs = append(refs, video.ReferenceInput{Type: "scene_image", URL: sceneFallback})
				inserted = true
			}
			refs = append(refs, video.ReferenceInput{Type: ref.Type, URL: ref.URL})
		}
		if insertScene && !inserted {
			refs = append(refs, video.ReferenceInput{Type: "scene_image", URL: sceneFallback})
		}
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

func expectedCastAudioURLs(cast []domain.CastMemberSpec, ca *domain.ClipAudioSpec) []string {
	var urls []string
	if !domain.IsNoSpeech(ca) {
		for _, c := range cast {
			vs := strings.ToLower(strings.TrimSpace(c.VoiceSource))
			if vs == domain.VoiceSourceAI {
				continue
			}
			if u := strings.TrimSpace(c.AudioURL); u != "" {
				urls = append(urls, u)
			}
		}
		if ca != nil && ca.Narrator.Enabled {
			ns := strings.ToLower(strings.TrimSpace(ca.Narrator.Source))
			if ns != domain.VoiceSourceAI {
				if u := strings.TrimSpace(ca.Narrator.AudioURL); u != "" {
					urls = append(urls, u)
				}
			}
		}
	}
	if domain.BGMUsesReference(ca) {
		urls = append(urls, strings.TrimSpace(ca.BGM.AudioURL))
	}
	return urls
}

func runMetaPayload(rec generation.RunRecord) map[string]any {
	durationSec := 0
	for _, sc := range rec.Scenes {
		durationSec += sc.DurationSec
	}
	if durationSec == 0 {
		for _, sc := range rec.Request.Scenes {
			durationSec += sc.DurationSeconds
		}
	}
	refs := make([]map[string]string, 0, len(rec.Request.References))
	for _, ref := range rec.Request.References {
		if strings.TrimSpace(ref.URL) == "" {
			continue
		}
		refs = append(refs, map[string]string{
			"type": ref.Type,
			"url":  ref.URL,
		})
	}
	return map[string]any{
		"resolution":      rec.Request.Resolution,
		"aspectRatio":     rec.Request.AspectRatio,
		"durationSeconds": durationSec,
		"references":      refs,
		"userNote":        rec.Request.UserNote,
	}
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	rec, err := s.generation.Record(r.PathValue("id"))
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	if rec.Run.OwnerID != userID {
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this run")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":    rec.Run,
		"scenes": rec.Scenes,
		"meta":   runMetaPayload(rec),
	})
}

func (s *Server) handleListProjectRuns(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	projectID := r.PathValue("id")
	records, err := s.generation.ListByProject(projectID, userID)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	latestRunID := ""
	if s.projects != nil {
		if p, pErr := s.projects.Get(r.Context(), userID, projectID); pErr == nil {
			latestRunID = p.LatestRunID
		}
	}
	out := make([]map[string]any, 0, 1)
	if rec, ok := pickSingleProjectRun(records, latestRunID); ok {
		out = append(out, map[string]any{
			"run":    rec.Run,
			"scenes": rec.Scenes,
			"meta":   runMetaPayload(rec),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

const videoRetentionDuration = 7 * 24 * time.Hour

func firstSucceededVideoURL(scenes []domain.GenerationScene) string {
	for _, sc := range scenes {
		if sc.Status == domain.SceneSucceeded && strings.TrimSpace(sc.OutputURI) != "" {
			return sc.OutputURI
		}
	}
	return ""
}

func (s *Server) handleListVideos(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	projects, err := s.projects.ListByOwner(r.Context(), userID, "", q)
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to load videos")
		return
	}

	type fetchResult struct {
		project domain.Project
		records []generation.RunRecord
		err     error
	}
	results := make([]fetchResult, len(projects))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, p := range projects {
		results[i].project = p
		if p.LatestRunID == "" && p.Status == domain.ProjectDraft {
			continue
		}
		wg.Add(1)
		go func(idx int, proj domain.Project) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			recs, listErr := s.generation.ListByProject(proj.ID, userID)
			results[idx].records = recs
			results[idx].err = listErr
		}(i, p)
	}
	wg.Wait()

	now := s.now().UTC()
	type videoEntry struct {
		createdAt time.Time
		id        string
		payload   map[string]any
	}
	entries := make([]videoEntry, 0)
	drafts := make([]map[string]any, 0)
	for _, res := range results {
		p := res.project
		var rec generation.RunRecord
		var ok bool
		if res.err == nil {
			rec, ok = pickSingleProjectRun(res.records, p.LatestRunID)
		}
		if !ok {
			drafts = append(drafts, map[string]any{
				"id":                 p.ID,
				"productTitle":       p.ProductTitle,
				"thumbnailUrl":       p.ThumbnailURL,
				"latestPlanRevision": p.LatestPlanRevision,
				"status":             p.Status,
				"updatedAt":          p.UpdatedAt,
			})
			continue
		}
		meta := runMetaPayload(rec)
		expiresAt := rec.Run.CreatedAt.UTC().Add(videoRetentionDuration)
		entries = append(entries, videoEntry{
			createdAt: rec.Run.CreatedAt,
			id:        rec.Run.ID,
			payload: map[string]any{
				"id":              rec.Run.ID,
				"projectId":       p.ID,
				"projectTitle":    p.ProductTitle,
				"thumbnailUrl":    p.ThumbnailURL,
				"planRevision":    rec.Run.PlanRevision,
				"status":          rec.Run.Status,
				"videoUrl":        firstSucceededVideoURL(rec.Scenes),
				"resolution":      meta["resolution"],
				"aspectRatio":     meta["aspectRatio"],
				"durationSeconds": meta["durationSeconds"],
				"actualSatang":    rec.Run.Actual,
				"estimateSatang":  rec.Run.Estimate,
				"userNote":        meta["userNote"],
				"createdAt":       rec.Run.CreatedAt,
				"expiresAt":       expiresAt.Format(time.RFC3339),
				"expired":         now.After(expiresAt),
				"run":             rec.Run,
				"scenes":          rec.Scenes,
				"meta":            meta,
			},
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].createdAt.Equal(entries[j].createdAt) {
			return entries[i].id > entries[j].id
		}
		return entries[i].createdAt.After(entries[j].createdAt)
	})
	videos := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		videos = append(videos, e.payload)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"videos": videos,
		"drafts": drafts,
	})
}

func (s *Server) handleUpdateRunNote(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req struct {
		UserNote string `json:"userNote"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	rec, err := s.generation.UpdateNote(r.Context(), r.PathValue("id"), userID, req.UserNote)
	if err != nil {
		writeGenerationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":    rec.Run,
		"scenes": rec.Scenes,
		"meta":   runMetaPayload(rec),
	})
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
	rec, err := s.generation.Record(run.ID)
	if err != nil {
		scenes, _ := s.generation.Scenes(run.ID)
		writeJSON(w, http.StatusOK, map[string]any{"run": run, "scenes": scenes})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":    rec.Run,
		"scenes": rec.Scenes,
		"meta":   runMetaPayload(rec),
	})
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
	case errors.Is(err, generation.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this run")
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
