package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type Server struct {
	mux                *http.ServeMux
	prompts            *prompt.Service
	ledger             wallet.Store
	generation         *generation.Service
	uploader           video.Uploader
	logger             *slog.Logger
	projects           *project.Service
	characters         *character.Service
	payments           *payment.Service
	authVerifier       TokenVerifier
	llmLimiter         *DailyRateLimiter
	maxLoggedBodyBytes int
	paidMu             sync.RWMutex
	paidUsers          map[string]bool
	now                func() time.Time
}

func New() *Server {
	return NewWithServices(
		prompt.NewService(llm.NewOpenAICompatClient("", "", "")),
		wallet.NewLedger(),
		video.StubGenerator{},
		pricing.Config{Version: "dev", THBPerSecond: 700},
	)
}

func NewWithPrompts(c *prompt.Service) *Server {
	return NewWithServices(c, wallet.NewLedger(), video.StubGenerator{}, pricing.Config{Version: "dev", THBPerSecond: 700})
}

func NewWithServices(c *prompt.Service, ledger wallet.Store, gen video.Generator, cfg pricing.Config) *Server {
	return NewWithServicesAndLogger(
		c,
		ledger,
		gen,
		cfg,
		slog.New(slog.NewJSONHandler(os.Stdout, nil)),
	)
}

func NewWithServicesAndLogger(
	c *prompt.Service,
	ledger wallet.Store,
	gen video.Generator,
	cfg pricing.Config,
	logger *slog.Logger,
) *Server {
	return NewWithFullServices(c, ledger, gen, cfg, generation.NewService(ledger, gen, cfg), logger)
}

// NewWithFullServices builds the server with an explicitly constructed
// generation.Service (e.g. backed by a D1 store). Existing constructors keep
// their behavior for compatibility.
func NewWithFullServices(
	c *prompt.Service,
	ledger wallet.Store,
	gen video.Generator,
	cfg pricing.Config,
	generationService *generation.Service,
	logger *slog.Logger,
) *Server {
	s := &Server{
		mux:                http.NewServeMux(),
		prompts:            c,
		ledger:             ledger,
		generation:         generationService,
		logger:             logger,
		projects:           project.NewService(nil),
		characters:         character.NewService(nil),
		maxLoggedBodyBytes: defaultMaxLoggedBodyBytes,
		paidUsers:          map[string]bool{},
		now:                time.Now,
	}
	if u, ok := gen.(video.Uploader); ok {
		s.uploader = u
	}
	s.routes()
	return s
}

// SetDomainServices wires D1-backed project/character services (ADR-05).
func (s *Server) SetDomainServices(projects *project.Service, characters *character.Service) {
	if projects != nil {
		s.projects = projects
	}
	if characters != nil {
		s.characters = characters
	}
}

// SetAuthVerifier enables Bearer ID token verification (e.g. Firebase Auth).
func (s *Server) SetAuthVerifier(v TokenVerifier) {
	s.authVerifier = v
}

// SetPaymentService enables Omise PromptPay top-ups and disables direct mock top-ups.
func (s *Server) SetPaymentService(p *payment.Service) {
	s.payments = p
}

// SetLLMRateLimiter configures per-user daily quotas for LLM endpoints
// (0 disables the corresponding limit).
func (s *Server) SetLLMRateLimiter(freeLimit, paidLimit int) {
	if freeLimit <= 0 && paidLimit <= 0 {
		s.llmLimiter = nil
		return
	}
	s.llmLimiter = NewDailyRateLimiter(freeLimit, paidLimit)
}

// SetMaxLoggedBodyBytes caps logged request/response body sizes (0 disables
// body logging; negative values are ignored).
func (s *Server) SetMaxLoggedBodyBytes(n int) {
	if n < 0 {
		return
	}
	s.maxLoggedBodyBytes = n
}

func (s *Server) markUserPaid(userID string) {
	if strings.TrimSpace(userID) == "" {
		return
	}
	s.paidMu.Lock()
	if s.paidUsers == nil {
		s.paidUsers = map[string]bool{}
	}
	s.paidUsers[userID] = true
	s.paidMu.Unlock()
}

func (s *Server) isPaidUser(ctx context.Context, userID string) bool {
	if strings.TrimSpace(userID) == "" {
		return false
	}
	s.paidMu.RLock()
	cached := s.paidUsers[userID]
	s.paidMu.RUnlock()
	if cached {
		return true
	}
	if s.ledger == nil {
		return false
	}
	if bal, err := s.ledger.Wallet(ctx, userID); err == nil && (bal.Available > 0 || bal.Reserved > 0) {
		s.markUserPaid(userID)
		return true
	}
	if entries, err := s.ledger.Entries(ctx, userID); err == nil {
		for _, e := range entries {
			if e.Type == domain.LedgerTopup {
				s.markUserPaid(userID)
				return true
			}
		}
	}
	return false
}

// checkLLMRateLimit enforces daily LLM quotas and sets rate-limit headers.
// Returns true when the request is allowed to proceed.
func (s *Server) checkLLMRateLimit(w http.ResponseWriter, r *http.Request) bool {
	if s.llmLimiter == nil {
		return true
	}
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		return true
	}
	allowed, remaining, limit := s.llmLimiter.Allow(userID, s.isPaidUser(r.Context(), userID))
	if limit > 0 {
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
	}
	if !allowed {
		writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "ใช้งาน AI ครบโควตาประจำวันแล้ว กรุณาลองใหม่วันพรุ่งนี้ หรือเติมเงินเพื่อเพิ่มโควตา")
		return false
	}
	return true
}

func (s *Server) Handler() http.Handler {
	return requestLoggingMiddlewareWithLimit(corsMiddleware(s.authMiddleware(s.mux)), s.logger, s.maxLoggedBodyBytes)
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("POST /v1/projects/{id}/prompt", s.handleGeneratePrompt)
	s.mux.HandleFunc("POST /v1/projects/{id}/prompt/refine", s.handleRefinePrompt)
	s.mux.HandleFunc("GET /v1/projects/{id}/prompts/{revision}", s.handleGetPrompt)
	s.mux.HandleFunc("PATCH /v1/projects/{id}/prompt/components/{componentId}", s.handleEditPromptComponent)
	s.mux.HandleFunc("GET /v1/projects/{id}/prompt/components", s.handleListPromptComponents)
	s.mux.HandleFunc("POST /v1/projects/{id}/prompt/qa-check", s.handlePromptQACheck)

	s.mux.HandleFunc("GET /v1/wallet", s.handleGetWallet)
	s.mux.HandleFunc("GET /v1/wallet/transactions", s.handleWalletTransactions)
	s.mux.HandleFunc("POST /v1/wallet/topups", s.handleTopup)
	s.mux.HandleFunc("POST /v1/payments/promptpay", s.handleCreatePromptPay)
	s.mux.HandleFunc("GET /v1/payments/{id}", s.handleGetPayment)
	s.mux.HandleFunc("POST /v1/payments/{id}/simulate", s.handleSimulatePayment)
	s.mux.HandleFunc("POST /v1/webhooks/omise", s.handleOmiseWebhook)

	s.mux.HandleFunc("POST /v1/projects/{id}/generation-runs", s.handleCreateGenerationRun)
	s.mux.HandleFunc("GET /v1/projects/{id}/generation-runs", s.handleListProjectRuns)
	s.mux.HandleFunc("GET /v1/projects/{id}/estimate", s.handleEstimate)
	s.mux.HandleFunc("GET /v1/generation-runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("PATCH /v1/generation-runs/{id}", s.handleUpdateRunNote)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/sync", s.handleSyncRun)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/scenes/{sceneId}/retry", s.handleRetryScene)
	s.mux.HandleFunc("POST /v1/uploads/image", s.handleCreateImageUploadURL)
	s.mux.HandleFunc("POST /v1/uploads/video", s.handleCreateVideoUploadURL)
	s.mux.HandleFunc("POST /v1/uploads/audio", s.handleCreateAudioUploadURL)
	s.mux.HandleFunc("POST /v1/editor/export", s.handleExportEditorVideo)

	s.mux.HandleFunc("GET /v1/videos", s.handleListVideos)
	s.mux.HandleFunc("POST /v1/projects", s.handleCreateProject)
	s.mux.HandleFunc("GET /v1/projects", s.handleListProjects)
	s.mux.HandleFunc("GET /v1/projects/{id}", s.handleGetProject)
	s.mux.HandleFunc("PATCH /v1/projects/{id}", s.handleUpdateProject)
	s.mux.HandleFunc("GET /v1/characters", s.handleListCharacters)
	s.mux.HandleFunc("POST /v1/characters", s.handleCreateCharacter)
	s.mux.HandleFunc("GET /v1/characters/{id}", s.handleGetCharacter)
	s.mux.HandleFunc("PATCH /v1/characters/{id}", s.handleRenameCharacter)
	s.mux.HandleFunc("DELETE /v1/characters/{id}", s.handleDeleteCharacter)
}

type createUploadURLRequest struct {
	ContentType string `json:"contentType"`
}

// handleCreateImageUploadURL hands out a presigned upload URL so the client
// can push the file straight to provider storage. The server never stores
// the image; the client later references the returned publicUrl.
func (s *Server) handleCreateImageUploadURL(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.uploader == nil {
		writeError(w, http.StatusNotImplemented, "upload_not_supported", "provider นี้ยังไม่รองรับการอัปโหลดรูป")
		return
	}
	var req createUploadURLRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.ContentType) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "contentType is required")
		return
	}
	upload, err := s.uploader.CreateUploadURL(r.Context(), req.ContentType)
	if err != nil {
		logger.RecordError(r.Context(), err)
		if errors.Is(err, video.ErrNotConfigured) || errors.Is(err, video.ErrUploadUnsupported) {
			writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Higgsfield (HF_API_KEY_ID/HF_API_KEY_SECRET) จึงยัง upload รูปไม่ได้")
			return
		}
		if errors.Is(err, video.ErrUnsupported) {
			writeError(w, http.StatusBadRequest, "unsupported_content_type", "file type is not supported")
			return
		}
		writeError(w, http.StatusBadGateway, "provider_error", "can't get upload URL")
		return
	}
	writeJSON(w, http.StatusOK, upload)
}

// handleCreateVideoUploadURL hands out a presigned upload URL for reference
// video files (MP4 only, matching Higgsfield's upload spec).
func (s *Server) handleCreateVideoUploadURL(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.uploader == nil {
		writeError(w, http.StatusNotImplemented, "upload_not_supported", "provider นี้ยังไม่รองรับการอัปโหลดวิดีโอ")
		return
	}
	var req createUploadURLRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	ct := strings.ToLower(strings.TrimSpace(req.ContentType))
	if ct != "video/mp4" {
		writeError(w, http.StatusBadRequest, "unsupported_content_type", "รองรับเฉพาะไฟล์วิดีโอ MP4 (video/mp4)")
		return
	}
	upload, err := s.uploader.CreateUploadURL(r.Context(), ct)
	if err != nil {
		logger.RecordError(r.Context(), err)
		if errors.Is(err, video.ErrNotConfigured) || errors.Is(err, video.ErrUploadUnsupported) {
			writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Higgsfield (HF_API_KEY_ID/HF_API_KEY_SECRET) จึงยัง upload วิดีโอไม่ได้")
			return
		}
		if errors.Is(err, video.ErrUnsupported) {
			writeError(w, http.StatusBadRequest, "unsupported_content_type", "file type is not supported")
			return
		}
		writeError(w, http.StatusBadGateway, "provider_error", "can't get upload URL")
		return
	}
	writeJSON(w, http.StatusOK, upload)
}

// handleCreateAudioUploadURL hands out a presigned upload URL for voice
// reference audio files (WAV only, matching Higgsfield's upload spec).
func (s *Server) handleCreateAudioUploadURL(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.uploader == nil {
		writeError(w, http.StatusNotImplemented, "upload_not_supported", "provider นี้ยังไม่รองรับการอัปโหลดเสียง")
		return
	}
	var req createUploadURLRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	ct := strings.ToLower(strings.TrimSpace(req.ContentType))
	if ct != "audio/wav" && ct != "audio/x-wav" {
		writeError(w, http.StatusBadRequest, "unsupported_content_type", "รองรับเฉพาะไฟล์เสียง WAV (audio/wav)")
		return
	}
	upload, err := s.uploader.CreateUploadURL(r.Context(), ct)
	if err != nil {
		logger.RecordError(r.Context(), err)
		if errors.Is(err, video.ErrNotConfigured) || errors.Is(err, video.ErrUploadUnsupported) {
			writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Higgsfield (HF_API_KEY_ID/HF_API_KEY_SECRET) จึงยัง upload เสียงไม่ได้")
			return
		}
		if errors.Is(err, video.ErrUnsupported) {
			writeError(w, http.StatusBadRequest, "unsupported_content_type", "file type is not supported")
			return
		}
		writeError(w, http.StatusBadGateway, "provider_error", "can't get upload URL")
		return
	}
	writeJSON(w, http.StatusOK, upload)
}

type qaCheckRequest struct {
	Revision int `json:"revision"`
}

// handlePromptQACheck runs the Layer 2 Critic LLM QA for a plan revision.
// revision 0 (or omitted) uses the latest revision.
func (s *Server) handlePromptQACheck(w http.ResponseWriter, r *http.Request) {
	var req qaCheckRequest
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
			return
		}
	}
	if !s.checkLLMRateLimit(w, r) {
		return
	}
	projectID := r.PathValue("id")
	var productImages []string
	if s.projects != nil {
		if p, err := s.projects.Get(r.Context(), r.Header.Get("X-User-ID"), projectID); err == nil {
			productImages = p.ReferenceImages
		}
	}
	report, err := s.prompts.CheckPromptQAWithImages(r.Context(), projectID, req.Revision, productImages)
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

type generatePromptRequest struct {
	ProductTitle           string                  `json:"productTitle"`
	ProductFacts           []string                `json:"productFacts"`
	Unknowns               []string                `json:"unknowns"`
	Brief                  string                  `json:"brief"`
	Format                 string                  `json:"format"`
	Character              string                  `json:"character"`
	ProductImages          []string                `json:"productImages"`
	DurationSeconds        int                     `json:"durationSeconds"`
	CharacterImageURL      string                  `json:"characterImageUrl"`
	VoiceAudioURL          string                  `json:"voiceAudioUrl"`
	SecondaryVoiceAudioURL string                  `json:"secondaryVoiceAudioUrl"`
	VoiceMode              string                  `json:"voiceMode"`
	Cast                   []domain.CastMemberSpec `json:"cast"`
	ClipAudio              *domain.ClipAudioSpec   `json:"clipAudio"`
	ProductImageEdits      []string                `json:"productImageEdits"`
	PresetID               string                  `json:"presetId"`
	Archetype              string                  `json:"archetype"`
	VideoReferences        []domain.VideoReference `json:"videoReferences"`
	SceneImageURL          string                  `json:"sceneImageUrl"`
	SceneDescription       string                  `json:"sceneDescription"`
}

func validateVideoReferencesInput(refs []domain.VideoReference) ([]llm.VideoRefSpec, error) {
	if len(refs) > 3 {
		return nil, errors.New("อัปโหลดวิดีโออ้างอิงได้สูงสุด 3 คลิป")
	}
	specs := make([]llm.VideoRefSpec, 0, len(refs))
	for _, vr := range refs {
		u := strings.TrimSpace(vr.URL)
		if u == "" {
			continue
		}
		if !strings.HasPrefix(u, "https://") {
			return nil, errors.New("video reference URL must be https")
		}
		if vr.EndSec < 0 || vr.StartSec < 0 || (vr.EndSec > 0 && vr.EndSec <= vr.StartSec) {
			return nil, errors.New("invalid video reference timeline range")
		}
		if vr.EndSec-vr.StartSec > 45.001 {
			return nil, errors.New("video reference segment must not exceed 45 seconds")
		}
		specs = append(specs, llm.VideoRefSpec{
			URL:        u,
			StartSec:   vr.StartSec,
			EndSec:     vr.EndSec,
			Purpose:    strings.TrimSpace(vr.Purpose),
			Note:       strings.TrimSpace(vr.Note),
			TimingHint: strings.TrimSpace(vr.TimingHint),
		})
	}
	return specs, nil
}

func validateProductImageEdits(edits []string) ([]string, error) {
	if len(edits) == 0 {
		return nil, nil
	}
	normalized := make([]string, len(edits))
	for i, raw := range edits {
		mode := strings.ToLower(strings.TrimSpace(raw))
		switch mode {
		case "", domain.ProductImageEditNone:
			normalized[i] = domain.ProductImageEditNone
		case domain.ProductImageEditCropHead, domain.ProductImageEditBlurFace:
			normalized[i] = mode
		default:
			return nil, errors.New("invalid productImageEdits value")
		}
	}
	return normalized, nil
}

func (s *Server) handleGeneratePrompt(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var req generatePromptRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}

	if strings.TrimSpace(req.ProductTitle) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "productTitle is required")
		return
	}
	videoSpecs, vErr := validateVideoReferencesInput(req.VideoReferences)
	if vErr != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", vErr.Error())
		return
	}
	if !domain.IsValidVoiceMode(req.VoiceMode) {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid voiceMode")
		return
	}
	if err := domain.ValidateCastAndClipAudio(req.Cast, req.ClipAudio); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	productImageEdits, editErr := validateProductImageEdits(req.ProductImageEdits)
	if editErr != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", editErr.Error())
		return
	}
	sceneImageURL := strings.TrimSpace(req.SceneImageURL)
	if sceneImageURL != "" && !strings.HasPrefix(sceneImageURL, "https://") {
		writeError(w, http.StatusBadRequest, "invalid_request", "sceneImageUrl must be https")
		return
	}
	if !s.checkLLMRateLimit(w, r) {
		return
	}
	effectiveVoiceMode := req.VoiceMode
	if domain.HasCastOrClipAudio(req.Cast, req.ClipAudio) {
		effectiveVoiceMode = domain.DeriveVoiceModeFromCast(req.Cast, req.ClipAudio)
	}
	plan, err := s.prompts.Generate(r.Context(), projectID, llm.PromptRequest{
		ProductTitle:           req.ProductTitle,
		ProductFacts:           req.ProductFacts,
		Unknowns:               req.Unknowns,
		Brief:                  req.Brief,
		Format:                 req.Format,
		Character:              req.Character,
		ProductImages:          req.ProductImages,
		DurationSeconds:        req.DurationSeconds,
		CharacterImageURL:      req.CharacterImageURL,
		VoiceAudioURL:          req.VoiceAudioURL,
		SecondaryVoiceAudioURL: req.SecondaryVoiceAudioURL,
		VoiceMode:              effectiveVoiceMode,
		Cast:                   req.Cast,
		ClipAudio:              req.ClipAudio,
		ProductImageEdits:      productImageEdits,
		PresetID:               req.PresetID,
		Archetype:              req.Archetype,
		VideoRefs:              videoSpecs,
		SceneImageURL:          sceneImageURL,
		SceneDescription:       strings.TrimSpace(req.SceneDescription),
	})
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	// Best-effort async sync: keep the project's latest plan revision in sync
	// without delaying the HTTP 201 response.
	userID := r.Header.Get("X-User-ID")
	syncCtx := context.WithoutCancel(r.Context())
	go s.syncProjectLatest(syncCtx, userID, projectID, plan.Revision, "", "")
	writeJSON(w, http.StatusCreated, plan)
}

type refineRequest struct {
	Feedback          string                   `json:"feedback"`
	ProductImages     []string                 `json:"productImages"`
	CharacterImageURL string                   `json:"characterImageUrl"`
	VoiceAudioURL     *string                  `json:"voiceAudioUrl,omitempty"`
	VideoReferences   *[]domain.VideoReference `json:"videoReferences,omitempty"`
}

func (s *Server) handleRefinePrompt(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var req refineRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Feedback) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "feedback is required")
		return
	}
	var cleanedVideoRefs []domain.VideoReference
	hasVideoOverride := req.VideoReferences != nil
	if hasVideoOverride {
		specs, vErr := validateVideoReferencesInput(*req.VideoReferences)
		if vErr != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", vErr.Error())
			return
		}
		for _, sp := range specs {
			cleanedVideoRefs = append(cleanedVideoRefs, domain.VideoReference{
				URL:        sp.URL,
				StartSec:   sp.StartSec,
				EndSec:     sp.EndSec,
				Purpose:    sp.Purpose,
				Note:       sp.Note,
				TimingHint: sp.TimingHint,
			})
		}
	}
	if !s.checkLLMRateLimit(w, r) {
		return
	}
	var plan domain.VideoPromptPlan
	var err error
	if hasVideoOverride {
		plan, err = s.prompts.RefineWithOptions(r.Context(), projectID, req.Feedback, req.ProductImages, req.CharacterImageURL, req.VoiceAudioURL, cleanedVideoRefs)
	} else {
		plan, err = s.prompts.RefineWithOptions(r.Context(), projectID, req.Feedback, req.ProductImages, req.CharacterImageURL, req.VoiceAudioURL)
	}
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	s.syncProjectLatest(r.Context(), r.Header.Get("X-User-ID"), projectID, plan.Revision, "", "")
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleGetPrompt(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	revisionRaw := r.PathValue("revision")
	// "0" and "latest" both resolve to the latest revision.
	if revisionRaw == "latest" {
		revisionRaw = "0"
	}
	revision, err := strconv.Atoi(revisionRaw)
	if err != nil || revision < 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "revision must be a non-negative integer or 'latest'")
		return
	}
	var plan domain.VideoPromptPlan
	if revision == 0 {
		plan, err = s.prompts.SyncStoryboardGrid(r.Context(), projectID)
		if err != nil && !errors.Is(err, prompt.ErrNotFound) {
			// Retry the plain store read only when the sync path failed for a
			// non-"missing plan" reason; a genuine 404 must not hit D1 twice.
			plan, err = s.prompts.Plan(projectID, revision)
		}
	} else {
		plan, err = s.prompts.Plan(projectID, revision)
	}
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type editComponentRequest struct {
	Content         string `json:"content"`
	ExpectedVersion int    `json:"expectedVersion"`
}

func (s *Server) handleEditPromptComponent(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	componentID := r.PathValue("componentId")
	var req editComponentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	plan, component, err := s.prompts.EditComponent(projectID, componentID, req.Content, req.ExpectedVersion)
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	s.syncProjectLatest(r.Context(), r.Header.Get("X-User-ID"), projectID, plan.Revision, "", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"component": component,
	})
}

func (s *Server) handleListPromptComponents(w http.ResponseWriter, r *http.Request) {
	components, err := s.prompts.Components(r.PathValue("id"))
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": components})
}

func writePromptError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, llm.ErrNotConfigured):
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "prompt provider is not configured")
	case errors.Is(err, llm.ErrInvalidOutput):
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusBadGateway, "invalid_prompt_output", "prompt provider returned an invalid plan")
	case errors.Is(err, prompt.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, prompt.ErrVersionConflict):
		writeError(w, http.StatusConflict, "version_conflict", "component version is stale")
	case errors.Is(err, prompt.ErrInvalidEdit):
		writeError(w, http.StatusUnprocessableEntity, "invalid_edit", "component edit is not allowed")
	case errors.Is(err, prompt.ErrQANotSupported):
		writeError(w, http.StatusNotImplemented, "qa_not_supported", "LLM adapter does not support prompt QA")
	default:
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
