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
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
)

// D1CharacterStore implements character.Store over the Worker state API
// (/state/character, /state/characters). The library is character-only
// (AGENTS.md §3.9).
type D1CharacterStore struct {
	Ledger *D1Ledger
}

func NewD1CharacterStore(baseURL, token string) *D1CharacterStore {
	return &D1CharacterStore{Ledger: NewD1Ledger(baseURL, token)}
}

func (s *D1CharacterStore) Save(ctx context.Context, c domain.CharacterAsset) error {
	body := map[string]any{
		"id":                c.ID,
		"ownerId":           c.OwnerID,
		"name":              c.Name,
		"sourceUri":         c.SourceURI,
		"status":            c.Status,
		"version":           c.Version,
		"consentVersion":    c.ConsentVersion,
		"consentAcceptedAt": c.ConsentAcceptedAt.Format(time.RFC3339),
		"createdAt":         c.CreatedAt.Format(time.RFC3339),
		"updatedAt":         c.UpdatedAt.Format(time.RFC3339),
	}
	if c.DeletedAt != nil {
		body["deletedAt"] = c.DeletedAt.Format(time.RFC3339)
	}
	if _, err := s.Ledger.do(ctx, http.MethodPost, "/character", body); err != nil {
		return err
	}
	return nil
}

func (s *D1CharacterStore) Get(ctx context.Context, id string) (domain.CharacterAsset, error) {
	raw, err := s.Ledger.do(ctx, http.MethodGet, "/character?id="+url.QueryEscape(id), nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.CharacterAsset{}, character.ErrNotFound
		}
		return domain.CharacterAsset{}, err
	}
	return decodeCharacter(raw)
}

func (s *D1CharacterStore) ListByOwner(ctx context.Context, ownerID string) ([]domain.CharacterAsset, error) {
	raw, err := s.Ledger.do(ctx, http.MethodGet, "/characters?ownerId="+url.QueryEscape(ownerID), nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Characters []json.RawMessage `json:"characters"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	characters := make([]domain.CharacterAsset, 0, len(out.Characters))
	for _, raw := range out.Characters {
		c, err := decodeCharacter(raw)
		if err != nil {
			return nil, err
		}
		characters = append(characters, c)
	}
	return characters, nil
}

func decodeCharacter(raw []byte) (domain.CharacterAsset, error) {
	var c domain.CharacterAsset
	if err := json.Unmarshal(raw, &c); err != nil {
		return domain.CharacterAsset{}, err
	}
	if c.ID == "" {
		return domain.CharacterAsset{}, fmt.Errorf("state: character payload missing id")
	}
	return c, nil
}
