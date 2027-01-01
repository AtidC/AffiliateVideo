package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

const (
	higgsfieldBaseURL = "https://api.higgsfield.ai"
	// DefaultModel is the v1 R2V model: Happy Wan reference-to-video
	// (2-45 s, 480p/720p/1080p, 9:16, native audio).
	DefaultModel = "alibaba/happy-wan/reference-to-video"
)

// HiggsfieldGenerator is the v1 VideoGenerator adapter for Higgsfield.
// It implements the documented asynchronous request lifecycle:
// submit -> request_id/status_url -> poll status_url.
// It never falls back to text-to-video: a request without image references
// is rejected before any network call.
type HiggsfieldGenerator struct {
	KeyID     string
	KeySecret string
	Model     string
	BaseURL   string
	Client    *http.Client
}

func NewHiggsfieldGenerator(keyID, keySecret string) *HiggsfieldGenerator {
	return &HiggsfieldGenerator{
		KeyID:     keyID,
		KeySecret: keySecret,
		Model:     DefaultModel,
		BaseURL:   higgsfieldBaseURL,
		Client:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (g *HiggsfieldGenerator) Name() string { return "higgsfield" }

func (g *HiggsfieldGenerator) configured() bool {
	return strings.TrimSpace(g.KeyID) != "" && strings.TrimSpace(g.KeySecret) != ""
}

func (g *HiggsfieldGenerator) baseURL() string {
	if g.BaseURL != "" {
		return strings.TrimRight(g.BaseURL, "/")
	}
	return higgsfieldBaseURL
}

func (g *HiggsfieldGenerator) model() string {
	if g.Model != "" {
		return g.Model
	}
	return DefaultModel
}

func (g *HiggsfieldGenerator) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return http.DefaultClient
}

// doCall performs the request and logs one line with timing and payloads.
// The Authorization header is never logged.
func (g *HiggsfieldGenerator) doCall(ctx context.Context, httpReq *http.Request, body []byte, source, msg string) (*http.Response, []byte, error) {
	startedAt := time.Now()
	resp, callErr := g.client().Do(httpReq)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "higgsfield",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			ElapsedMs: elapsedMs,
			ReqBytes:  len(body),
			Phase:     "await_headers",
			ErrorKind: "request_error",
			Input:     body,
			Err:       callErr,
		})
		return nil, nil, callErr
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "higgsfield",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: elapsedMs,
			ReqBytes:  len(body),
			Phase:     "json_read",
			ErrorKind: "stream_error",
			Input:     body,
			Err:       err,
		})
		return nil, nil, err
	}
	var meta map[string]any
	var summary struct {
		RequestID string `json:"request_id"`
		Status    string `json:"status"`
		Video     *struct {
			URL string `json:"url"`
		} `json:"video"`
	}
	if json.Unmarshal(raw, &summary) == nil {
		m := map[string]any{}
		if summary.RequestID != "" {
			m["request_id"] = summary.RequestID
		}
		if summary.Status != "" {
			m["job_status"] = summary.Status
		}
		if summary.Video != nil && summary.Video.URL != "" {
			m["has_video"] = true
		}
		if len(m) > 0 {
			meta = m
		}
	}
	errorKind := ""
	errorSnippet := ""
	if resp.StatusCode >= 400 {
		errorKind = "http_error"
		errorSnippet = strings.TrimSpace(string(raw))
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:       source,
		Msg:          msg,
		Target:       "higgsfield",
		Method:       httpReq.Method,
		URL:          httpReq.URL.String(),
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
		ReqBytes:     len(body),
		RespBytes:    len(raw),
		Phase:        "done",
		ErrorKind:    errorKind,
		ErrorSnippet: errorSnippet,
		Meta:         meta,
		Input:        body,
		Output:       raw,
	})
	return resp, raw, nil
}

func (g *HiggsfieldGenerator) authHeader() string {
	return "Key " + g.KeyID + ":" + g.KeySecret
}

type higgsfieldSubmitRequest struct {
	Prompt        string   `json:"prompt"`
	ImageURLs     []string `json:"image_urls"`
	VideoURLs     []string `json:"video_urls,omitempty"`
	AudioURLs     []string `json:"audio_urls,omitempty"`
	Duration      int      `json:"duration"`
	Resolution    string   `json:"resolution"`
	AspectRatio   string   `json:"aspect_ratio"`
	GenerateAudio bool     `json:"generate_audio"`
}

type higgsfieldSubmitResponse struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id"`
	StatusURL string `json:"status_url"`
	CancelURL string `json:"cancel_url"`
	Detail    string `json:"detail"`
}

type higgsfieldStatusResponse struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id"`
	Error     string `json:"error"`
	Video     *struct {
		URL string `json:"url"`
	} `json:"video"`
	Detail string `json:"detail"`
}

// Submit sends a reference-to-video request. References must contain at least
// one image; otherwise ErrUnsupported is returned (no T2V fallback).
func (g *HiggsfieldGenerator) Submit(ctx context.Context, req SceneRequest) (*Job, error) {
	if !g.configured() {
		return nil, ErrNotConfigured
	}
	images := make([]string, 0, len(req.References))
	var videos []string
	var audios []string
	productCount, charCount := 0, 0
	for _, ref := range req.References {
		trimmed := strings.TrimSpace(ref.URL)
		if trimmed == "" {
			continue
		}
		switch ref.Type {
		case "product_image":
			images = append(images, trimmed)
			productCount++
		case "character_image":
			images = append(images, trimmed)
			charCount++
		case "scene_image":
			images = append(images, trimmed)
		case "reference_video":
			videos = append(videos, trimmed)
		case "voice_audio", "bgm_audio", "audio_reference":
			audios = append(audios, trimmed)
		}
	}
	// ADR-06 reference image quota invariant: 1-49 product images, at most
	// 5 character images, 50 image_urls total (including optional scene_image). No Text-to-Video fallback.
	if productCount < 1 || productCount > 49 {
		return nil, fmt.Errorf("%w: product reference images must be between 1 and 49 (got %d)", ErrUnsupported, productCount)
	}
	if charCount > 5 {
		return nil, fmt.Errorf("%w: at most 5 character reference images are allowed (got %d)", ErrUnsupported, charCount)
	}
	if len(images) > 50 {
		return nil, fmt.Errorf("%w: total reference images must not exceed 50 (got %d)", ErrUnsupported, len(images))
	}
	if len(videos) > 10 {
		return nil, fmt.Errorf("%w: at most 10 video references are allowed (got %d)", ErrUnsupported, len(videos))
	}
	if len(audios) > 10 {
		return nil, fmt.Errorf("%w: at most 10 audio references are allowed (got %d)", ErrUnsupported, len(audios))
	}
	if req.DurationSeconds < 2 || req.DurationSeconds > 45 {
		return nil, fmt.Errorf("%w: duration %d out of range 2-45", ErrUnsupported, req.DurationSeconds)
	}
	resolution := req.Resolution
	if resolution == "" {
		resolution = "720p"
	}
	if resolution != "480p" && resolution != "720p" {
		return nil, fmt.Errorf("%w: resolution %s is not supported", ErrUnsupported, resolution)
	}
	aspect := req.AspectRatio
	if aspect == "" {
		aspect = "9:16"
	}
	body, err := json.Marshal(higgsfieldSubmitRequest{
		Prompt:        req.Prompt,
		ImageURLs:     images,
		VideoURLs:     videos,
		AudioURLs:     audios,
		Duration:      req.DurationSeconds,
		Resolution:    resolution,
		AspectRatio:   aspect,
		GenerateAudio: req.GenerateAudio,
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL()+"/"+g.model(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", g.authHeader())
	httpReq.Header.Set("Content-Type", "application/json")
	if req.IdempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
	}
	resp, raw, err := g.doCall(ctx, httpReq, body, "video.(*HiggsfieldGenerator).Submit", "Submit video generation to Higgsfield")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("higgsfield submit: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed higgsfieldSubmitResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("higgsfield submit: decode: %w", err)
	}
	if parsed.RequestID == "" {
		return nil, errors.New("higgsfield submit: missing request_id")
	}
	return &Job{
		ProviderJobID: parsed.RequestID,
		Status:        mapHiggsfieldStatus(parsed.Status),
		UpdatedAt:     time.Now(),
	}, nil
}

// Poll fetches the current state of a request by request_id.
func (g *HiggsfieldGenerator) Poll(ctx context.Context, providerJobID string) (*Job, error) {
	if !g.configured() {
		return nil, ErrNotConfigured
	}
	if strings.TrimSpace(providerJobID) == "" {
		return nil, errors.New("higgsfield poll: empty request id")
	}
	url := g.baseURL() + "/requests/" + providerJobID + "/status"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", g.authHeader())
	resp, raw, err := g.doCall(ctx, httpReq, nil, "video.(*HiggsfieldGenerator).Poll", "Poll video generation status")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("higgsfield poll: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed higgsfieldStatusResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("higgsfield poll: decode: %w", err)
	}
	job := &Job{
		ProviderJobID: providerJobID,
		Status:        mapHiggsfieldStatus(parsed.Status),
		ErrorMessage:  formatHiggsfieldFailure(parsed.Status, parsed.Error, parsed.Detail),
		UpdatedAt:     time.Now(),
	}
	if parsed.Video != nil {
		job.OutputURL = parsed.Video.URL
	}
	return job, nil
}

// formatHiggsfieldFailure preserves actionable failure reasons across
// terminal provider states (nsfw, canceled, failed), including empty error bodies.
func formatHiggsfieldFailure(status, errMsg, detail string) string {
	raw := strings.TrimSpace(errMsg)
	if raw == "" {
		raw = strings.TrimSpace(detail)
	}
	switch status {
	case "nsfw":
		if raw != "" {
			return "nsfw: " + raw
		}
		return "nsfw: เนื้อหาหรือรูปภาพไม่ผ่านเกณฑ์ความปลอดภัย (NSFW)"
	case "canceled":
		if raw != "" {
			return "canceled: " + raw
		}
		return "canceled: คำขอสร้างวิดีโอถูกยกเลิกโดยผู้ให้บริการ"
	case "failed":
		if raw != "" {
			return raw
		}
		return "failed: ระบบสร้างวิดีโอไม่สามารถประมวลผลคำขอนี้ได้"
	default:
		return raw
	}
}

// mapHiggsfieldStatus maps Higgsfield request states to the internal job
// status vocabulary (queued, processing, succeeded, failed).
func mapHiggsfieldStatus(status string) string {
	switch status {
	case "queued":
		return "queued"
	case "in_progress":
		return "processing"
	case "completed":
		return "succeeded"
	case "failed", "nsfw", "canceled":
		return "failed"
	default:
		return status
	}
}
