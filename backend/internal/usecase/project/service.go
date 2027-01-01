package project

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
	ErrNotFound    = errors.New("project not found")
	ErrForbidden   = errors.New("project owner mismatch")
	ErrInvalidInput = errors.New("invalid project input")
)

var supportedProductHosts = map[string]bool{
	"shopee.co.th":    true,
	"www.shopee.co.th": true,
	"s.shopee.co.th":  true,
}

// CreateInput is the payload for creating a project.
type CreateInput struct {
	ProductURL      string
	ProductTitle    string
	ProductImage    string
	ReferenceImages []string
	Brief           string
	Format          string
	CharacterID     string
	VoiceAudioURL   string
}

func validateVoiceAudioURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	uri, err := url.Parse(trimmed)
	if err != nil || uri.Scheme != "https" || uri.Hostname() == "" {
		return fmt.Errorf("%w: voiceAudioUrl must be an https URL", ErrInvalidInput)
	}
	return nil
}

// Service owns project CRUD and ownership checks. All reads and writes go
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

// validateProductURL enforces the v1 supported Shopee domains (AGENTS.md §3.8).
func validateProductURL(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	uri, err := url.Parse(raw)
	if err != nil || uri.Scheme != "https" || uri.Hostname() == "" {
		return fmt.Errorf("%w: product URL must be an https URL", ErrInvalidInput)
	}
	if !supportedProductHosts[strings.ToLower(uri.Hostname())] {
		return fmt.Errorf("%w: product URL must be from shopee.co.th or s.shopee.co.th", ErrInvalidInput)
	}
	return nil
}

// Create validates the input and persists a new project.
func (s *Service) Create(ctx context.Context, ownerID string, input CreateInput) (domain.Project, error) {
	if strings.TrimSpace(ownerID) == "" {
		return domain.Project{}, fmt.Errorf("%w: ownerID is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.ProductTitle) == "" {
		return domain.Project{}, fmt.Errorf("%w: productTitle is required", ErrInvalidInput)
	}
	if err := validateProductURL(input.ProductURL); err != nil {
		return domain.Project{}, err
	}
	if err := validateVoiceAudioURL(input.VoiceAudioURL); err != nil {
		return domain.Project{}, err
	}
	format := input.Format
	if strings.TrimSpace(format) == "" {
		format = "9:16"
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.seq++
	id := fmt.Sprintf("proj-%d-%04d", now.UnixNano(), s.seq)
	s.mu.Unlock()
	thumbnail := input.ProductImage
	if strings.TrimSpace(thumbnail) == "" && len(input.ReferenceImages) > 0 {
		thumbnail = input.ReferenceImages[0]
	}
	p := domain.Project{
		ID:               id,
		OwnerID:          ownerID,
		ProductURL:       input.ProductURL,
		ProductTitle:     input.ProductTitle,
		ProductImage:     input.ProductImage,
		ReferenceImages:  append([]string(nil), input.ReferenceImages...),
		Brief:            input.Brief,
		Format:           format,
		CharacterID:      input.CharacterID,
		VoiceAudioURL:    strings.TrimSpace(input.VoiceAudioURL),
		Status:           domain.ProjectDraft,
		ThumbnailURL:     thumbnail,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := s.store.Save(ctx, p); err != nil {
		return domain.Project{}, err
	}
	return p, nil
}

// Get returns one project after verifying ownership.
func (s *Service) Get(ctx context.Context, ownerID, id string) (domain.Project, error) {
	p, err := s.store.Get(ctx, id)
	if err != nil {
		// Store implementations return ErrNotFound themselves; other errors
		// (e.g. D1 outage) must surface as-is so the server maps them to 500.
		return domain.Project{}, err
	}
	if p.OwnerID != ownerID {
		return domain.Project{}, ErrForbidden
	}
	return p, nil
}

// ListByOwner returns the owner's projects with optional status/query filters.
func (s *Service) ListByOwner(ctx context.Context, ownerID, status, query string) ([]domain.Project, error) {
	return s.store.ListByOwner(ctx, ownerID, status, query)
}

// UpdateLatest updates only the provided latest pointers and status.
func (s *Service) UpdateLatest(ctx context.Context, ownerID, id string, latestPlanRevision int, latestRunID string, status domain.ProjectStatus) (domain.Project, error) {
	p, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if latestPlanRevision > 0 {
		p.LatestPlanRevision = latestPlanRevision
	}
	if latestRunID != "" {
		p.LatestRunID = latestRunID
	}
	if status != "" {
		p.Status = status
	}
	p.UpdatedAt = s.now().UTC()
	if err := s.store.Save(ctx, p); err != nil {
		return domain.Project{}, err
	}
	return p, nil
}

// UpdateReferences replaces a project's product reference images while
// enforcing ownership, https URLs, and the 1-10 product image quota.
func (s *Service) UpdateReferences(ctx context.Context, ownerID, id string, referenceImages []string) (domain.Project, error) {
	return s.Update(ctx, ownerID, id, &referenceImages, nil)
}

// Update patches a project's product reference images and/or voiceAudioUrl
// (pointer to "" clears the voice reference).
func (s *Service) Update(ctx context.Context, ownerID, id string, referenceImages *[]string, voiceAudioURL *string) (domain.Project, error) {
	if referenceImages == nil && voiceAudioURL == nil {
		return domain.Project{}, fmt.Errorf("%w: no fields to update", ErrInvalidInput)
	}
	p, err := s.Get(ctx, ownerID, id)
	if err != nil {
		return domain.Project{}, err
	}
	if referenceImages != nil {
		cleaned := make([]string, 0, len(*referenceImages))
		for _, raw := range *referenceImages {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" {
				continue
			}
			uri, parseErr := url.Parse(trimmed)
			if parseErr != nil || uri.Scheme != "https" || uri.Hostname() == "" {
				return domain.Project{}, fmt.Errorf("%w: reference image URL must be an https URL", ErrInvalidInput)
			}
			cleaned = append(cleaned, trimmed)
		}
		if len(cleaned) < 1 || len(cleaned) > 10 {
			return domain.Project{}, fmt.Errorf("%w: product reference images must be between 1 and 10 (got %d)", ErrInvalidInput, len(cleaned))
		}
		p.ReferenceImages = cleaned
		thumbFound := false
		for _, u := range cleaned {
			if u == p.ThumbnailURL {
				thumbFound = true
				break
			}
		}
		if strings.TrimSpace(p.ThumbnailURL) == "" || !thumbFound {
			p.ThumbnailURL = cleaned[0]
		}
	}
	if voiceAudioURL != nil {
		if err := validateVoiceAudioURL(*voiceAudioURL); err != nil {
			return domain.Project{}, err
		}
		p.VoiceAudioURL = strings.TrimSpace(*voiceAudioURL)
	}
	p.UpdatedAt = s.now().UTC()
	if err := s.store.Save(ctx, p); err != nil {
		return domain.Project{}, err
	}
	return p, nil
}
