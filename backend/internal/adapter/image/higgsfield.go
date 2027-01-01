package image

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
	// DefaultModel is Meta Muse Image 2.0 edit endpoint (supports up to 10 reference images via @Image1..@Image10).
	DefaultModel      = "meta/muse-image-2.0/edit"
	DefaultResolution = "2k"
	// MaxReferenceImages caps reference images sent to Muse Image 2.0.
	MaxReferenceImages = 10
)

// HiggsfieldGenerator implements Generator against Higgsfield's async image API.
type HiggsfieldGenerator struct {
	KeyID      string
	KeySecret  string
	Model      string
	Resolution string
	BaseURL    string
	Client     *http.Client
}

func NewHiggsfieldGenerator(keyID, keySecret, model, resolution string) *HiggsfieldGenerator {
	m := strings.TrimSpace(model)
	if m == "" {
		m = DefaultModel
	}
	res := strings.TrimSpace(resolution)
	if res == "" {
		res = DefaultResolution
	}
	return &HiggsfieldGenerator{
		KeyID:      keyID,
		KeySecret:  keySecret,
		Model:      m,
		Resolution: res,
		BaseURL:    higgsfieldBaseURL,
		Client:     &http.Client{Timeout: 30 * time.Second},
	}
}

func (g *HiggsfieldGenerator) Name() string { return "higgsfield_image" }

func (g *HiggsfieldGenerator) ModelName() string {
	return g.model()
}

func (g *HiggsfieldGenerator) configured() bool {
	return strings.TrimSpace(g.KeyID) != "" && strings.TrimSpace(g.KeySecret) != ""
}

func (g *HiggsfieldGenerator) baseURL() string {
	if strings.TrimSpace(g.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	}
	return higgsfieldBaseURL
}

func (g *HiggsfieldGenerator) model() string {
	if m := strings.TrimSpace(g.Model); m != "" {
		return strings.TrimLeft(m, "/")
	}
	return DefaultModel
}

func (g *HiggsfieldGenerator) resolution(override string) string {
	if r := strings.TrimSpace(override); r != "" {
		return r
	}
	if r := strings.TrimSpace(g.Resolution); r != "" {
		return r
	}
	return DefaultResolution
}

func (g *HiggsfieldGenerator) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return http.DefaultClient
}

func (g *HiggsfieldGenerator) authHeader() string {
	return "Key " + g.KeyID + ":" + g.KeySecret
}

type higgsfieldSubmitResponse struct {
	Status    string `json:"status"`
	RequestID string `json:"request_id"`
	StatusURL string `json:"status_url"`
	CancelURL string `json:"cancel_url"`
	Detail    string `json:"detail"`
}

type higgsfieldImageItem struct {
	URL string `json:"url"`
}

type higgsfieldStatusResponse struct {
	Status       string                `json:"status"`
	RequestID    string                `json:"request_id"`
	Error        json.RawMessage       `json:"error"`
	ErrorMessage string                `json:"error_message"`
	Detail       string                `json:"detail"`
	Message      string                `json:"message"`
	Images       []higgsfieldImageItem `json:"images"`
	Image        *higgsfieldImageItem  `json:"image"`
	Payload      *struct {
		Images []higgsfieldImageItem `json:"images"`
		Image  *higgsfieldImageItem  `json:"image"`
	} `json:"payload"`
}

func extractErrorMessage(parsed higgsfieldStatusResponse) string {
	if rawErr := bytes.TrimSpace(parsed.Error); len(rawErr) > 0 && !bytes.Equal(rawErr, []byte("null")) {
		var errStr string
		if json.Unmarshal(rawErr, &errStr) == nil {
			if s := strings.TrimSpace(errStr); s != "" {
				return s
			}
		}
		var errObj struct {
			Message string `json:"message"`
			Detail  string `json:"detail"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(rawErr, &errObj) == nil {
			for _, candidate := range []string{errObj.Message, errObj.Detail, errObj.Error} {
				if s := strings.TrimSpace(candidate); s != "" {
					return s
				}
			}
		}
	}
	for _, candidate := range []string{parsed.ErrorMessage, parsed.Detail, parsed.Message} {
		if s := strings.TrimSpace(candidate); s != "" {
			return s
		}
	}
	return ""
}

func extractImageURL(parsed higgsfieldStatusResponse) string {
	for _, img := range parsed.Images {
		if u := strings.TrimSpace(img.URL); u != "" {
			return u
		}
	}
	if parsed.Payload != nil {
		for _, img := range parsed.Payload.Images {
			if u := strings.TrimSpace(img.URL); u != "" {
				return u
			}
		}
	}
	if parsed.Image != nil {
		if u := strings.TrimSpace(parsed.Image.URL); u != "" {
			return u
		}
	}
	if parsed.Payload != nil && parsed.Payload.Image != nil {
		if u := strings.TrimSpace(parsed.Payload.Image.URL); u != "" {
			return u
		}
	}
	return ""
}

func (g *HiggsfieldGenerator) doCall(ctx context.Context, httpReq *http.Request, body []byte, meta map[string]any, source, msg string) (*http.Response, []byte, error) {
	startedAt := time.Now()
	resp, callErr := g.client().Do(httpReq)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "higgsfield_image",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			ElapsedMs: elapsedMs,
			ReqBytes:  len(body),
			Phase:     "await_headers",
			ErrorKind: "request_error",
			Meta:      meta,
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
			Target:    "higgsfield_image",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: elapsedMs,
			ReqBytes:  len(body),
			Phase:     "json_read",
			ErrorKind: "stream_error",
			Meta:      meta,
			Err:       err,
		})
		return nil, nil, err
	}
	mergedMeta := make(map[string]any, len(meta)+3)
	for k, v := range meta {
		mergedMeta[k] = v
	}
	var summary higgsfieldStatusResponse
	if json.Unmarshal(raw, &summary) == nil {
		if summary.RequestID != "" {
			mergedMeta["request_id"] = summary.RequestID
		}
		if summary.Status != "" {
			mergedMeta["job_status"] = summary.Status
		}
		if extractImageURL(summary) != "" {
			mergedMeta["has_image"] = true
		}
	}
	errorKind := ""
	errorSnippet := ""
	if resp.StatusCode >= 400 {
		errorKind = "http_error"
		errorSnippet = strings.TrimSpace(string(raw))
	} else if resp.StatusCode == http.StatusOK && (summary.Status == "failed" || summary.Status == "nsfw" || summary.Status == "canceled") {
		errorKind = "job_" + summary.Status
		errorSnippet = strings.TrimSpace(string(raw))
		if errMsg := extractErrorMessage(summary); errMsg != "" {
			mergedMeta["job_error"] = errMsg
		}
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:       source,
		Msg:          msg,
		Target:       "higgsfield_image",
		Method:       httpReq.Method,
		URL:          httpReq.URL.String(),
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
		ReqBytes:     len(body),
		RespBytes:    len(raw),
		Phase:        "done",
		ErrorKind:    errorKind,
		ErrorSnippet: errorSnippet,
		Meta:         mergedMeta,
	})
	return resp, raw, nil
}

// Submit submits a Storyboard Shot Grid generation request to Higgsfield.
func (g *HiggsfieldGenerator) Submit(ctx context.Context, req GridRequest) (*Job, error) {
	if !g.configured() {
		return nil, ErrNotConfigured
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return nil, fmt.Errorf("%w: prompt is required", ErrUnsupported)
	}
	images := make([]string, 0, len(req.ImageURLs))
	for _, u := range req.ImageURLs {
		trimmed := strings.TrimSpace(u)
		if trimmed == "" {
			continue
		}
		images = append(images, trimmed)
		if len(images) == MaxReferenceImages {
			break
		}
	}
	model := g.model()
	aspect := strings.TrimSpace(req.AspectRatio)
	if aspect == "" {
		aspect = "9:16"
	}
	resolution := g.resolution(req.Resolution)

	payload := map[string]any{
		"prompt":       prompt,
		"resolution":   resolution,
		"aspect_ratio": aspect,
	}
	lowerModel := strings.ToLower(model)
	switch {
	case strings.Contains(lowerModel, "image-to-image") && len(images) > 0:
		payload["image_url"] = images[0]
	case !strings.Contains(lowerModel, "text-to-image") && len(images) > 0:
		payload["image_urls"] = images
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL()+"/"+model, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", g.authHeader())
	httpReq.Header.Set("Content-Type", "application/json")

	meta := map[string]any{
		"model":        model,
		"image_count":  len(images),
		"aspect_ratio": aspect,
		"resolution":   resolution,
	}
	resp, raw, err := g.doCall(ctx, httpReq, body, meta, "image.(*HiggsfieldGenerator).Submit", "Submit storyboard grid image generation to Higgsfield")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("higgsfield image submit: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed higgsfieldSubmitResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("higgsfield image submit: decode: %w", err)
	}
	if strings.TrimSpace(parsed.RequestID) == "" {
		return nil, errors.New("higgsfield image submit: missing request_id")
	}
	return &Job{
		ProviderJobID: parsed.RequestID,
		Status:        mapHiggsfieldStatus(parsed.Status),
		UpdatedAt:     time.Now(),
	}, nil
}

// Poll fetches the current state of an image generation request.
func (g *HiggsfieldGenerator) Poll(ctx context.Context, providerJobID string) (*Job, error) {
	if !g.configured() {
		return nil, ErrNotConfigured
	}
	jobID := strings.TrimSpace(providerJobID)
	if jobID == "" {
		return nil, errors.New("higgsfield image poll: empty request id")
	}
	url := g.baseURL() + "/requests/" + jobID + "/status"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", g.authHeader())

	meta := map[string]any{"model": g.model()}
	resp, raw, err := g.doCall(ctx, httpReq, nil, meta, "image.(*HiggsfieldGenerator).Poll", "Poll storyboard grid image generation status")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("higgsfield image poll: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed higgsfieldStatusResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("higgsfield image poll: decode: %w", err)
	}
	status := mapHiggsfieldStatus(parsed.Status)
	job := &Job{
		ProviderJobID: jobID,
		Status:        status,
		ErrorMessage:  formatHiggsfieldFailure(parsed.Status, extractErrorMessage(parsed), ""),
		UpdatedAt:     time.Now(),
	}
	if status == "succeeded" {
		imgURL := extractImageURL(parsed)
		if imgURL == "" {
			job.Status = "failed"
			job.ErrorMessage = "completed response missing image url"
		} else {
			job.OutputURL = imgURL
		}
	}
	return job, nil
}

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
		return "nsfw: ภาพ Storyboard Grid ไม่ผ่านเกณฑ์ความปลอดภัย (NSFW)"
	case "canceled":
		if raw != "" {
			return "canceled: " + raw
		}
		return "canceled: คำขอสร้างภาพ Storyboard Grid ถูกยกเลิก"
	case "failed":
		if raw != "" {
			return raw
		}
		return "failed: ระบบสร้างภาพไม่สามารถประมวลผลคำขอนี้ได้"
	default:
		return raw
	}
}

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
