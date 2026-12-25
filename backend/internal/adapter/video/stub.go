package video

import (
	"context"
	"time"
)

// StubGenerator is a local-development generator that never calls a real provider.
type StubGenerator struct{}

func (StubGenerator) Name() string { return "stub" }

func (StubGenerator) Submit(ctx context.Context, req SceneRequest) (*Job, error) {
	if len(req.References) == 0 {
		return nil, ErrUnsupported // R2V requires at least one reference
	}
	return &Job{ProviderJobID: "stub-job", Status: "succeeded", OutputURL: "stub://output.mp4", UpdatedAt: time.Now()}, nil
}

func (StubGenerator) Poll(ctx context.Context, id string) (*Job, error) {
	return &Job{ProviderJobID: id, Status: "succeeded", OutputURL: "stub://output.mp4", UpdatedAt: time.Now()}, nil
}

func (StubGenerator) CreateUploadURL(ctx context.Context, contentType string) (*UploadURLs, error) {
	return nil, ErrUploadUnsupported
}
