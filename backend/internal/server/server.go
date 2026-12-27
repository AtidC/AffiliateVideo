package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type Server struct {
	mux        *http.ServeMux
	prompts    *prompt.Service
	ledger     wallet.Store
	generation *generation.Service
	uploader   video.Uploader
	logger     *slog.Logger
	projects   *project.Service
	characters *character.Service
	now        func() time.Time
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
		mux:        http.NewServeMux(),
		prompts:    c,
		ledger:     ledger,
		generation: generationService,
		logger:     logger,
		projects:   project.NewService(nil),
		characters: character.NewService(nil),
		now:        time.Now,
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

func (s *Server) Handler() http.Handler {
	return requestLoggingMiddleware(corsMiddleware(s.mux), s.logger)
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

	s.mux.HandleFunc("POST /v1/projects/{id}/generation-runs", s.handleCreateGenerationRun)
	s.mux.HandleFunc("GET /v1/projects/{id}/generation-runs", s.handleListProjectRuns)
	s.mux.HandleFunc("GET /v1/projects/{id}/estimate", s.handleEstimate)
	s.mux.HandleFunc("GET /v1/generation-runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/sync", s.handleSyncRun)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/scenes/{sceneId}/retry", s.handleRetryScene)
	s.mux.HandleFunc("POST /v1/uploads/image", s.handleCreateImageUploadURL)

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
	report, err := s.prompts.CheckPromptQA(r.Context(), r.PathValue("id"), req.Revision)
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

type generatePromptRequest struct {
	ProductTitle      string   `json:"productTitle"`
	ProductFacts      []string `json:"productFacts"`
	Unknowns          []string `json:"unknowns"`
	Brief             string   `json:"brief"`
	Format            string   `json:"format"`
	Character         string   `json:"character"`
	ProductImages     []string `json:"productImages"`
	DurationSeconds   int      `json:"durationSeconds"`
	CharacterImageURL string   `json:"characterImageUrl"`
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
	plan, err := s.prompts.Generate(r.Context(), projectID, llm.PromptRequest{
		ProductTitle:      req.ProductTitle,
		ProductFacts:      req.ProductFacts,
		Unknowns:          req.Unknowns,
		Brief:             req.Brief,
		Format:            req.Format,
		Character:         req.Character,
		ProductImages:     req.ProductImages,
		DurationSeconds:   req.DurationSeconds,
		CharacterImageURL: req.CharacterImageURL,
	})
	if err != nil {
		writePromptError(w, r, err)
		return
	}
	// Best-effort: keep the project's latest plan revision in sync when the
	// project exists and belongs to this user.
	s.syncProjectLatest(r.Context(), r.Header.Get("X-User-ID"), projectID, plan.Revision, "", "")
	writeJSON(w, http.StatusCreated, plan)
}

type refineRequest struct {
	Feedback          string   `json:"feedback"`
	ProductImages     []string `json:"productImages"`
	CharacterImageURL string   `json:"characterImageUrl"`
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
	plan, err := s.prompts.RefineWithMedia(r.Context(), projectID, req.Feedback, req.ProductImages, req.CharacterImageURL)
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
	plan, err := s.prompts.Plan(projectID, revision)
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
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "prompt provider is not configured")
	case errors.Is(err, llm.ErrInvalidOutput):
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
