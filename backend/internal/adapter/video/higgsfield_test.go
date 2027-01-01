package video

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHiggsfieldNotConfigured(t *testing.T) {
	g := NewHiggsfieldGenerator("", "")
	if _, err := g.Submit(context.Background(), SceneRequest{Prompt: "x"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("submit err = %v, want ErrNotConfigured", err)
	}
	if _, err := g.Poll(context.Background(), "req-1"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("poll err = %v, want ErrNotConfigured", err)
	}
}

func TestHiggsfieldSubmitRequiresImageReference(t *testing.T) {
	g := NewHiggsfieldGenerator("id", "secret")
	_, err := g.Submit(context.Background(), SceneRequest{
		Prompt:          "a product video",
		DurationSeconds: 5,
		References:      []ReferenceInput{{Type: "video", URL: "https://example.com/v.mp4"}},
	})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported (no T2V fallback)", err)
	}
}

func TestHiggsfieldSubmitAndPoll(t *testing.T) {
	var gotAuth, gotIdem, gotPath string
	var gotBody higgsfieldSubmitRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/alibaba/happy-wan/reference-to-video":
			gotAuth = r.Header.Get("Authorization")
			gotIdem = r.Header.Get("Idempotency-Key")
			gotPath = r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":     "queued",
				"request_id": "req-123",
				"status_url": "https://api.higgsfield.ai/requests/req-123/status",
				"cancel_url": "https://api.higgsfield.ai/requests/req-123/cancel",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/requests/req-123/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":     "completed",
				"request_id": "req-123",
				"video":      map[string]string{"url": "https://cdn.example.com/out.mp4"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	g := NewHiggsfieldGenerator("key-id", "key-secret")
	g.BaseURL = srv.URL

	job, err := g.Submit(context.Background(), SceneRequest{
		Prompt:          "product on a table",
		DurationSeconds: 5,
		AspectRatio:     "9:16",
		Resolution:      "720p",
		GenerateAudio:   true,
		IdempotencyKey:  "idem-1",
		References: []ReferenceInput{
			{Type: "product_image", URL: "https://img.example.com/p.jpg"},
			{Type: "character_image", URL: "https://img.example.com/c.jpg"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if job.ProviderJobID != "req-123" || job.Status != "queued" {
		t.Fatalf("job = %+v", job)
	}
	if gotAuth != "Key key-id:key-secret" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotIdem != "idem-1" {
		t.Fatalf("idempotency = %q", gotIdem)
	}
	if gotPath != "/alibaba/happy-wan/reference-to-video" {
		t.Fatalf("path = %q", gotPath)
	}
	if len(gotBody.ImageURLs) != 2 || gotBody.Duration != 5 || gotBody.AspectRatio != "9:16" || !gotBody.GenerateAudio {
		t.Fatalf("body = %+v", gotBody)
	}

	polled, err := g.Poll(context.Background(), "req-123")
	if err != nil {
		t.Fatal(err)
	}
	if polled.Status != "succeeded" || polled.OutputURL != "https://cdn.example.com/out.mp4" {
		t.Fatalf("polled = %+v", polled)
	}
}

func TestHiggsfieldHappyWanSupports45Seconds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body higgsfieldSubmitRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Duration != 45 || body.Resolution != "480p" {
			t.Fatalf("body = %+v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "queued", "request_id": "req-45",
		})
	}))
	defer srv.Close()
	g := NewHiggsfieldGenerator("id", "secret")
	g.BaseURL = srv.URL
	_, err := g.Submit(context.Background(), SceneRequest{
		Prompt: "long prompt", DurationSeconds: 45, Resolution: "480p",
		References: []ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHiggsfieldPollMapsFailure(t *testing.T) {
	cases := []struct {
		name    string
		payload map[string]any
		wantErr string
	}{
		{
			name:    "nsfw with error",
			payload: map[string]any{"status": "nsfw", "request_id": "req-1", "error": "content rejected"},
			wantErr: "nsfw: content rejected",
		},
		{
			name:    "nsfw without error",
			payload: map[string]any{"status": "nsfw", "request_id": "req-2"},
			wantErr: "nsfw: เนื้อหาหรือรูปภาพไม่ผ่านเกณฑ์ความปลอดภัย (NSFW)",
		},
		{
			name:    "failed with error",
			payload: map[string]any{"status": "failed", "request_id": "req-3", "error": "gpu timeout"},
			wantErr: "gpu timeout",
		},
		{
			name:    "failed without error",
			payload: map[string]any{"status": "failed", "request_id": "req-4"},
			wantErr: "failed: ระบบสร้างวิดีโอไม่สามารถประมวลผลคำขอนี้ได้",
		},
		{
			name:    "canceled with detail",
			payload: map[string]any{"status": "canceled", "request_id": "req-5", "detail": "user canceled"},
			wantErr: "canceled: user canceled",
		},
		{
			name:    "canceled without error",
			payload: map[string]any{"status": "canceled", "request_id": "req-6"},
			wantErr: "canceled: คำขอสร้างวิดีโอถูกยกเลิกโดยผู้ให้บริการ",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(tc.payload)
			}))
			defer srv.Close()
			g := NewHiggsfieldGenerator("id", "secret")
			g.BaseURL = srv.URL
			job, err := g.Poll(context.Background(), tc.payload["request_id"].(string))
			if err != nil {
				t.Fatal(err)
			}
			if job.Status != "failed" || job.ErrorMessage != tc.wantErr {
				t.Fatalf("job = %+v, want status=failed error=%q", job, tc.wantErr)
			}
		})
	}
}

func TestHiggsfieldReferenceQuota(t *testing.T) {
	productRefs := func(n int) []ReferenceInput {
		refs := make([]ReferenceInput, 0, n)
		for i := 0; i < n; i++ {
			refs = append(refs, ReferenceInput{Type: "product_image", URL: fmt.Sprintf("https://img.example.com/p%d.jpg", i)})
		}
		return refs
	}
	for _, tc := range []struct {
		name    string
		refs    []ReferenceInput
		wantErr bool
	}{
		{name: "zero product images rejected", refs: nil, wantErr: true},
		{name: "one product image allowed", refs: productRefs(1), wantErr: false},
		{name: "fifty product images rejected", refs: productRefs(50), wantErr: true},
		{name: "six character images rejected", refs: append(
			productRefs(1),
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c1.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c2.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c3.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c4.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c5.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c6.jpg"},
		), wantErr: true},
		{name: "forty five product plus five characters allowed", refs: append(
			productRefs(45),
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c1.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c2.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c3.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c4.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c5.jpg"},
		), wantErr: false},
		{name: "forty nine product plus two characters rejected", refs: append(
			productRefs(49),
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c1.jpg"},
			ReferenceInput{Type: "character_image", URL: "https://img.example.com/c2.jpg"},
		), wantErr: true},
		{name: "forty nine product plus one character allowed", refs: append(productRefs(49), ReferenceInput{Type: "character_image", URL: "https://img.example.com/c.jpg"}), wantErr: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				_ = json.NewEncoder(w).Encode(map[string]any{"status": "queued", "request_id": "req-q"})
			}))
			defer srv.Close()
			g := NewHiggsfieldGenerator("id", "secret")
			g.BaseURL = srv.URL
			_, err := g.Submit(context.Background(), SceneRequest{
				Prompt: "p", DurationSeconds: 5, Resolution: "720p", References: tc.refs,
			})
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				if called {
					t.Fatal("network was called despite quota rejection")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !called {
				t.Fatal("expected network call")
			}
		})
	}
}

func TestHiggsfieldSubmitMapsVoiceAudioToAudioURLs(t *testing.T) {
	var rawBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&rawBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "queued", "request_id": "req-aud"})
	}))
	defer srv.Close()

	g := NewHiggsfieldGenerator("id", "secret")
	g.BaseURL = srv.URL

	// Without voice_audio, audio_urls must be omitted.
	_, err := g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", GenerateAudio: true,
		References: []ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := rawBody["audio_urls"]; exists {
		t.Fatalf("expected audio_urls to be omitted when no voice_audio given, got %v", rawBody["audio_urls"])
	}

	// With voice_audio, audio_urls must carry the URL.
	rawBody = nil
	_, err = g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", GenerateAudio: true,
		References: []ReferenceInput{
			{Type: "product_image", URL: "https://img.example.com/p.jpg"},
			{Type: "voice_audio", URL: "https://cdn.example.com/voice.wav"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	audioURLs, ok := rawBody["audio_urls"].([]any)
	if !ok || len(audioURLs) != 1 || audioURLs[0] != "https://cdn.example.com/voice.wav" {
		t.Fatalf("audio_urls = %v, want [https://cdn.example.com/voice.wav]", rawBody["audio_urls"])
	}

	// More than 10 audio URLs must be rejected before network call.
	refs := []ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}}
	for i := 0; i < 11; i++ {
		refs = append(refs, ReferenceInput{Type: "voice_audio", URL: fmt.Sprintf("https://cdn.example.com/v%d.wav", i)})
	}
	if _, err := g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", References: refs,
	}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported for >10 audio refs", err)
	}

	// bgm_audio and audio_reference map cleanly into audio_urls in exact order.
	rawBody = nil
	_, err = g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", GenerateAudio: true,
		References: []ReferenceInput{
			{Type: "product_image", URL: "https://img.example.com/p.jpg"},
			{Type: "voice_audio", URL: "https://cdn.example.com/cast.wav"},
			{Type: "audio_reference", URL: "https://cdn.example.com/narr.wav"},
			{Type: "bgm_audio", URL: "https://cdn.example.com/bgm.wav"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	audioURLs, ok = rawBody["audio_urls"].([]any)
	if !ok || len(audioURLs) != 3 ||
		audioURLs[0] != "https://cdn.example.com/cast.wav" ||
		audioURLs[1] != "https://cdn.example.com/narr.wav" ||
		audioURLs[2] != "https://cdn.example.com/bgm.wav" {
		t.Fatalf("audio_urls = %v, want [cast, narr, bgm]", rawBody["audio_urls"])
	}
}

func TestHiggsfieldSubmitMapsReferenceVideoToVideoURLs(t *testing.T) {
	var rawBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&rawBody)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "queued", "request_id": "req-vid"})
	}))
	defer srv.Close()

	g := NewHiggsfieldGenerator("id", "secret")
	g.BaseURL = srv.URL

	// Without reference_video, video_urls must be omitted.
	_, err := g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", GenerateAudio: true,
		References: []ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := rawBody["video_urls"]; exists {
		t.Fatalf("expected video_urls to be omitted when no reference_video given, got %v", rawBody["video_urls"])
	}

	// With reference_video, video_urls must carry the URL.
	rawBody = nil
	_, err = g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", GenerateAudio: true,
		References: []ReferenceInput{
			{Type: "product_image", URL: "https://img.example.com/p.jpg"},
			{Type: "reference_video", URL: "https://cdn.example.com/ref.mp4"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	videoURLs, ok := rawBody["video_urls"].([]any)
	if !ok || len(videoURLs) != 1 || videoURLs[0] != "https://cdn.example.com/ref.mp4" {
		t.Fatalf("video_urls = %v, want [https://cdn.example.com/ref.mp4]", rawBody["video_urls"])
	}

	// More than 10 video URLs must be rejected before network call.
	refs := []ReferenceInput{{Type: "product_image", URL: "https://img.example.com/p.jpg"}}
	for i := 0; i < 11; i++ {
		refs = append(refs, ReferenceInput{Type: "reference_video", URL: fmt.Sprintf("https://cdn.example.com/v%d.mp4", i)})
	}
	if _, err := g.Submit(context.Background(), SceneRequest{
		Prompt: "p", DurationSeconds: 5, Resolution: "720p", References: refs,
	}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported for >10 video refs", err)
	}
}
