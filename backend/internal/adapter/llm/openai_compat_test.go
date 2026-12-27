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
	"time"
)

func TestOpenAICompatNotConfigured(t *testing.T) {
	c := NewOpenAICompatClient("", "", "")
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestOpenAICompatGenerateVideoPromptPlan(t *testing.T) {
	var gotAuth, gotPath, gotAccept string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, line := range []string{
			`data: {"choices":[{"delta":{"content":"{\"schemaVersion\":\"1.4\","}}]}`,
			`data: {"choices":[{"delta":{"content":"\"concept\":\"test\"}"}}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`data: [DONE]`,
		} {
			_, _ = w.Write([]byte(line + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("sk-test", srv.URL, "")
	out, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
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
	if gotAccept != "text/event-stream" {
		t.Fatalf("accept = %q, want text/event-stream", gotAccept)
	}
	if gotBody.Model != DefaultModel || gotBody.ResponseFormat == nil || gotBody.ResponseFormat.Type != "json_object" || !gotBody.Stream {
		t.Fatalf("body = %+v", gotBody)
	}
	if len(gotBody.Messages) != 2 || gotBody.Messages[0].Role != "system" || gotBody.Messages[1].Role != "user" {
		t.Fatalf("messages = %+v", gotBody.Messages)
	}
	if !strings.Contains(gotBody.Messages[0].Content, `schemaVersion "2.0"`) {
		t.Fatalf("system prompt has wrong schema version: %q", gotBody.Messages[0].Content)
	}
	for _, field := range []string{`"overview"`, `"referenceMappings"`, `"objectInventory"`, `"shots"`, `FORBIDDEN fields`} {
		if !strings.Contains(gotBody.Messages[0].Content, field) {
			t.Fatalf("system prompt missing required v2.0 shape %s: %q", field, gotBody.Messages[0].Content)
		}
	}
	if !strings.Contains(gotBody.Messages[1].Content, "price_thb: 199.00") {
		t.Fatalf("user prompt missing facts: %q", gotBody.Messages[1].Content)
	}
	if !strings.Contains(gotBody.Messages[1].Content, "Target duration: 15s") {
		t.Fatalf("user prompt missing target duration: %q", gotBody.Messages[1].Content)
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
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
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
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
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
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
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
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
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
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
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
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:      "Serum",
		ProductImages:     []string{"https://cf.shopee.co.th/file/a", "https://cf.shopee.co.th/file/b"},
		CharacterImageURL: "https://example.com/character.jpg",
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
	// User message becomes a multimodal array: text + 2 labeled product
	// images + labeled character sheet.
	parts, ok := body.Messages[1].Content.([]any)
	if !ok {
		t.Fatalf("user content should be an array, got %T", body.Messages[1].Content)
	}
	if len(parts) != 7 {
		t.Fatalf("parts = %d, want 7 (text + 2x[label+image] + [label+character image])", len(parts))
	}
	first, _ := parts[0].(map[string]any)
	if first["type"] != "text" {
		t.Fatalf("first part type = %v", first["type"])
	}
	// Product image labels.
	label1, _ := parts[1].(map[string]any)
	if label1["text"] != "@Image1 (Product reference #1):" {
		t.Fatalf("label1 = %v", label1["text"])
	}
	label2, _ := parts[3].(map[string]any)
	if label2["text"] != "@Image2 (Product reference #2):" {
		t.Fatalf("label2 = %v", label2["text"])
	}
	// Character sheet label uses the user's full selection order (2 product
	// images + 1 character sheet = @Image3).
	label3, _ := parts[5].(map[string]any)
	if label3["text"] != "@Image3 (Character sheet reference):" {
		t.Fatalf("label3 = %v", label3["text"])
	}
	for _, i := range []int{2, 4, 6} {
		p, _ := parts[i].(map[string]any)
		if p["type"] != "image_url" {
			t.Fatalf("part %d type = %v", i, p["type"])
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
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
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
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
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
				"message":       map[string]string{"content": `{"status":"warning","summary":"มีความเสี่ยง","issues":[{"severity":"warning","category":"continuity","shot":"Shot 2","message":"เสื้อเปียก","suggestion":"ระบุสภาพต่อเนื่อง"}]}`},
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

// sseServer returns a test server that writes the given SSE lines with the
// given Content-Type, then keeps the connection open for hold before closing.
func sseServer(t *testing.T, contentType string, lines []string, hold time.Duration) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, line := range lines {
			_, _ = w.Write([]byte(line + "\n\n"))
			if flusher != nil {
				flusher.Flush()
			}
		}
		if hold > 0 {
			time.Sleep(hold)
		}
	}))
}

func TestOpenAICompatStreamDisabled(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"ok":true}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.SetStream(false)
	out, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("out = %q", out)
	}
	if gotBody.Stream {
		t.Fatalf("stream should be false, body = %+v", gotBody)
	}
}

func TestOpenAICompatStreamJSONFallback(t *testing.T) {
	// Stream stays enabled (default) but the server answers application/json.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"fallback":true}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	out, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"fallback":true}` {
		t.Fatalf("out = %q", out)
	}
}

func TestOpenAICompatStreamReasoningAndContent(t *testing.T) {
	srv := sseServer(t, "text/event-stream", []string{
		`data: {"choices":[{"delta":{"reasoning_content":"thinking..."}}]}`,
		`data: {"choices":[{"delta":{"reasoning":"more thinking"}}]}`,
		`data: {"choices":[{"delta":{"content":"{\"a\":"}}]}`,
		`data: {"choices":[{"delta":{"content":"1}"}}]}`,
		`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
	}, 0)
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	out, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"a":1}` {
		t.Fatalf("out = %q", out)
	}
}

func TestOpenAICompatStreamIdleTimeout(t *testing.T) {
	srv := sseServer(t, "text/event-stream", []string{
		`: keep-alive comment`,
		`data: {"choices":[{"delta":{"content":"partial"}}]}`,
	}, 3*time.Second)
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.SetTimeouts(10*time.Second, 200*time.Millisecond)
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err == nil || !strings.Contains(err.Error(), "idle timeout") {
		t.Fatalf("err = %v, want idle timeout", err)
	}
}

func TestOpenAICompatStreamChunkError(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want string
	}{
		{"openai_error", `data: {"error":{"message":"rate limited"}}`, "rate limited"},
		{"deploy_error", `data: {"status_code":429,"message":"quota exceeded"}`, "quota exceeded"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := sseServer(t, "text/event-stream", []string{tc.line}, 0)
			defer srv.Close()
			c := NewOpenAICompatClient("k", srv.URL, "")
			_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOpenAICompatStreamEmptyContent(t *testing.T) {
	srv := sseServer(t, "text/event-stream", []string{
		`data: {"choices":[{"delta":{"reasoning_content":"only thinking"}}]}`,
		`data: [DONE]`,
	}, 0)
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if !errors.Is(err, ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
}

func TestOpenAICompatMaxThinkingTokens(t *testing.T) {
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.SetMaxThinkingTokens(2048)
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if gotBody.MaxThinkingTokens != 2048 {
		t.Fatalf("max_thinking_tokens = %d, want 2048", gotBody.MaxThinkingTokens)
	}

	var raw2 []byte
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw2, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv2.Close()

	c2 := NewOpenAICompatClient("k", srv2.URL, "")
	if _, err := c2.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if len(raw2) == 0 {
		t.Fatalf("expected srv2 to receive request body")
	}
	if strings.Contains(string(raw2), "max_thinking_tokens") {
		t.Fatalf("max_thinking_tokens should be omitted when 0, got %s", raw2)
	}
}

func TestOpenAICompatNonStreamingNotKilledByIdleTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"slow_json":true}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.SetStream(false)
	c.SetTimeouts(2*time.Second, 100*time.Millisecond)
	out, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != `{"slow_json":true}` {
		t.Fatalf("out = %q, want %q", out, `{"slow_json":true}`)
	}
}

func TestOpenAICompatTotalTimeoutMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	c.SetStream(false)
	c.SetTimeouts(120*time.Millisecond, 100*time.Millisecond)
	_, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"})
	if err == nil || !strings.Contains(err.Error(), "total timeout after 120ms") {
		t.Fatalf("err = %v, want total timeout after 120ms", err)
	}
}

func TestOpenAICompatRefineReasoningSettings(t *testing.T) {
	newJSONServer := func(gotBody *chatRequest) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
			})
		}))
	}

	// DeepSeek / OpenAI-compat: reasoning_effort "none", no thinking cap.
	var deepseekBody chatRequest
	srv := newJSONServer(&deepseekBody)
	defer srv.Close()
	c := NewOpenAICompatClient("k", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetMaxThinkingTokens(2048)
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle: "x",
		IsRefine:     true,
	}); err != nil {
		t.Fatal(err)
	}
	if deepseekBody.ReasoningEffort != "none" {
		t.Fatalf("reasoning_effort = %q, want none", deepseekBody.ReasoningEffort)
	}
	if deepseekBody.MaxThinkingTokens != 0 {
		t.Fatalf("max_thinking_tokens = %d, want omitted on refine", deepseekBody.MaxThinkingTokens)
	}

	// GLM: minimum is "low".
	var glmBody chatRequest
	srv2 := newJSONServer(&glmBody)
	defer srv2.Close()
	c2 := NewOpenAICompatClient("k", srv2.URL, "zai-org/glm-5.3-flash")
	if _, err := c2.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle: "x",
		IsRefine:     true,
	}); err != nil {
		t.Fatal(err)
	}
	if glmBody.ReasoningEffort != "low" {
		t.Fatalf("reasoning_effort = %q, want low for zai-org/*", glmBody.ReasoningEffort)
	}
}

func TestOpenAICompatUserPromptTargetDuration(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:    "x",
		DurationSeconds: 30,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Target duration: 30s (5-6 shots)") {
		t.Fatalf("user prompt missing custom target duration: %s", raw)
	}
}
