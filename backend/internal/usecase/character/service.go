package character

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

var (
	ErrNotFound        = errors.New("character not found")
	ErrForbidden       = errors.New("character owner mismatch")
	ErrInvalidInput    = errors.New("invalid character input")
	ErrConsentRequired = errors.New("explicit face consent is required")
)

// CreateInput is the payload for creating a character asset.
type CreateInput struct {
	Name              string
	SourceURI         string
	VoiceAudioURI     string
	ConsentAccepted   bool
	ConsentVersion    string
	ConsentAcceptedAt time.Time
}

func validateVoiceAudioURI(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	uri, err := url.Parse(trimmed)
	if err != nil || uri.Scheme != "https" || uri.Hostname() == "" {
		return fmt.Errorf("%w: voiceAudioUri must be an https URL", ErrInvalidInput)
	}
	return nil
}

// Service owns the character-only asset library. All reads and writes go
// straight through the Store so state survives restarts (ADR-05).
type Service struct {
	store Store
	mu    sync.Mutex
	seq   int
	now   func() time.Time
}

func NewService(store Store) *Service {
	if store == nil {
		store = NewMemoryStore()
	}
	return &Service{store: store, now: time.Now}
}

// Create enforces the explicit face consent gate (AGENTS.md §3.9) and
// persists a new character asset.
func (s *Service) Create(ctx context.Context, ownerID string, input CreateInput) (domain.CharacterAsset, error) {
	if !input.ConsentAccepted || strings.TrimSpace(input.ConsentVersion) == "" {
		return domain.CharacterAsset{}, ErrConsentRequired
	}
	if strings.TrimSpace(ownerID) == "" {
		return domain.CharacterAsset{}, fmt.Errorf("%w: ownerID is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.Name) == "" {
		return domain.CharacterAsset{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.SourceURI) == "" {
		return domain.CharacterAsset{}, fmt.Errorf("%w: sourceUri is required", ErrInvalidInput)
	}
	if err := validateVoiceAudioURI(input.VoiceAudioURI); err != nil {
		return domain.CharacterAsset{}, err
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.seq++
	id := fmt.Sprintf("char-%d-%04d", now.UnixNano(), s.seq)
	s.mu.Unlock()
	c := domain.CharacterAsset{
		ID:                id,
		OwnerID:           ownerID,
		Name:              input.Name,
		SourceURI:         input.SourceURI,
		VoiceAudioURI:     strings.TrimSpace(input.VoiceAudioURI),
		Status:            "active",
		Version:           1,
		ConsentVersion:    input.ConsentVersion,
		ConsentAcceptedAt: input.ConsentAcceptedAt,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := s.store.Save(ctx, c); err != nil {
		return domain.CharacterAsset{}, err
	}
	return c, nil
}

// Get returns one active character after verifying ownership.
func (s *Service) Get(ctx context.Context, ownerID, id string) (domain.CharacterAsset, error) {
	c, err := s.store.Get(ctx, id)
	if err != nil {
		// Store implementations return ErrNotFound themselves; other errors
		// (e.g. D1 outage) must surface as-is so the server maps them to 500.
		return domain.CharacterAsset{}, err
	}
	if c.OwnerID != ownerID {
		return domain.CharacterAsset{}, ErrForbidden
	}
	if c.DeletedAt != nil || c.Status == "deleted" {
		return domain.CharacterAsset{}, ErrNotFound
	}
	return c, nil
}

// ListByOwner returns the owner's active characters (soft-deleted excluded).
func (s *Service) ListByOwner(ctx context.Context, ownerID string) ([]domain.CharacterAsset, error) {
	return s.store.ListByOwner(ctx, ownerID)
}

// Rename updates the character name and bumps the version.
func (s *Service) Rename(ctx context.Context, ownerID, id, name string) (domain.CharacterAsset, error) {
	return s.Update(ctx, ownerID, id, &name, nil)
}

// Update patches the character name and/or optional voiceAudioUri (pointer to
// "" clears the voice reference) and bumps the version.
func (s *Service) Update(ctx context.Context, ownerID, id string, name *string, voiceAudioURI *string) (domain.CharacterAsset, error) {
	if name == nil && voiceAudioURI == nil {
		return domain.CharacterAsset{}, fmt.Errorf("%w: no fields to update", ErrInvalidInput)
	}
	if name != nil && strings.TrimSpace(*name) == "" {
		return domain.CharacterAsset{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if voiceAudioURI != nil {
		if err := validateVoiceAudioURI(*voiceAudioURI); err != nil {
			return domain.CharacterAsset{}, err
		}
	}
	c, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return domain.CharacterAsset{}, err
	}
	if name != nil {
		c.Name = strings.TrimSpace(*name)
	}
	if voiceAudioURI != nil {
		c.VoiceAudioURI = strings.TrimSpace(*voiceAudioURI)
	}
	c.Version++
	c.UpdatedAt = s.now().UTC()
	if err := s.store.Save(ctx, c); err != nil {
		return domain.CharacterAsset{}, err
	}
	return c, nil
}

// Delete soft-deletes the character (status = deleted, DeletedAt set).
func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	c, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	c.Status = "deleted"
	c.DeletedAt = &now
	c.UpdatedAt = now
	return s.store.Save(ctx, c)
}
