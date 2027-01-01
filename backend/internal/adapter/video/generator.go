package video

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotConfigured = errors.New("video provider not configured")
	ErrUnsupported   = errors.New("unsupported capability")
)

type ReferenceInput struct {
	Type string `json:"type"` // product_image, character_image, reference_video, voice_audio
	URL  string `json:"url"`
}

type SceneRequest struct {
	Prompt          string           `json:"prompt"`
	DurationSeconds int              `json:"durationSeconds"`
	AspectRatio     string           `json:"aspectRatio"`
	Resolution      string           `json:"resolution"`
	References      []ReferenceInput `json:"references"`
	GenerateAudio   bool             `json:"generateAudio"`
	IdempotencyKey  string           `json:"idempotencyKey,omitempty"`
}

type Job struct {
	ProviderJobID string    `json:"providerJobId"`
	Status        string    `json:"status"` // queued, processing, succeeded, failed
	OutputURL     string    `json:"outputUrl,omitempty"`
	ErrorMessage  string    `json:"errorMessage,omitempty"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Generator is the explicit Reference-to-Video capability interface.
// Implementations must never fall back to text-to-video.
type Generator interface {
	Name() string
	Submit(ctx context.Context, req SceneRequest) (*Job, error)
	Poll(ctx context.Context, providerJobID string) (*Job, error)
}
