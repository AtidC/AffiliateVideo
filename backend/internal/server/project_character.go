package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
)

// --- Projects ---

type createProjectRequest struct {
	ProductURL      string   `json:"productUrl"`
	ProductTitle    string   `json:"productTitle"`
	ProductImage    string   `json:"productImage"`
	ReferenceImages []string `json:"referenceImages"`
	Brief           string   `json:"brief"`
	Format          string   `json:"format"`
	CharacterID     string   `json:"characterId"`
	VoiceAudioURL   string   `json:"voiceAudioUrl"`
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req createProjectRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	p, err := s.projects.Create(r.Context(), userID, project.CreateInput{
		ProductURL:      req.ProductURL,
		ProductTitle:    req.ProductTitle,
		ProductImage:    req.ProductImage,
		ReferenceImages: req.ReferenceImages,
		Brief:           req.Brief,
		Format:          req.Format,
		CharacterID:     req.CharacterID,
		VoiceAudioURL:   req.VoiceAudioURL,
	})
	if err != nil {
		writeProjectError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	projects, err := s.projects.ListByOwner(r.Context(), userID, r.URL.Query().Get("status"), r.URL.Query().Get("q"))
	if err != nil {
		writeProjectError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	p, err := s.projects.Get(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		writeProjectError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

type updateProjectRequest struct {
	ReferenceImages *[]string `json:"referenceImages,omitempty"`
	VoiceAudioURL   *string   `json:"voiceAudioUrl,omitempty"`
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req updateProjectRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	p, err := s.projects.Update(r.Context(), userID, r.PathValue("id"), req.ReferenceImages, req.VoiceAudioURL)
	if err != nil {
		writeProjectError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func writeProjectError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, project.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "project not found")
	case errors.Is(err, project.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this project")
	case errors.Is(err, project.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

// --- Character-Only Library (AGENTS.md §3.9) ---

type createCharacterRequest struct {
	Name            string `json:"name"`
	SourceURI       string `json:"sourceUri"`
	VoiceAudioURI   string `json:"voiceAudioUri"`
	ConsentAccepted bool   `json:"consentAccepted"`
	ConsentVersion  string `json:"consentVersion"`
}

func (s *Server) handleCreateCharacter(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req createCharacterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	c, err := s.characters.Create(r.Context(), userID, character.CreateInput{
		Name:              req.Name,
		SourceURI:         req.SourceURI,
		VoiceAudioURI:     req.VoiceAudioURI,
		ConsentAccepted:   req.ConsentAccepted,
		ConsentVersion:    req.ConsentVersion,
		ConsentAcceptedAt: s.now(),
	})
	if err != nil {
		writeCharacterError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleListCharacters(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	characters, err := s.characters.ListByOwner(r.Context(), userID)
	if err != nil {
		writeCharacterError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"characters": characters})
}

func (s *Server) handleGetCharacter(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	c, err := s.characters.Get(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		writeCharacterError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type renameCharacterRequest struct {
	Name          *string `json:"name,omitempty"`
	VoiceAudioURI *string `json:"voiceAudioUri,omitempty"`
}

func (s *Server) handleRenameCharacter(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	var req renameCharacterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	c, err := s.characters.Update(r.Context(), userID, r.PathValue("id"), req.Name, req.VoiceAudioURI)
	if err != nil {
		writeCharacterError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteCharacter(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if err := s.characters.Delete(r.Context(), userID, r.PathValue("id")); err != nil {
		writeCharacterError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func writeCharacterError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, character.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "character not found")
	case errors.Is(err, character.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "you do not have access to this character")
	case errors.Is(err, character.ErrConsentRequired):
		writeError(w, http.StatusUnprocessableEntity, "consent_required", "explicit face consent is required")
	case errors.Is(err, character.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	default:
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
	}
}

// projectStatusForRun maps a run status to the project status it implies.
func projectStatusForRun(status domain.RunStatus) domain.ProjectStatus {
	switch status {
	case domain.RunSucceeded:
		return domain.ProjectCompleted
	case domain.RunFailed, domain.RunCancelled, domain.RunReconciliationRequired:
		return domain.ProjectFailed
	default:
		return domain.ProjectGenerating
	}
}

// syncProjectLatest is a best-effort helper: it updates the project's latest
// pointers only when the project exists and belongs to the user.
func (s *Server) syncProjectLatest(ctx context.Context, userID, projectID string, latestPlanRevision int, latestRunID string, status domain.ProjectStatus) {
	if s.projects == nil || strings.TrimSpace(userID) == "" || strings.TrimSpace(projectID) == "" {
		return
	}
	if _, err := s.projects.Get(ctx, userID, projectID); err != nil {
		// Project missing or not owned by this user: skip silently.
		return
	}
	_, _ = s.projects.UpdateLatest(ctx, userID, projectID, latestPlanRevision, latestRunID, status)
}
