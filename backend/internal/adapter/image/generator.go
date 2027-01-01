package image

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotConfigured = errors.New("image provider not configured")
	ErrUnsupported   = errors.New("unsupported image generation request")
)

// GridRequest describes one Storyboard Shot Grid image generation job.
type GridRequest struct {
	Prompt      string
	ImageURLs   []string
	AspectRatio string
	Resolution  string
}

// Job is the normalized provider-agnostic status of an image generation job.
type Job struct {
	ProviderJobID string
	Status        string // queued, processing, succeeded, failed
	OutputURL     string
	ErrorMessage  string
	UpdatedAt     time.Time
}

// Generator submits and polls Storyboard Shot Grid image generation jobs.
type Generator interface {
	Name() string
	ModelName() string
	Submit(ctx context.Context, req GridRequest) (*Job, error)
	Poll(ctx context.Context, providerJobID string) (*Job, error)
}
