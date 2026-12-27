package statestore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
)

// D1GenerationStore implements generation.Store over the Worker state API
// (/state/run, /state/run/update, /state/run/by-key).
type D1GenerationStore struct {
	Ledger *D1Ledger
}

func NewD1GenerationStore(baseURL, token string) *D1GenerationStore {
	return &D1GenerationStore{Ledger: NewD1Ledger(baseURL, token)}
}

func (s *D1GenerationStore) Save(rec generation.RunRecord) error {
	return s.post(context.Background(), "/run", rec)
}

func (s *D1GenerationStore) Update(rec generation.RunRecord) error {
	return s.post(context.Background(), "/run/update", rec)
}

func (s *D1GenerationStore) post(ctx context.Context, path string, rec generation.RunRecord) error {
	body := map[string]any{
		"run":        rec.Run,
		"scenes":     rec.Scenes,
		"request":    rec.Request,
		"outstanding": int64(rec.Outstanding),
		"reconciled":  int64(rec.ReconciledActual),
	}
	if _, err := s.Ledger.do(ctx, http.MethodPost, path, body); err != nil {
		return translateStateErr(err)
	}
	return nil
}

func (s *D1GenerationStore) Get(runID string) (generation.RunRecord, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, "/run?id="+url.QueryEscape(runID), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return generation.RunRecord{}, generation.ErrNotFound
		}
		return generation.RunRecord{}, err
	}
	return decodeRunRecord(raw)
}

func (s *D1GenerationStore) GetByKey(idempotencyKey string) (generation.RunRecord, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, "/run/by-key?key="+url.QueryEscape(idempotencyKey), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return generation.RunRecord{}, generation.ErrNotFound
		}
		return generation.RunRecord{}, err
	}
	var keyed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &keyed); err != nil {
		return generation.RunRecord{}, err
	}
	return s.Get(keyed.ID)
}

func (s *D1GenerationStore) ListByProject(projectID string) ([]generation.RunRecord, error) {
	raw, err := s.Ledger.do(context.Background(), http.MethodGet, "/runs?projectId="+url.QueryEscape(projectID), nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Runs []json.RawMessage `json:"runs"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	out := make([]generation.RunRecord, 0, len(payload.Runs))
	for _, entry := range payload.Runs {
		rec, err := decodeRunRecord(entry)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

func decodeRunRecord(raw []byte) (generation.RunRecord, error) {
	var payload struct {
		Run         domain.GenerationRun     `json:"run"`
		Scenes      []domain.GenerationScene `json:"scenes"`
		Request     generation.ConfirmRequest `json:"request"`
		Outstanding int64                    `json:"outstanding"`
		Reconciled  int64                    `json:"reconciled"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return generation.RunRecord{}, err
	}
	if payload.Run.ID == "" {
		return generation.RunRecord{}, fmt.Errorf("state: run payload missing id")
	}
	return generation.RunRecord{
		Run:              payload.Run,
		Scenes:           payload.Scenes,
		Request:          payload.Request,
		Outstanding:      domain.Satang(payload.Outstanding),
		ReconciledActual: domain.Satang(payload.Reconciled),
	}, nil
}
