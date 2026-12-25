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
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
)



// D1CreativeStore implements creative.Store over the Worker state API
// (/state/plan, /state/plan/approve, /state/components, /state/component-history).
type D1CreativeStore struct {
	Ledger *D1Ledger
}

func NewD1CreativeStore(baseURL, token string) *D1CreativeStore {
	return &D1CreativeStore{Ledger: NewD1Ledger(baseURL, token)}
}

func (s *D1CreativeStore) SavePlan(plan domain.CreativePlan, components []domain.CreativeComponent) error {
	comps := make([]map[string]any, 0, len(components))
	for _, c := range components {
		comps = append(comps, map[string]any{
			"kind":      c.Kind,
			"version":   c.Version,
			"content":   c.Content,
			"updatedAt": c.UpdatedAt.Format(time.RFC3339),
		})
	}
	body := map[string]any{
		"plan":       plan,
		"components": comps,
	}
	if _, err := s.Ledger.do(context.Background(), http.MethodPost, "/plan", body); err != nil {
		return err
	}
	return nil
}

func (s *D1CreativeStore) Plan(projectID string, revision int) (domain.CreativePlan, error) {
	path := fmt.Sprintf("/plan?projectId=%s&revision=%d", url.QueryEscape(projectID), revision)
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.CreativePlan{}, creative.ErrNotFound
		}
		return domain.CreativePlan{}, err
	}
	var plan domain.CreativePlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return domain.CreativePlan{}, err
	}
	return plan, nil
}

func (s *D1CreativeStore) ApprovePlan(projectID string) (domain.CreativePlan, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodPost, "/plan/approve", map[string]any{"projectId": projectID})
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.CreativePlan{}, creative.ErrNotFound
		}
		return domain.CreativePlan{}, err
	}
	var plan domain.CreativePlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return domain.CreativePlan{}, err
	}
	return plan, nil
}

func (s *D1CreativeStore) Components(projectID string) ([]domain.CreativeComponent, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, "/components?projectId="+url.QueryEscape(projectID), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return nil, creative.ErrNotFound
		}
		return nil, err
	}
	var out struct {
		Components []struct {
			Kind      string `json:"kind"`
			Version   int    `json:"version"`
			Content   string `json:"content"`
			UpdatedAt string `json:"updatedAt"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	components := make([]domain.CreativeComponent, 0, len(out.Components))
	for _, c := range out.Components {
		updated, _ := time.Parse(time.RFC3339, c.UpdatedAt)
		components = append(components, domain.CreativeComponent{
			ID:        projectID + ":" + c.Kind,
			ProjectID: projectID,
			Kind:      c.Kind,
			Version:   c.Version,
			Content:   c.Content,
			UpdatedAt: updated,
		})
	}
	return components, nil
}

func (s *D1CreativeStore) ComponentHistory(projectID, kind string) ([]domain.CreativeComponent, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, fmt.Sprintf("/component-history?projectId=%s&kind=%s", url.QueryEscape(projectID), url.QueryEscape(kind)), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return nil, creative.ErrNotFound
		}
		return nil, err
	}
	var out struct {
		Components []struct {
			Kind      string `json:"kind"`
			Version   int    `json:"version"`
			Content   string `json:"content"`
			UpdatedAt string `json:"updatedAt"`
		} `json:"components"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	components := make([]domain.CreativeComponent, 0, len(out.Components))
	for _, c := range out.Components {
		updated, _ := time.Parse(time.RFC3339, c.UpdatedAt)
		components = append(components, domain.CreativeComponent{
			ID:        projectID + ":" + c.Kind,
			ProjectID: projectID,
			Kind:      c.Kind,
			Version:   c.Version,
			Content:   c.Content,
			UpdatedAt: updated,
		})
	}
	return components, nil
}
