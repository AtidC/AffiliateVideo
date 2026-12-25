package video

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// UploadURLs holds the result of a Higgsfield presigned upload creation:
// the client uploads the file to UploadURL, then references PublicURL as
// the model input (image_url / video_url / audio_url).
type UploadURLs struct {
	PublicURL     string            `json:"publicUrl"`
	UploadURL     string            `json:"uploadUrl"`
	ContentType   string            `json:"contentType"`
	UploadHeaders map[string]string `json:"uploadHeaders,omitempty"`
}

type higgsfieldUploadURLRequest struct {
	ContentType string `json:"content_type"`
}

type higgsfieldUploadURLResponse struct {
	PublicURL     string            `json:"public_url"`
	UploadURL     string            `json:"upload_url"`
	ContentType   string            `json:"content_type"`
	UploadHeaders map[string]string `json:"upload_headers"`
}

// supportedUploadContentTypes mirrors the Higgsfield file-uploads docs.
var supportedUploadContentTypes = map[string]bool{
	"image/jpeg": true,
	"image/jpg":  true,
	"image/png":  true,
	"image/webp": true,
	"image/gif":  true,
	"audio/wav":  true,
	"audio/x-wav": true,
	"video/mp4":  true,
}

// CreateUploadURL requests a presigned upload URL from Higgsfield.
// The returned UploadURLs.UploadURL must be used without Higgsfield API
// credentials; the client PUTs the raw file there directly.
func (g *HiggsfieldGenerator) CreateUploadURL(ctx context.Context, contentType string) (*UploadURLs, error) {
	if !g.configured() {
		return nil, ErrNotConfigured
	}
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	if !supportedUploadContentTypes[contentType] {
		return nil, fmt.Errorf("%w: content type %q not supported for upload", ErrUnsupported, contentType)
	}
	body, err := json.Marshal(higgsfieldUploadURLRequest{ContentType: contentType})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL()+"/files/generate-upload-url", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", g.authHeader())
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := g.client().Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("higgsfield upload-url: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed higgsfieldUploadURLResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("higgsfield upload-url: decode: %w", err)
	}
	if parsed.UploadURL == "" || parsed.PublicURL == "" {
		return nil, fmt.Errorf("higgsfield upload-url: missing upload_url/public_url")
	}
	return &UploadURLs{
		PublicURL:     parsed.PublicURL,
		UploadURL:     parsed.UploadURL,
		ContentType:   parsed.ContentType,
		UploadHeaders: parsed.UploadHeaders,
	}, nil
}
