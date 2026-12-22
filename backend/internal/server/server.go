package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

type Server struct {
	mux        *http.ServeMux
	creative   *creative.Service
	ledger     wallet.Store
	generation *generation.Service
}

func New() *Server {
	return NewWithServices(
		creative.NewService(llm.NewOpenAICompatClient("", "", "")),
		wallet.NewLedger(),
		video.StubGenerator{},
		pricing.Config{Version: "dev", THBPerSecond: 700},
	)
}

func NewWithCreative(c *creative.Service) *Server {
	return NewWithServices(c, wallet.NewLedger(), video.StubGenerator{}, pricing.Config{Version: "dev", THBPerSecond: 700})
}

func NewWithServices(c *creative.Service, ledger wallet.Store, gen video.Generator, cfg pricing.Config) *Server {
	s := &Server{
		mux:        http.NewServeMux(),
		creative:   c,
		ledger:     ledger,
		generation: generation.NewService(ledger, gen, cfg),
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler { return corsMiddleware(s.mux) }

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("POST /v1/projects/{id}/creative-preview", s.handleCreativePreview)
	s.mux.HandleFunc("GET /v1/projects/{id}/creative-plans/{revision}", s.handleGetPlan)
	s.mux.HandleFunc("PATCH /v1/projects/{id}/creative-components/{componentId}", s.handleEditComponent)
	s.mux.HandleFunc("GET /v1/projects/{id}/creative-components", s.handleListComponents)
	s.mux.HandleFunc("POST /v1/projects/{id}/approve", s.handleApprove)

	s.mux.HandleFunc("GET /v1/wallet", s.handleGetWallet)
	s.mux.HandleFunc("GET /v1/wallet/transactions", s.handleWalletTransactions)
	s.mux.HandleFunc("POST /v1/wallet/topups", s.handleTopup)

	s.mux.HandleFunc("POST /v1/projects/{id}/confirm-and-generate", s.handleConfirmAndGenerate)
	s.mux.HandleFunc("GET /v1/generation-runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/poll", s.handlePollRun)
	s.mux.HandleFunc("POST /v1/generation-runs/{id}/scenes/{sceneId}/retry", s.handleRetryScene)
}

type creativePreviewRequest struct {
	ProductTitle  string   `json:"productTitle"`
	ProductFacts  []string `json:"productFacts"`
	Unknowns      []string `json:"unknowns"`
	Brief         string   `json:"brief"`
	Format        string   `json:"format"`
	Character     string   `json:"character"`
	ProductImages []string `json:"productImages"`
}

func (s *Server) handleCreativePreview(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var req creativePreviewRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.ProductTitle) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "productTitle is required")
		return
	}
	plan, err := s.creative.Generate(r.Context(), projectID, llm.CreativeRequest{
		ProductTitle:  req.ProductTitle,
		ProductFacts:  req.ProductFacts,
		Unknowns:      req.Unknowns,
		Brief:         req.Brief,
		Format:        req.Format,
		Character:     req.Character,
		ProductImages: req.ProductImages,
	})
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (s *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	revision, err := strconv.Atoi(r.PathValue("revision"))
	if err != nil || revision < 1 {
		writeError(w, http.StatusBadRequest, "invalid_request", "revision must be a positive integer")
		return
	}
	plan, err := s.creative.Plan(projectID, revision)
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

type editComponentRequest struct {
	Content         string `json:"content"`
	ExpectedVersion int    `json:"expectedVersion"`
}

func (s *Server) handleEditComponent(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	componentID := r.PathValue("componentId")
	var req editComponentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	plan, component, err := s.creative.EditComponent(projectID, componentID, req.Content, req.ExpectedVersion)
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"component": component,
	})
}

func (s *Server) handleListComponents(w http.ResponseWriter, r *http.Request) {
	components, err := s.creative.Components(r.PathValue("id"))
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"components": components})
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	plan, err := s.creative.Approve(r.PathValue("id"))
	if err != nil {
		writeCreativeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func writeCreativeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, llm.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "creative provider is not configured")
	case errors.Is(err, llm.ErrInvalidOutput):
		writeError(w, http.StatusBadGateway, "invalid_creative_output", "creative provider returned an invalid plan")
	case errors.Is(err, creative.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, creative.ErrVersionConflict):
		writeError(w, http.StatusConflict, "version_conflict", "component version is stale")
	case errors.Is(err, creative.ErrInvalidEdit):
		writeError(w, http.StatusUnprocessableEntity, "invalid_edit", "component edit is not allowed")
	default:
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
