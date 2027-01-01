package image

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

func TestHiggsfieldImageSubmitNotConfigured(t *testing.T) {
	g := NewHiggsfieldGenerator("", "", "", "")
	if _, err := g.Submit(context.Background(), GridRequest{Prompt: "grid"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	if _, err := g.Poll(context.Background(), "req-1"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured on Poll, got %v", err)
	}
}

func TestHiggsfieldImageSubmitMuseDefaultAndCap(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "queued",
			"request_id": "img-req-123",
		})
	}))
	defer srv.Close()

	g := NewHiggsfieldGenerator("key-id", "key-secret", "", "")
	g.BaseURL = srv.URL

	urls := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		urls = append(urls, fmt.Sprintf("https://cdn.example.com/img-%d.jpg", i))
	}
	job, err := g.Submit(context.Background(), GridRequest{
		Prompt:      "4-panel storyboard grid",
		ImageURLs:   urls,
		AspectRatio: "9:16",
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if job.ProviderJobID != "img-req-123" || job.Status != "queued" {
		t.Fatalf("unexpected job: %+v", job)
	}
	if gotPath != "/"+DefaultModel {
		t.Fatalf("expected path /%s, got %s", DefaultModel, gotPath)
	}
	if gotAuth != "Key key-id:key-secret" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	imgURLs, ok := gotBody["image_urls"].([]any)
	if !ok || len(imgURLs) != MaxReferenceImages {
		t.Fatalf("expected image_urls capped at %d, got %#v", MaxReferenceImages, gotBody["image_urls"])
	}
	if _, hasSingular := gotBody["image_url"]; hasSingular {
		t.Fatalf("did not expect singular image_url for edit model")
	}
	if gotBody["resolution"] != "2k" || gotBody["aspect_ratio"] != "9:16" {
		t.Fatalf("unexpected resolution/aspect_ratio: %#v", gotBody)
	}
}

func TestHiggsfieldImageSubmitCustomImageToImageModel(t *testing.T) {
	var gotPath string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "queued",
			"request_id": "soul-req-1",
		})
	}))
	defer srv.Close()

	g := NewHiggsfieldGenerator("k", "s", "higgsfield-ai/soul/v2/image-to-image", "1k")
	g.BaseURL = srv.URL

	job, err := g.Submit(context.Background(), GridRequest{
		Prompt:    "grid",
		ImageURLs: []string{"https://cdn.example.com/a.jpg", "https://cdn.example.com/b.jpg"},
	})
	if err != nil {
		t.Fatalf("Submit failed: %v", err)
	}
	if job.ProviderJobID != "soul-req-1" {
		t.Fatalf("unexpected job: %+v", job)
	}
	if gotPath != "/higgsfield-ai/soul/v2/image-to-image" {
		t.Fatalf("unexpected path: %s", gotPath)
	}
	if gotBody["image_url"] != "https://cdn.example.com/a.jpg" {
		t.Fatalf("expected singular image_url, got %#v", gotBody)
	}
	if _, hasPlural := gotBody["image_urls"]; hasPlural {
		t.Fatalf("did not expect plural image_urls for image-to-image model")
	}
	if gotBody["resolution"] != "1k" {
		t.Fatalf("expected resolution 1k, got %#v", gotBody["resolution"])
	}
}

func TestHiggsfieldImagePollLifecycle(t *testing.T) {
	cases := []struct {
		name       string
		response   map[string]any
		wantStatus string
		wantURL    string
		wantErrMsg bool
	}{
		{
			name:       "queued",
			response:   map[string]any{"status": "queued"},
			wantStatus: "queued",
		},
		{
			name:       "in_progress",
			response:   map[string]any{"status": "in_progress"},
			wantStatus: "processing",
		},
		{
			name: "completed top-level images",
			response: map[string]any{
				"status": "completed",
				"images": []map[string]any{{"url": "https://cdn.example.com/grid-top.png"}},
			},
			wantStatus: "succeeded",
			wantURL:    "https://cdn.example.com/grid-top.png",
		},
		{
			name: "completed payload images",
			response: map[string]any{
				"status": "completed",
				"payload": map[string]any{
					"images": []map[string]any{{"url": "https://cdn.example.com/grid-nested.png"}},
				},
			},
			wantStatus: "succeeded",
			wantURL:    "https://cdn.example.com/grid-nested.png",
		},
		{
			name:       "completed missing url becomes failed",
			response:   map[string]any{"status": "completed"},
			wantStatus: "failed",
			wantErrMsg: true,
		},
		{
			name:       "failed",
			response:   map[string]any{"status": "failed", "error": "boom"},
			wantStatus: "failed",
			wantErrMsg: true,
		},
		{
			name: "failed with error object",
			response: map[string]any{
				"status": "failed",
				"error":  map[string]any{"message": "content policy violation"},
			},
			wantStatus: "failed",
			wantErrMsg: true,
		},
		{
			name: "failed with error_message fallback",
			response: map[string]any{
				"status":        "failed",
				"error_message": "provider rejected prompt",
			},
			wantStatus: "failed",
			wantErrMsg: true,
		},
		{
			name:       "nsfw",
			response:   map[string]any{"status": "nsfw"},
			wantStatus: "failed",
			wantErrMsg: true,
		},
		{
			name:       "canceled",
			response:   map[string]any{"status": "canceled"},
			wantStatus: "failed",
			wantErrMsg: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/requests/job-42/status" {
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				_ = json.NewEncoder(w).Encode(tc.response)
			}))
			defer srv.Close()

			g := NewHiggsfieldGenerator("k", "s", "", "")
			g.BaseURL = srv.URL

			job, err := g.Poll(context.Background(), "job-42")
			if err != nil {
				t.Fatalf("Poll failed: %v", err)
			}
			if job.Status != tc.wantStatus {
				t.Fatalf("status: want %q, got %q", tc.wantStatus, job.Status)
			}
			if job.OutputURL != tc.wantURL {
				t.Fatalf("url: want %q, got %q", tc.wantURL, job.OutputURL)
			}
			if tc.wantErrMsg && job.ErrorMessage == "" {
				t.Fatalf("expected non-empty error message for %s", tc.name)
			}
		})
	}
}

func TestHiggsfieldImagePollLogsTerminalFailureDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":     "failed",
			"request_id": "req-fail-99",
			"error":      map[string]any{"message": "content policy violation"},
		})
	}))
	defer srv.Close()

	var buf bytes.Buffer
	origLog := slog.New(slog.NewJSONHandler(&buf, nil))
	ctx := logger.WithRequest(context.Background(), "test-req-id", origLog)

	g := NewHiggsfieldGenerator("k", "s", "", "")
	g.BaseURL = srv.URL

	job, err := g.Poll(ctx, "req-fail-99")
	if err != nil {
		t.Fatalf("Poll failed: %v", err)
	}
	if job.Status != "failed" {
		t.Fatalf("expected status failed, got %q", job.Status)
	}
	if job.ErrorMessage != "content policy violation" {
		t.Fatalf("expected extracted object error message, got %q", job.ErrorMessage)
	}

	line := strings.TrimSpace(buf.String())
	if line == "" {
		t.Fatalf("expected log line to be written")
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("decode log entry: %v (raw: %s)", err, line)
	}
	if entry["error_kind"] != "job_failed" {
		t.Fatalf("expected error_kind=job_failed, got %#v", entry["error_kind"])
	}
	snippet, _ := entry["error_snippet"].(string)
	if !strings.Contains(snippet, "content policy violation") {
		t.Fatalf("expected error_snippet to contain provider body, got %#v", entry["error_snippet"])
	}
	meta, _ := entry["meta"].(map[string]any)
	if meta == nil || meta["job_error"] != "content policy violation" {
		t.Fatalf("expected meta.job_error to be set, got %#v", entry["meta"])
	}
	if meta["job_status"] != "failed" || meta["request_id"] != "req-fail-99" {
		t.Fatalf("expected job_status/request_id in meta, got %#v", meta)
	}
}
