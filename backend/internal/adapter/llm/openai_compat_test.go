package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAICompatNotConfigured(t *testing.T) {
	c := NewOpenAICompatClient("", "", "")
	if _, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestOpenAICompatGenerateCreativePlan(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message":       map[string]string{"content": `{"schemaVersion":"1.4","concept":"test"}`},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("sk-test", srv.URL, "")
	out, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{
		ProductTitle: "Serum",
		ProductFacts: []string{"price_thb: 199.00"},
		Unknowns:     []string{"brand"},
		Brief:        "review style",
		Format:       "9:16",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"schemaVersion":"1.4"`) {
		t.Fatalf("out = %q", out)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotPath != "/chat/completions" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotBody.Model != DefaultModel || gotBody.ResponseFormat == nil || gotBody.ResponseFormat.Type != "json_object" || gotBody.Stream {
		t.Fatalf("body = %+v", gotBody)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Fatalf("messages = %+v", gotBody.Messages)
	}
	if !strings.Contains(gotBody.Messages[0].Content, `schemaVersion "1.4"`) {
		t.Fatalf("system prompt has wrong schema version: %q", gotBody.Messages[0].Content)
	}
	for _, field := range []string{`"audience": "string"`, `"videoPrompt": "string"`, `"sceneId": "scene-01"`, `"durationSeconds": 5`, `"r2vPrompt": "string"`} {
		if !strings.Contains(gotBody.Messages[0].Content, field) {
			t.Fatalf("system prompt missing required field shape %s: %q", field, gotBody.Messages[0].Content)
		}
	}
	if !strings.Contains(gotBody.Messages[1].Content, "price_thb: 199.00") {
		t.Fatalf("user prompt missing facts: %q", gotBody.Messages[1].Content)
	}
}

func TestOpenAICompatCustomModel(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "zai-org/glm-5.3-flash")
	if _, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if gotBody.Model != "zai-org/glm-5.3-flash" {
		t.Fatalf("model = %q", gotBody.Model)
	}
}

func TestOpenAICompatJSONModeDisabled(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.JSONMode = false
	if _, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if gotBody.ResponseFormat != nil {
		t.Fatalf("response_format should be omitted, got %+v", gotBody.ResponseFormat)
	}
}

func TestOpenAICompatOpenAIErrorShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer srv.Close()
	c := NewOpenAICompatClient("bad", srv.URL, "")
	_, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"})
	if err == nil || !strings.Contains(err.Error(), "invalid api key") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenAICompatDeployErrorShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status_code":401,"message":"Invalid or expired token"}`))
	}))
	defer srv.Close()
	c := NewOpenAICompatClient("bad", srv.URL, "")
	_, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"})
	if err == nil || !strings.Contains(err.Error(), "Invalid or expired token") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenAICompatTopLevelMessageOn200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status_code":405,"message":"Your Organization is currently paused."}`))
	}))
	defer srv.Close()
	c := NewOpenAICompatClient("k", srv.URL, "")
	_, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"})
	if err == nil || !strings.Contains(err.Error(), "currently paused") {
		t.Fatalf("err = %v", err)
	}
}

func TestOpenAICompatMultimodalImages(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	_, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cf.shopee.co.th/file/a", "https://cf.shopee.co.th/file/b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Messages) != 2 {
		t.Fatalf("messages = %d", len(body.Messages))
	}
	// System message stays a plain string.
	if _, ok := body.Messages[0].Content.(string); !ok {
		t.Fatalf("system content should be a string, got %T", body.Messages[0].Content)
	}
	// User message becomes a multimodal array: text part + 2 image parts.
	parts, ok := body.Messages[1].Content.([]any)
	if !ok {
		t.Fatalf("user content should be an array, got %T", body.Messages[1].Content)
	}
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3 (text + 2 images)", len(parts))
	}
	first, _ := parts[0].(map[string]any)
	if first["type"] != "text" {
		t.Fatalf("first part type = %v", first["type"])
	}
	for i := 1; i < len(parts); i++ {
		p, _ := parts[i].(map[string]any)
		if p["type"] != "image_url" {
			t.Fatalf("part %d type = %v", i, p["type"])
		}
		img, _ := p["image_url"].(map[string]any)
		if img == nil || !strings.HasPrefix(img["url"].(string), "https://cf.shopee.co.th/file/") {
			t.Fatalf("part %d image_url = %v", i, p["image_url"])
		}
	}
}

func TestOpenAICompatImageCapAndBlankSkip(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	_, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{
		ProductTitle: "x",
		ProductImages: []string{
			"", "https://example.com/1.jpg", "https://example.com/2.jpg",
			"https://example.com/3.jpg", "https://example.com/4.jpg",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Count(string(raw), `"type":"image_url"`)
	if got != maxProductImages {
		t.Fatalf("image parts = %d, want %d (cap applied, blanks skipped)", got, maxProductImages)
	}
}

func TestOpenAICompatTextOnlyWhenNoImages(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	if _, err := c.GenerateCreativePlan(context.Background(), CreativeRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"image_url"`) {
		t.Fatalf("unexpected image parts in text-only request: %s", raw)
	}
	if !strings.Contains(string(raw), `"content":"`) {
		t.Fatalf("user content should stay a plain string: %s", raw)
	}
}

func TestOpenAICompatCheckPromptQA(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message": map[string]string{"content": `{"status":"warning","summary":"มีความเสี่ยง","issues":[{"severity":"warning","category":"continuity","shot":"Shot 2","message":"เสื้อเปียก","suggestion":"ระบุสภาพต่อเนื่อง"}]}`},
				"finish_reason": "stop",
			}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("sk-test", srv.URL, "")
	out, err := c.CheckPromptQA(context.Background(), QACheckRequest{
		ProductTitle:    "Serum",
		VideoPrompt:     "Create a 9:16 reel...",
		DurationSeconds: 15,
		ReferenceCount:  2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"status":"warning"`) {
		t.Fatalf("out = %q", out)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Fatalf("messages = %+v", gotBody.Messages)
	}
	if !strings.Contains(gotBody.Messages[0].Content, "Physics & Continuity Critic") {
		t.Fatalf("system prompt = %q", gotBody.Messages[0].Content)
	}
	if !strings.Contains(gotBody.Messages[1].Content, "Serum") || !strings.Contains(gotBody.Messages[1].Content, "Reference images available: 2") {
		t.Fatalf("user prompt = %q", gotBody.Messages[1].Content)
	}
}

func TestOpenAICompatCheckPromptQANotConfigured(t *testing.T) {
	c := NewOpenAICompatClient("", "", "")
	if _, err := c.CheckPromptQA(context.Background(), QACheckRequest{}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}
