package statestore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
)

// D1ProjectStore implements project.Store over the Worker state API
// (/state/project, /state/projects).
type D1ProjectStore struct {
	Ledger *D1Ledger
}

func NewD1ProjectStore(baseURL, token string) *D1ProjectStore {
	return &D1ProjectStore{Ledger: NewD1Ledger(baseURL, token)}
}

func (s *D1ProjectStore) Save(ctx context.Context, p domain.Project) error {
	body := map[string]any{
		"id":               p.ID,
		"ownerId":          p.OwnerID,
		"productUrl":       p.ProductURL,
		"productTitle":     p.ProductTitle,
		"thumbnailUrl":     p.ThumbnailURL,
		"referenceImages":  p.ReferenceImages,
		"brief":            p.Brief,
		"format":           p.Format,
		"characterId":      p.CharacterID,
		"status":           string(p.Status),
		"latestPlanRevision": p.LatestPlanRevision,
		"latestRunId":      p.LatestRunID,
		"createdAt":        p.CreatedAt.Format(time.RFC3339),
		"updatedAt":        p.UpdatedAt.Format(time.RFC3339),
	}
	if _, err := s.Ledger.do(ctx, http.MethodPost, "/project", body); err != nil {
		return err
	}
	return nil
}

func (s *D1ProjectStore) Get(ctx context.Context, id string) (domain.Project, error) {
	raw, err := s.Ledger.do(ctx, http.MethodGet, "/project?id="+url.QueryEscape(id), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.Project{}, project.ErrNotFound
		}
		return domain.Project{}, err
	}
	return decodeProject(raw)
}

func (s *D1ProjectStore) ListByOwner(ctx context.Context, ownerID, status, query string) ([]domain.Project, error) {
	path := fmt.Sprintf("/projects?ownerId=%s", url.QueryEscape(ownerID))
	if status != "" {
		path += "&status=" + url.QueryEscape(status)
	}
	if query != "" {
		path += "&q=" + url.QueryEscape(query)
	}
	raw, err := s.Ledger.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	projects := make([]domain.Project, 0, len(out.Projects))
	for _, raw := range out.Projects {
		p, err := decodeProject(raw)
		if err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, nil
}

func decodeProject(raw []byte) (domain.Project, error) {
	var p domain.Project
	if err := json.Unmarshal(raw, &p); err != nil {
		return domain.Project{}, err
	}
	if p.ID == "" {
		return domain.Project{}, fmt.Errorf("state: project payload missing id")
	}
	return p, nil
}
