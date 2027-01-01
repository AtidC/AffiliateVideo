package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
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
	for _, field := range []string{`"schemaVersion"`, `"overview"`, `"visualDirection"`, `"voiceDirection"`, `"characters"`, `"shots"`, `FORBIDDEN fields`} {
		if !strings.Contains(gotBody.Messages[0].Content, field) {
			t.Fatalf("system prompt missing required lean v2.0 shape %s: %q", field, gotBody.Messages[0].Content)
		}
	}
	for _, dropped := range []string{"character", "referenceMappings", "objectInventory", "performanceDirection", "soundPolicy", "cameraGrammar", "ending"} {
		forbiddenIdx := strings.Index(gotBody.Messages[0].Content, "FORBIDDEN fields")
		if forbiddenIdx == -1 || !strings.Contains(gotBody.Messages[0].Content[forbiddenIdx:], dropped) {
			t.Fatalf("system prompt FORBIDDEN fields missing dropped Stage 2 field %q: %q", dropped, gotBody.Messages[0].Content)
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
			"",
			"https://example.com/1.jpg", "https://example.com/2.jpg",
			"https://example.com/3.jpg", "https://example.com/4.jpg",
			"https://example.com/5.jpg", "https://example.com/6.jpg",
			"https://example.com/7.jpg", "https://example.com/8.jpg",
			"https://example.com/9.jpg", "https://example.com/10.jpg",
			"https://example.com/11.jpg",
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
	if !strings.Contains(gotBody.Messages[0].Content, "Product Factuality Critic") {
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

// TestThaiCreativeCraftAndHookEngine verifies the Part A prompt-craft upgrade:
// the hook engine block exists, the banned cliché blacklist is present, and
// the stale exemplar lines are gone from every branch.
func TestThaiCreativeCraftAndHookEngine(t *testing.T) {
	if !strings.Contains(creativeCorePrompt, "[THAI CREATIVE CRAFT & HOOK ENGINE]") {
		t.Fatalf("creativeCorePrompt missing [THAI CREATIVE CRAFT & HOOK ENGINE] block:\n%s", creativeCorePrompt)
	}
	for _, banned := range []string{
		"ตอบโจทย์", "ยกระดับ", "สัมผัสประสบการณ์", "โดดเด่นมีสไตล์", "คุ้มค่ามาก",
		"ไม่ผิดหวังแน่นอน", "ใครเจอปัญหาแบบเดียวกัน", "ลองดูชิ้นนี้ก่อน",
		"วันนี้มีของดีมาแนะนำ", "สวัสดีค่ะ", "สวัสดีครับทุกคน",
	} {
		if !strings.Contains(creativeCorePrompt, banned) {
			t.Fatalf("creativeCorePrompt missing banned cliché %q in blacklist", banned)
		}
	}
	for _, want := range []string{
		"Stop-Scroll First 2 Seconds",
		"Micro-Tension → Visual Payoff Arc",
		"Authentic Spoken Bangkok Thai",
		"Banned Cliché Blacklist",
		"De-stiffen Tone",
	} {
		if !strings.Contains(creativeCorePrompt, want) {
			t.Fatalf("creativeCorePrompt missing craft rule %q", want)
		}
	}
	// Stale exemplar lines must be gone from the whole playbook file.
	for _, stale := range []string{"ใครเจอปัญหาแบบเดียวกัน", "วาดเมื่อไหร่เนี่ย", "รีสตาร์ตวันใหม่"} {
		if strings.Contains(creativeFormatExemplar(domain.ArchetypeDialogueSkit, domain.VoiceModeCharacter), stale) {
			t.Fatalf("dialogue_skit exemplar still contains stale line %q", stale)
		}
		if strings.Contains(creativeFormatExemplar(domain.ArchetypeNarratedStory, domain.VoiceModeNarrator), stale) {
			t.Fatalf("narrated_story exemplar still contains stale line %q", stale)
		}
		if strings.Contains(creativeFormatExemplar(domain.ArchetypePresenter, domain.VoiceModeCharacter), stale) {
			t.Fatalf("presenter exemplar still contains stale line %q", stale)
		}
	}
	// Fresh exemplars must use neutral props, not real product facts.
	for _, prop := range []string{"ร่ม", "แว่นกันแดด", "กาแฟ"} {
		found := false
		for _, arch := range []string{domain.ArchetypeDialogueSkit, domain.ArchetypeNarratedStory, domain.ArchetypePresenter} {
			if strings.Contains(creativeFormatExemplar(arch, domain.VoiceModeCharacter), prop) {
				found = true
			}
		}
		if !found {
			t.Fatalf("fresh exemplars missing neutral prop %q", prop)
		}
	}
	// De-stiffen & kinetic craft: active presets keep their energy and kinetic camera cues;
	// quiet tone stays only in legacy emotional-drama and lifestyle-grwm.
	for _, want := range []string{
		"KINETIC CAMERA & EDITING CRAFT",
		"One Big Kinetic Move Per Shot",
		"Angle & Scale Contrast",
		"cut-on-action",
	} {
		if !strings.Contains(creativeCorePrompt, want) {
			t.Fatalf("creativeCorePrompt missing kinetic craft rule %q", want)
		}
	}
	for _, preset := range []string{"product-demo", "tryon-fit", "before-after", "pov-review", "problem-compare", "unboxing-asmr", "allure-dance", "relatable-comedy"} {
		arch := domain.ResolveArchetype(preset, "")
		if strings.Contains(creativeArchetypePlaybook(arch, preset), "understated") {
			t.Fatalf("preset %s playbook must not carry understated tone", preset)
		}
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeDialogueSkit, "emotional-drama"), "understated") {
		t.Fatalf("emotional-drama playbook should keep understated tone")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeNarratedStory, "lifestyle-grwm"), "understated") {
		t.Fatalf("lifestyle-grwm playbook should keep understated tone")
	}
	// Preset DNA upgrades.
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeVisualProof, "product-demo"), "Kinetic Demo Proof") {
		t.Fatalf("product-demo playbook missing Kinetic Demo Proof DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypePresenter, "pov-review"), "Candid Behind-Camera Voice") {
		t.Fatalf("pov-review playbook missing Candid Behind-Camera Voice DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeVisualProof, "tryon-fit"), "Buyer-Fear Hook") {
		t.Fatalf("tryon-fit playbook missing Buyer-Fear Hook DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeVisualProof, "before-after"), "Relatable Irritation Hook") {
		t.Fatalf("before-after playbook missing Relatable Irritation Hook DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypePresenter, "problem-compare"), "Sharp Contrast Engine") {
		t.Fatalf("problem-compare playbook missing Sharp Contrast Engine DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeVisualRhythm, "allure-dance"), "Kinetic Rhythm Direction") {
		t.Fatalf("allure-dance playbook missing Kinetic Rhythm Direction DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeVisualASMR, "unboxing-asmr"), "cut-on-action") {
		t.Fatalf("unboxing-asmr playbook missing snappy cut-on-action DNA")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeDialogueSkit, "relatable-comedy"), "deadpan pause beat 0.5–1.5s") {
		t.Fatalf("relatable-comedy playbook missing mandatory deadpan pause beat")
	}
	if !strings.Contains(creativeArchetypePlaybook(domain.ArchetypeDialogueSkit, "emotional-drama"), "Visual Subtext") {
		t.Fatalf("emotional-drama playbook missing tangible life detail / visual subtext DNA")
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

func TestOpenAICompatCompileHappyWanPrompt(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"schemaVersion":"2.0"}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "compiler-model")
	_, err := c.CompileHappyWanPrompt(context.Background(), CompileRequest{
		ProductTitle:      "กระเป๋าเดินทาง",
		StoryboardJSON:    `{"overview":"รีวิวกระเป๋า"}`,
		ProductImages:     []string{"https://example.com/1.jpg", "https://example.com/2.jpg"},
		CharacterImageURL: "https://example.com/char.jpg",
		DurationSeconds:   15,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{
		"master Cinematographer",
		"Physics Supervisor",
		`"model":"compiler-model"`,
		"รีวิวกระเป๋า",
		"@Image1 (Product reference #1):",
		"@Image2 (Product reference #2):",
		"@Image3 (Character sheet reference):",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("compile payload missing %q:\n%s", want, got)
		}
	}
}

func TestOpenAICompatCheckPromptQAAttachesProductImages(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"status":"warning","summary":"คำเคลมไม่ตรงรูป","issues":[{"severity":"warning","category":"factuality","shot":"Shot 2","message":"ไม่ใช่ลายพิมพ์"}]}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "")
	if _, err := c.CheckPromptQA(context.Background(), QACheckRequest{
		ProductTitle:    "เสื้อปาดไหล่",
		VideoPrompt:     "test prompt",
		DurationSeconds: 15,
		ReferenceCount:  2,
		ProductImages:   []string{"https://example.com/1.jpg", "https://example.com/2.jpg"},
	}); err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{
		"factuality",
		"@Image1 (Product reference #1):",
		"@Image2 (Product reference #2):",
		"https://example.com/1.jpg",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("qa payload missing %q:\n%s", want, got)
		}
	}
}

func TestOpenAICompatNeverSendsVideoOrAudioURLsToDeepSeek(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"schemaVersion":"2.0"}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	secretVideoURL := "https://cdn.example.com/secret-ref-video.mp4"
	secretAudioURL := "https://cdn.example.com/secret-voice.wav"
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:  "หม้อทอดไฟฟ้า",
		ProductImages: []string{"https://example.com/product.jpg"},
		VoiceAudioURL: secretAudioURL,
		VoiceMode:     "character",
		VideoRefs: []VideoRefSpec{
			{
				URL:        secretVideoURL,
				StartSec:   5,
				EndSec:     10,
				Purpose:    "demo_action",
				Note:       "ท่าเทเฟรนช์ฟรายส์ลงตะกร้า",
				TimingHint: "ช่วงสาธิตสินค้า",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	payload := string(raw)
	if strings.Contains(payload, secretVideoURL) {
		t.Fatalf("video URL leaked into DeepSeek LLM payload:\n%s", payload)
	}
	if strings.Contains(payload, secretAudioURL) {
		t.Fatalf("audio URL leaked into DeepSeek LLM payload:\n%s", payload)
	}
	for _, want := range []string{"@Video1", "00:05–00:10", "product demo action", "ช่วงสาธิตสินค้า", "@Audio1"} {
		if !strings.Contains(payload, want) {
			t.Fatalf("LLM payload missing metadata %q:\n%s", want, payload)
		}
	}
}

func TestOpenAICompatModularPlaybooksAndVoiceModes(t *testing.T) {
	cases := []struct {
		name      string
		presetID  string
		voiceMode string
		brief     string
		wants     []string
		forbids   []string
	}{
		{
			name:      "product-demo visual_proof with Raw Smartphone UGC and empty brief",
			presetID:  "product-demo",
			voiceMode: "character",
			wants:     []string{"VISUAL PROOF — RAW SMARTPHONE UGC", "product-demo", "Kinetic Demo Proof", "2-Second Rule", "No user brief provided"},
			forbids:   []string{"NO SPEECH — STRICT OVERRIDE", "Series / Story Bible"},
		},
		{
			name:      "pov-review presenter with offscreen_person voice mode",
			presetID:  "pov-review",
			voiceMode: "offscreen_person",
			wants:     []string{"PRESENTER / SOLVE & EXPLAIN", "pov-review", "OFF-SCREEN PERSON", "Raw Smartphone UGC"},
			forbids:   []string{"NO SPEECH — STRICT OVERRIDE"},
		},
		{
			name:      "before-after visual_proof with Raw Smartphone UGC and empty brief",
			presetID:  "before-after",
			voiceMode: "character",
			wants:     []string{"VISUAL PROOF — RAW SMARTPHONE UGC", "before-after", "2-Second Rule", "No user brief provided"},
			forbids:   []string{"NO SPEECH — STRICT OVERRIDE", "Series / Story Bible"},
		},
		{
			name:      "tryon-fit visual_proof",
			presetID:  "tryon-fit",
			voiceMode: "character",
			brief:     "ถ่ายหน้ากระจกห้องนอนแสงเช้า",
			wants:     []string{"VISUAL PROOF — RAW SMARTPHONE UGC", "tryon-fit", "Raw Smartphone UGC", "ถ่ายหน้ากระจกห้องนอนแสงเช้า"},
			forbids:   []string{"No user brief provided"},
		},
		{
			name:      "unboxing-asmr with none voice mode",
			presetID:  "unboxing-asmr",
			voiceMode: "none",
			wants:     []string{"VISUAL PROOF / ASMR", "unboxing-asmr", "NO SPEECH — STRICT OVERRIDE", "Voice mode: NONE", "Raw Smartphone UGC"},
			forbids:   []string{"Audio reference label: @Audio1"},
		},
		{
			name:      "allure-dance visual_rhythm with NSFW-safe phrasing and upbeat music",
			presetID:  "allure-dance",
			voiceMode: "none",
			wants:     []string{"VISUAL RHYTHM — ALLURE & DANCE", "NSFW-Safe Phrasing Lock", "tasteful allure", "fashionable silhouette", "ดนตรีป๊อปจังหวะสนุก"},
			forbids:   []string{"Audio reference label: @Audio1", "Raw Smartphone UGC look"},
		},
		{
			name:      "emotional-drama standalone dialogue_skit",
			presetID:  "emotional-drama",
			voiceMode: "character",
			wants:     []string{"DIALOGUE / SKIT — STANDALONE", "emotional-drama", "multi-section score progression"},
			forbids:   []string{"Series / Story Bible", "serialized mini-drama"},
		},
		{
			name:      "relatable-comedy standalone dialogue_skit",
			presetID:  "relatable-comedy",
			voiceMode: "character",
			wants:     []string{"DIALOGUE / SKIT — STANDALONE", "relatable-comedy", "0.5–1.5s"},
		},
		{
			name:      "lifestyle-grwm narrated_story with narrator voice mode",
			presetID:  "lifestyle-grwm",
			voiceMode: "narrator",
			wants:     []string{"NARRATED STORY / LIFESTYLE GRWM", "lifestyle-grwm", "NARRATOR VOICE-OVER"},
		},
		{
			name:      "problem-compare presenter with Raw Smartphone UGC",
			presetID:  "problem-compare",
			voiceMode: "character",
			wants:     []string{"PRESENTER / SOLVE & EXPLAIN", "problem-compare", "Raw Smartphone UGC"},
		},
		{
			name:      "edutainment-tips presenter",
			presetID:  "edutainment-tips",
			voiceMode: "character",
			wants:     []string{"PRESENTER / SOLVE & EXPLAIN", "edutainment-tips"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody chatRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&gotBody)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]string{"content": `{"schemaVersion":"2.0"}`}}},
				})
			}))
			defer srv.Close()

			c := NewOpenAICompatClient("k", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
			if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
				ProductTitle:    "แก้วกาแฟ",
				PresetID:        tc.presetID,
				VoiceMode:       tc.voiceMode,
				Brief:           tc.brief,
				VoiceAudioURL:   "https://cdn.example.com/voice.wav",
				DurationSeconds: 20,
			}); err != nil {
				t.Fatal(err)
			}
			var combined strings.Builder
			for _, m := range gotBody.Messages {
				combined.WriteString(m.Content)
				combined.WriteByte('\n')
			}
			payload := combined.String()
			for _, w := range tc.wants {
				if !strings.Contains(payload, w) {
					t.Fatalf("missing %q in payload", w)
				}
			}
			for _, f := range tc.forbids {
				if strings.Contains(payload, f) {
					t.Fatalf("unexpected %q in payload", f)
				}
			}
		})
	}
}

func TestOpenAICompatCompilerGuidanceForVisualProofAndRhythm(t *testing.T) {
	cases := []struct {
		presetID  string
		archetype string
		voiceMode string
		wants     []string
	}{
		{
			presetID:  "product-demo",
			archetype: "visual_proof",
			voiceMode: "character",
			wants:     []string{"COMPILER FOCUS: VISUAL PROOF", "KINETIC CAMERA", "One Big Kinetic Move Per Shot", "raw smartphone UGC", "never sterile glossy TV commercial"},
		},
		{
			presetID:  "pov-review",
			archetype: "presenter",
			voiceMode: "offscreen_person",
			wants:     []string{"COMPILER FOCUS: PRESENTER", "first-person POV realism", "One Big Kinetic Move Per Shot"},
		},
		{
			presetID:  "before-after",
			archetype: "visual_proof",
			voiceMode: "character",
			wants:     []string{"COMPILER FOCUS: VISUAL PROOF", "raw smartphone UGC", "never sterile glossy TV commercial"},
		},
		{
			presetID:  "allure-dance",
			archetype: "visual_rhythm",
			voiceMode: "none",
			wants:     []string{"COMPILER FOCUS: VISUAL RHYTHM", "NSFW-Safe Moderation Lock", "tasteful allure", "NO human speech"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.presetID, func(t *testing.T) {
			var raw []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ = io.ReadAll(r.Body)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]string{"content": `{"schemaVersion":"2.0"}`}}},
				})
			}))
			defer srv.Close()

			c := NewOpenAICompatClient("k", srv.URL, "compiler-model")
			if _, err := c.CompileHappyWanPrompt(context.Background(), CompileRequest{
				ProductTitle:    "เดรสทรงเอ",
				PresetID:        tc.presetID,
				Archetype:       tc.archetype,
				VoiceMode:       tc.voiceMode,
				StoryboardJSON:  `{"schemaVersion":"2.0","shots":[]}`,
				DurationSeconds: 15,
			}); err != nil {
				t.Fatal(err)
			}
			payload := strings.ToLower(string(raw))
			for _, w := range tc.wants {
				if !strings.Contains(payload, strings.ToLower(w)) {
					t.Fatalf("compile payload missing %q", w)
				}
			}
		})
	}
}

func TestOpenAICompatCastAndClipAudioPromptEmissions(t *testing.T) {
	var raw []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ = io.ReadAll(r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": `{"schemaVersion":"2.0"}`}}},
		})
	}))
	defer srv.Close()

	c := NewOpenAICompatClient("k", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	secretMayImg := "https://cdn.example.com/secret-may.jpg"
	secretMayAud := "https://cdn.example.com/secret-may.wav"
	secretNarrAud := "https://cdn.example.com/secret-narrator.wav"
	secretBGMAud := "https://cdn.example.com/secret-bgm.wav"

	cast := []domain.CastMemberSpec{
		{
			Name: "น้องเมย์", VisualSource: domain.VisualSourceSaved, ImageURL: secretMayImg,
			VoiceSource: domain.VoiceSourceVoiceReference,
			AudioURL:    secretMayAud,
		},
		{
			Name: "คนหลังกล้อง", VisualSource: domain.VisualSourceOffscreen,
			VoiceSource: domain.VoiceSourceVocalTrack,
			AudioURL:    "https://cdn.example.com/secret-behind.wav",
		},
		{
			Name: "แมว", VisualSource: domain.VisualSourceAI, VoiceSource: domain.VoiceSourceAI,
		},
	}
	clipAudio := &domain.ClipAudioSpec{
		Narrator: domain.NarratorAudioSpec{
			Enabled: true, Source: domain.VoiceSourceVoiceReference, AudioURL: secretNarrAud,
		},
		BGM: domain.BGMAudioSpec{
			Mode: domain.BGMModeBGMReference, AudioURL: secretBGMAud,
		},
	}

	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:  "ครีมกันแดด",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		Cast:          cast,
		ClipAudio:     clipAudio,
	}); err != nil {
		t.Fatal(err)
	}
	payload := string(raw)
	for _, secret := range []string{secretMayImg, secretMayAud, secretNarrAud, secretBGMAud, "https://cdn.example.com/secret-behind.wav"} {
		if strings.Contains(payload, secret) {
			t.Fatalf("raw URL leaked into LLM prompt: %s", secret)
		}
	}
	for _, want := range []string{
		"@Image2 is the character sheet reference for น้องเมย์.",
		"may naturally switch per shot between on-screen synced dialogue, off-screen voice during product close-ups, inner monologue (NO lip-sync), and silent beats.",
		"Use @Audio1 for น้องเมย์'s voice timbre only (ignore original words/noise).",
		"When คนหลังกล้อง speaks, use the audio track from @Audio2 directly",
		"Use @Audio3 for Narrator VO's voice timbre only (ignore original words/noise).",
		"Use @Audio4 as BGM throughout the clip.",
	} {
		if !strings.Contains(payload, want) {
			t.Fatalf("Generate payload missing %q:\n%s", want, payload)
		}
	}
	for _, forbidden := range []string{
		"น้องเมย์'s lines are inner monologue",
		"แมว does NOT speak or lip-sync",
	} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("Generate payload must not force speakingRole %q:\n%s", forbidden, payload)
		}
	}

	// Verify noSpeech=true drops cast & narrator speech @AudioN while keeping BGM as @Audio1.
	raw = nil
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:  "ครีมกันแดด",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		Cast:          cast,
		ClipAudio: &domain.ClipAudioSpec{
			NoSpeech: true,
			Narrator: domain.NarratorAudioSpec{Enabled: true, Source: domain.VoiceSourceVoiceReference, AudioURL: secretNarrAud},
			BGM:      domain.BGMAudioSpec{Mode: domain.BGMModeBGMReference, AudioURL: secretBGMAud},
		},
	}); err != nil {
		t.Fatal(err)
	}
	noSpeechPayload := string(raw)
	for _, want := range []string{
		"No Speech: ENABLED",
		"Use @Audio1 as BGM throughout the clip.",
	} {
		if !strings.Contains(noSpeechPayload, want) {
			t.Fatalf("noSpeech payload missing %q:\n%s", want, noSpeechPayload)
		}
	}
	for _, forbidden := range []string{"@Audio2", "@Audio3", "@Audio4", "Use @Audio1 for น้องเมย์"} {
		if strings.Contains(noSpeechPayload, forbidden) {
			t.Fatalf("noSpeech payload must drop speech ref %q:\n%s", forbidden, noSpeechPayload)
		}
	}

	// Verify bgm.mode=none emits explicit instruction and Compile uses the same deterministic refs.
	raw = nil
	if _, err := c.CompileHappyWanPrompt(context.Background(), CompileRequest{
		ProductTitle:   "ครีมกันแดด",
		StoryboardJSON: `{"schemaVersion":"2.0","shots":[]}`,
		ProductImages:  []string{"https://cdn.example.com/p1.jpg"},
		Cast:           []domain.CastMemberSpec{{Name: "เมย์", VisualSource: domain.VisualSourceAI, VoiceSource: domain.VoiceSourceAI, VoiceTraits: "หญิงวัย 25 เสียงใส"}},
		ClipAudio:      &domain.ClipAudioSpec{BGM: domain.BGMAudioSpec{Mode: domain.BGMModeNone}},
	}); err != nil {
		t.Fatal(err)
	}
	compiledPayload := string(raw)
	for _, want := range []string{
		"No background music or score.",
		"traits: หญิงวัย 25 เสียงใส",
	} {
		if !strings.Contains(compiledPayload, want) {
			t.Fatalf("Compile payload missing %q:\n%s", want, compiledPayload)
		}
	}

	// Verify bgm.mode=ai with optional bgm.prompt emits brief into LLM payload.
	raw = nil
	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{
		ProductTitle:  "ครีมกันแดด",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		ClipAudio:     &domain.ClipAudioSpec{BGM: domain.BGMAudioSpec{Mode: domain.BGMModeAI, Prompt: "lo-fi ชิล ๆ เบา ๆ"}},
	}); err != nil {
		t.Fatal(err)
	}
	bgmBriefPayload := string(raw)
	if !strings.Contains(bgmBriefPayload, "(brief: lo-fi ชิล ๆ เบา ๆ)") {
		t.Fatalf("BGM brief payload missing expected brief:\n%s", bgmBriefPayload)
	}
}

func TestStreamSummaryOrdersMetadataBeforeContentAndKeepsUTF8Tail(t *testing.T) {
	tailMarker := "ปิดท้ายภาษาไทย}"
	longContent := `{"overview":"` + strings.Repeat("ทดสอบสตรีมยาว ", 400) + tailMarker
	raw := streamSummary(longContent, 120, 999, 450, "length")

	if !json.Valid(raw) {
		t.Fatalf("streamSummary produced invalid JSON")
	}
	if !utf8.Valid(raw) {
		t.Fatalf("streamSummary produced invalid UTF-8")
	}

	s := string(raw)
	if strings.Contains(s, `"content":`) {
		t.Fatalf("compact streamSummary must not embed raw content: %s", s)
	}
	for _, field := range []string{`"ttft_ms":450`, `"chunks":999`, `"reasoning_chars":120`, `"content_chars":`, `"finish_reason":"length"`, `"content_tail":`} {
		if !strings.Contains(s, field) {
			t.Fatalf("missing field %s in %s", field, s)
		}
	}

	var parsed llmStreamSummary
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if !strings.HasSuffix(parsed.ContentTail, tailMarker) {
		t.Fatalf("content_tail = %q, want suffix %q", parsed.ContentTail, tailMarker)
	}
	if !utf8.ValidString(parsed.ContentTail) {
		t.Fatalf("content_tail is not valid UTF-8")
	}
}

func TestPlaybooksRemoveHardcodedFaceHideAndSoftenOverrides(t *testing.T) {
	unconditionalLine := "Ignore any cropped or blurred face regions on product reference images"
	if strings.Contains(creativeCorePrompt, unconditionalLine) {
		t.Fatalf("creativeCorePrompt must not contain unconditional cropped/blurred face line")
	}
	if strings.Contains(compilerCorePrompt, unconditionalLine) {
		t.Fatalf("compilerCorePrompt must not contain unconditional cropped/blurred face line")
	}
	if !strings.Contains(creativeCorePrompt, "by default unless the user brief asks to preserve the setting/look/composition") {
		t.Fatalf("creativeCorePrompt should soften store backgrounds rule")
	}
	if !strings.Contains(creativeCorePrompt, "unless the user brief explicitly asks to retain the reference photo's full styling/accessories/scene") {
		t.Fatalf("creativeCorePrompt should soften No Stray Props rule")
	}
	if !strings.Contains(compilerCorePrompt, "unless the user brief asks to preserve the setting/composition") {
		t.Fatalf("compilerCorePrompt referenceMappings example should soften store backgrounds")
	}
	for _, tc := range []struct {
		name string
		text string
	}{
		{"creative visual_proof", creativeArchetypePlaybook(domain.ArchetypeVisualProof, "tryon-fit")},
		{"creative product-demo", creativeArchetypePlaybook(domain.ArchetypeVisualProof, "product-demo")},
		{"creative pov-review", creativeArchetypePlaybook(domain.ArchetypePresenter, "pov-review")},
		{"creative before-after", creativeArchetypePlaybook(domain.ArchetypeVisualProof, "before-after")},
		{"compiler visual_proof", compilerArchetypeGuidance(domain.ArchetypeVisualProof, "before-after")},
		{"compiler visual_asmr", compilerArchetypeGuidance(domain.ArchetypeVisualASMR, "unboxing-asmr")},
		{"compiler pov-review", compilerArchetypeGuidance(domain.ArchetypePresenter, "pov-review")},
		{"compiler problem-compare", compilerArchetypeGuidance(domain.ArchetypePresenter, "problem-compare")},
	} {
		if !strings.Contains(tc.text, "unless the user brief") && !strings.Contains(tc.text, "เว้นแต่ user brief") {
			t.Errorf("%s should allow user brief override:\n%s", tc.name, tc.text)
		}
	}
	stylePrompt := buildUserPrompt(PromptRequest{ProductTitle: "เดรส", PresetID: "tryon-fit"})
	if !strings.Contains(stylePrompt, "unless the user brief explicitly asks to match the setting, lighting, or lookbook composition") {
		t.Fatalf("buildUserPrompt Style lock should allow user brief override:\n%s", stylePrompt)
	}
}

func TestPromptTemplatesCharacterTraitsAndProductImageEdits(t *testing.T) {
	productImages := []string{
		"https://cdn.example.com/p1.jpg",
		"https://cdn.example.com/p2.jpg",
		"https://cdn.example.com/p3.jpg",
	}

	// 1. AI cast with visualTraits emits requested appearance and NO cropped/blurred instructions.
	aiPrompt := buildUserPrompt(PromptRequest{
		ProductTitle:      "เสื้อยืด",
		ProductImages:     productImages,
		ProductImageEdits: []string{"crop_head", "blur_face", "none"},
		Cast: []domain.CastMemberSpec{
			{Name: "มายด์", VisualSource: domain.VisualSourceAI, VisualTraits: "หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า", VoiceSource: domain.VoiceSourceAI},
		},
	})
	if !strings.Contains(aiPrompt, "(requested appearance: หญิงไทยวัย 25 หุ่นอวบ ผมประบ่า)") {
		t.Fatalf("aiPrompt missing visualTraits requested appearance:\n%s", aiPrompt)
	}
	if strings.Contains(aiPrompt, "intentionally cropped") || strings.Contains(aiPrompt, "intentionally blurred") {
		t.Fatalf("aiPrompt must not emit cropped/blurred instructions for AI cast:\n%s", aiPrompt)
	}

	// 2. Saved cast with face + body (no hair) emits trait-specific Retain/Ignore with body shape wording.
	savedCast := []domain.CastMemberSpec{
		{
			Name:            "สาวอวบ",
			VisualSource:    domain.VisualSourceSaved,
			ImageURL:        "https://cdn.example.com/char.jpg",
			ReferenceTraits: []string{"face", "body"},
			VoiceSource:     domain.VoiceSourceAI,
		},
	}
	savedPrompt := buildUserPrompt(PromptRequest{
		ProductTitle:      "เสื้อครอป",
		ProductImages:     productImages,
		ProductImageEdits: []string{"blur_face", "none", "crop_head"},
		Cast:              savedCast,
	})
	for _, want := range []string{
		"anchored to @Image4",
		"facial structure and identity",
		"real body shape and proportions",
		"ignore any conflicting facial structure and identity, body shape and proportions on store models in @Image1..@Image3",
		"unselected traits (hairstyle and hair color) may adapt naturally to the product photo/scene",
		"@Image1 has its model face intentionally blurred",
		"@Image3 has its top/head region intentionally cropped",
	} {
		if !strings.Contains(savedPrompt, want) {
			t.Fatalf("savedPrompt missing %q:\n%s", want, savedPrompt)
		}
	}
	if strings.Contains(savedPrompt, "in referenceMappings for @Image4") {
		t.Fatalf("Stage 1 buildUserPrompt must omit referenceMappings directive:\n%s", savedPrompt)
	}
	if strings.Contains(savedPrompt, "@Image2 has its") {
		t.Fatalf("savedPrompt must not emit edit instruction for unedited @Image2:\n%s", savedPrompt)
	}

	// 3. Refine branch & Compile prompt also emit targeted edit instructions only for edited indices.
	refinePrompt := buildUserPrompt(PromptRequest{
		Feedback:          "ทำให้ดูเป็นธรรมชาติขึ้น",
		CurrentPlan:       `{"schemaVersion":"2.0"}`,
		ProductImages:     productImages,
		ProductImageEdits: []string{"none", "blur_face", "none"},
		Cast:              savedCast,
	})
	if !strings.Contains(refinePrompt, "@Image2 has its model face intentionally blurred") {
		t.Fatalf("refinePrompt missing targeted @Image2 blur instruction:\n%s", refinePrompt)
	}
	if strings.Contains(refinePrompt, "@Image1 has its") || strings.Contains(refinePrompt, "@Image3 has its") {
		t.Fatalf("refinePrompt emitted unexpected edit lines:\n%s", refinePrompt)
	}

	compilePrompt := buildCompileUserPrompt(CompileRequest{
		ProductTitle:      "เสื้อครอป",
		StoryboardJSON:    `{"schemaVersion":"2.0","shots":[]}`,
		ProductImages:     productImages,
		ProductImageEdits: []string{"crop_head", "none", "none"},
		Cast:              savedCast,
	})
	if !strings.Contains(compilePrompt, "@Image1 has its top/head region intentionally cropped") {
		t.Fatalf("compilePrompt missing targeted @Image1 crop instruction:\n%s", compilePrompt)
	}
	if !strings.Contains(compilePrompt, "in referenceMappings for @Image4: Retain MUST explicitly include facial structure and identity, real body shape and proportions (and NEVER include unselected traits); Ignore MUST explicitly exclude original outfit/clothing on the character image, studio background/sheet layout, and unselected traits (hairstyle and hair color)") {
		t.Fatalf("Stage 2 compilePrompt (non-grid) must retain referenceMappings directive:\n%s", compilePrompt)
	}
	if strings.Contains(compilePrompt, "@Image2 has its") || strings.Contains(compilePrompt, "@Image3 has its") {
		t.Fatalf("compilePrompt emitted unexpected edit lines:\n%s", compilePrompt)
	}

	// 4. Default empty referenceTraits expands to all 3 traits (face, hair, body).
	defaultTraitPrompt := buildUserPrompt(PromptRequest{
		ProductTitle:  "เดรส",
		ProductImages: productImages[:1],
		Cast: []domain.CastMemberSpec{
			{Name: "เมย์", VisualSource: domain.VisualSourceUpload, ImageURL: "https://cdn.example.com/u.jpg", VoiceSource: domain.VoiceSourceAI},
		},
	})
	for _, want := range []string{
		"facial structure and identity, hairstyle and hair color, real body shape and proportions",
		"on store models in @Image1",
	} {
		if !strings.Contains(defaultTraitPrompt, want) {
			t.Fatalf("defaultTraitPrompt missing %q:\n%s", want, defaultTraitPrompt)
		}
	}
	if strings.Contains(defaultTraitPrompt, "unselected traits") {
		t.Fatalf("defaultTraitPrompt should have no unselected traits:\n%s", defaultTraitPrompt)
	}
	if strings.Contains(defaultTraitPrompt, "intentionally cropped") || strings.Contains(defaultTraitPrompt, "intentionally blurred") {
		t.Fatalf("defaultTraitPrompt must not emit edit instructions when productImageEdits is empty:\n%s", defaultTraitPrompt)
	}

	// 5. Offscreen cast never emits cropped/blurred instructions even if edits are supplied.
	offscreenPrompt := buildUserPrompt(PromptRequest{
		ProductTitle:      "แก้วน้ำ",
		ProductImages:     productImages,
		ProductImageEdits: []string{"crop_head", "blur_face", "none"},
		Cast: []domain.CastMemberSpec{
			{Name: "คนหลังกล้อง", VisualSource: domain.VisualSourceOffscreen, ImageURL: "https://cdn.example.com/ignored.jpg", VoiceSource: domain.VoiceSourceAI},
		},
	})
	if strings.Contains(offscreenPrompt, "intentionally cropped") || strings.Contains(offscreenPrompt, "intentionally blurred") {
		t.Fatalf("offscreenPrompt must not emit edit instructions:\n%s", offscreenPrompt)
	}
}

func TestPlaybooksAndTemplatesUseCanonicalV25Beats(t *testing.T) {
	// Core creative and compiler prompts must use canonical beats[] without flat shot silos.
	for _, tc := range []struct {
		name string
		text string
	}{
		{"creativeCorePrompt", creativeCorePrompt},
		{"compilerCorePrompt", compilerCorePrompt},
	} {
		if !strings.Contains(tc.text, `"beats"`) || !strings.Contains(tc.text, `"direction"`) {
			t.Fatalf("%s missing canonical direction beats schema", tc.name)
		}
		for _, flat := range []string{`"action":`, `"camera":`, `"dialogue":`, `"audio":`} {
			if strings.Contains(tc.text, flat) {
				t.Errorf("%s must not emit redundant flat shot field %s", tc.name, flat)
			}
		}
	}

	// Verify all 5 format exemplars emit beats[] only (no flat shot fields).
	exemplars := []struct {
		name      string
		archetype string
		voiceMode string
		wants     []string
		forbids   []string
	}{
		{
			name:      "visual_rhythm_none",
			archetype: domain.ArchetypeVisualRhythm,
			voiceMode: domain.VoiceModeNone,
			wants:     []string{`"type": "direction"`},
			forbids:   []string{`"type": "line"`, `"type": "action"`, `"type": "sfx"`, `"action":`, `"camera":`, `"dialogue":`, `"audio":`},
		},
		{
			name:      "asmr_none",
			archetype: domain.ArchetypeVisualASMR,
			voiceMode: domain.VoiceModeNone,
			wants:     []string{`"type": "direction"`},
			forbids:   []string{`"type": "line"`, `"type": "action"`, `"type": "sfx"`, `"action":`, `"camera":`, `"dialogue":`, `"audio":`},
		},
		{
			name:      "dialogue_skit",
			archetype: domain.ArchetypeDialogueSkit,
			voiceMode: domain.VoiceModeCharacter,
			wants:     []string{`"type": "direction"`, `"mode": "synced"`, `"mode": "offscreen"`},
			forbids:   []string{`"type": "action"`, `"type": "sfx"`, `"action":`, `"camera":`, `"dialogue":`, `"audio":`},
		},
		{
			name:      "narrated_story_vo",
			archetype: domain.ArchetypeNarratedStory,
			voiceMode: domain.VoiceModeNarrator,
			wants:     []string{`"type": "direction"`, `"mode": "vo"`},
			forbids:   []string{`"type": "action"`, `"type": "sfx"`, `"action":`, `"camera":`, `"dialogue":`, `"audio":`},
		},
		{
			name:      "presenter_simultaneous_sequential",
			archetype: domain.ArchetypePresenter,
			voiceMode: domain.VoiceModeCharacter,
			wants:     []string{`"type": "direction"`, `"mode": "synced"`, "เพลงหยุดกะทันหัน", "zoom in"},
			forbids:   []string{`"type": "action"`, `"type": "sfx"`, `"action":`, `"camera":`, `"dialogue":`, `"audio":`},
		},
	}
	for _, ex := range exemplars {
		got := creativeFormatExemplar(ex.archetype, ex.voiceMode)
		for _, w := range ex.wants {
			if !strings.Contains(got, w) {
				t.Errorf("exemplar %s missing %q:\n%s", ex.name, w, got)
			}
		}
		for _, f := range ex.forbids {
			if strings.Contains(got, f) {
				t.Errorf("exemplar %s must not contain %q:\n%s", ex.name, f, got)
			}
		}
	}

	// Verify Stage 2 pure English rule references direction beats and line text verbatim.
	if !strings.Contains(compilerCorePrompt, `beats[type="direction"].text`) || !strings.Contains(compilerCorePrompt, `beats[type="line"].text`) {
		t.Fatalf("compilerCorePrompt missing v2.5 beats pure-English/verbatim rules")
	}

	// Verify feedback prompt with allSilent enforces direction-only beats and no line beats.
	silentFeedback := buildUserPrompt(PromptRequest{
		Feedback:    "ปรับจังหวะ",
		CurrentPlan: `{"schemaVersion":"2.0"}`,
		VoiceMode:   domain.VoiceModeNone,
	})
	if !strings.Contains(silentFeedback, `ONLY "direction" beats`) || !strings.Contains(silentFeedback, `NO "line" beats`) {
		t.Fatalf("silent feedback prompt missing direction-only rule:\n%s", silentFeedback)
	}
}

func parseSingleLogEntry(t *testing.T, raw string) map[string]any {
	t.Helper()
	line := strings.TrimSpace(raw)
	if !json.Valid([]byte(line)) {
		t.Fatalf("log line is invalid JSON: %s", line)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("unmarshal log line: %v", err)
	}
	return entry
}

func TestOpenAICompatPreHeaderTimeoutLogsHTTPTraceDiagnostics(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	var buf bytes.Buffer
	ctx := logger.WithRequest(context.Background(), "req-trace-pre", slog.New(slog.NewJSONHandler(&buf, nil)))
	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetTimeouts(5*time.Second, 60*time.Millisecond)

	_, err := c.GenerateVideoPromptPlan(ctx, PromptRequest{
		ProductTitle:      "Test Product",
		ProductImages:     []string{"https://d3snorpfx4xhv8.cloudfront.net/a.jpeg"},
		CharacterImageURL: "https://d3snorpfx4xhv8.cloudfront.net/char.png",
	})
	if err == nil || !strings.Contains(err.Error(), "idle timeout") {
		t.Fatalf("err = %v, want idle timeout", err)
	}

	line := buf.String()
	if strings.Contains(line, "You are an elite Thai Short-Form Video Director") {
		t.Fatalf("raw system prompt must not appear in main log")
	}
	entry := parseSingleLogEntry(t, line)
	if entry["phase"] != "await_headers" {
		t.Fatalf("phase = %+v, want await_headers", entry["phase"])
	}
	if entry["error_kind"] != "idle_timeout" {
		t.Fatalf("error_kind = %+v, want idle_timeout", entry["error_kind"])
	}
	if _, ok := entry["input"]; ok {
		t.Fatalf("raw input must be omitted")
	}
	if rb, ok := entry["req_bytes"].(float64); !ok || rb <= 0 {
		t.Fatalf("req_bytes = %+v, want > 0", entry["req_bytes"])
	}
	meta, ok := entry["meta"].(map[string]any)
	if !ok {
		t.Fatalf("meta missing: %+v", entry)
	}
	if meta["idle_fired"] != true || meta["model"] != "deepseek-ai/deepseek-v4.1-flash-1214" || meta["stream"] != true {
		t.Fatalf("meta = %+v", meta)
	}
	if meta["image_count"] != float64(2) {
		t.Fatalf("image_count = %+v, want 2", meta["image_count"])
	}
	hosts, ok := meta["image_hosts"].([]any)
	if !ok || len(hosts) != 1 || hosts[0] != "d3snorpfx4xhv8.cloudfront.net" {
		t.Fatalf("image_hosts = %+v", meta["image_hosts"])
	}
	if _, ok := meta["wrote_req_ms"]; !ok {
		t.Fatalf("expected wrote_req_ms in meta: %+v", meta)
	}
	if _, ok := meta["reused_conn"]; !ok {
		t.Fatalf("expected reused_conn in meta: %+v", meta)
	}
}

func TestOpenAICompatStreamSuccessLogsCompactMetaAndHeaders(t *testing.T) {
	bigThai := `{"overview":"` + strings.Repeat("ทดสอบภาษาไทยยาวมาก ", 1500) + `"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cf-Ray", "abc123-BKK")
		w.Header().Set("X-Request-Id", "deploy-req-99")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		chunk, _ := json.Marshal(map[string]any{
			"choices": []any{
				map[string]any{
					"delta":         map[string]any{"content": bigThai, "reasoning_content": "think"},
					"finish_reason": "stop",
				},
			},
		})
		_, _ = io.WriteString(w, "data: "+string(chunk)+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer srv.Close()

	var buf bytes.Buffer
	ctx := logger.WithRequest(context.Background(), "req-trace-ok", slog.New(slog.NewJSONHandler(&buf, nil)))
	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")

	out, err := c.GenerateVideoPromptPlan(ctx, PromptRequest{ProductTitle: "Test"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != bigThai {
		t.Fatalf("unexpected content len=%d want=%d", len(out), len(bigThai))
	}

	entry := parseSingleLogEntry(t, buf.String())
	if entry["phase"] != "done" {
		t.Fatalf("phase = %+v, want done", entry["phase"])
	}
	if _, ok := entry["input"]; ok {
		t.Fatalf("raw input must be omitted")
	}
	if _, ok := entry["output"]; ok {
		t.Fatalf("raw output must be omitted")
	}
	meta := entry["meta"].(map[string]any)
	if meta["finish_reason"] != "stop" || meta["chunks"] != float64(1) {
		t.Fatalf("meta = %+v", meta)
	}
	if meta["cf_ray"] != "abc123-BKK" || meta["x_request_id"] != "deploy-req-99" {
		t.Fatalf("headers missing from meta: %+v", meta)
	}
	if _, ok := meta["ttfb_ms"]; !ok {
		t.Fatalf("expected ttfb_ms in meta: %+v", meta)
	}
	if _, ok := meta["ttft_ms"]; !ok {
		t.Fatalf("expected ttft_ms in meta: %+v", meta)
	}
	if _, ok := meta["content_tail"]; ok {
		t.Fatalf("content_tail should be omitted on normal finish_reason=stop: %+v", meta)
	}
}

func TestOpenAICompatMidStreamIdleTimeoutLogsStreamReadAndUTF8Tail(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher := w.(http.Flusher)
		chunk, _ := json.Marshal(map[string]any{
			"choices": []any{
				map[string]any{
					"delta": map[string]any{"content": "เริ่มต้นภาษาไทย-" + strings.Repeat("กขค", 80)},
				},
			},
		})
		_, _ = io.WriteString(w, "data: "+string(chunk)+"\n\n")
		flusher.Flush()
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	var buf bytes.Buffer
	ctx := logger.WithRequest(context.Background(), "req-trace-mid", slog.New(slog.NewJSONHandler(&buf, nil)))
	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetTimeouts(5*time.Second, 60*time.Millisecond)

	if _, err := c.GenerateVideoPromptPlan(ctx, PromptRequest{ProductTitle: "Test"}); err == nil {
		t.Fatal("expected mid-stream idle timeout")
	}

	entry := parseSingleLogEntry(t, buf.String())
	if entry["phase"] != "stream_read" {
		t.Fatalf("phase = %+v, want stream_read", entry["phase"])
	}
	if entry["error_kind"] != "idle_timeout" {
		t.Fatalf("error_kind = %+v, want idle_timeout", entry["error_kind"])
	}
	meta := entry["meta"].(map[string]any)
	tail, ok := meta["content_tail"].(string)
	if !ok || tail == "" || !utf8.ValidString(tail) {
		t.Fatalf("content_tail = %+v", meta["content_tail"])
	}
}

func TestOpenAICompatParentCanceledLogsParentCanceled(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	parentCtx, cancel := context.WithCancel(context.Background())
	var buf bytes.Buffer
	ctx := logger.WithRequest(parentCtx, "req-parent-cancel", slog.New(slog.NewJSONHandler(&buf, nil)))
	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetTimeouts(5*time.Second, 5*time.Second)

	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()

	if _, err := c.GenerateVideoPromptPlan(ctx, PromptRequest{ProductTitle: "Test"}); err == nil {
		t.Fatal("expected parent cancellation error")
	}

	entry := parseSingleLogEntry(t, buf.String())
	if entry["error_kind"] != "parent_canceled" {
		t.Fatalf("error_kind = %+v, want parent_canceled", entry["error_kind"])
	}
	meta := entry["meta"].(map[string]any)
	if meta["parent_ctx_err"] != "context canceled" {
		t.Fatalf("parent_ctx_err = %+v, want context canceled", meta["parent_ctx_err"])
	}
}

func TestOpenAICompatRetriesOnceOnPreHeaderStallAndSucceeds(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			// Stall before sending any HTTP headers until released by test teardown.
			<-release
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"ok\\\":true}\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	var buf bytes.Buffer
	ctx := logger.WithRequest(context.Background(), "req-retry-preheader", slog.New(slog.NewJSONHandler(&buf, nil)))
	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetTimeouts(5*time.Second, 500*time.Millisecond)
	c.HeaderTimeout = 60 * time.Millisecond

	out, err := c.GenerateVideoPromptPlan(ctx, PromptRequest{ProductTitle: "Dress"})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if out != `{"ok":true}` {
		t.Fatalf("out = %q, want {\"ok\":true}", out)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("server hits = %d, want 2", got)
	}

	entry := parseSingleLogEntry(t, buf.String())
	if entry["status"] != float64(200) || entry["phase"] != "done" {
		t.Fatalf("unexpected log entry: %+v", entry)
	}
	meta := entry["meta"].(map[string]any)
	if meta["attempts"] != float64(2) || meta["retry_reason"] != "await_headers_timeout" {
		t.Fatalf("unexpected retry meta: %+v", meta)
	}
	if _, ok := meta["attempt1_elapsed_ms"]; !ok {
		t.Fatalf("missing attempt1_elapsed_ms in meta: %+v", meta)
	}
}

func TestOpenAICompatReasoningGuardsAndStageRefMappingSeparation(t *testing.T) {
	newJSONServer := func(gotBody *chatRequest) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"content": "{}"}}},
			})
		}))
	}

	// 1. zai-org/* model must clamp reasoning_effort "none" -> "low" even on non-refine calls.
	var glmBody chatRequest
	srv1 := newJSONServer(&glmBody)
	defer srv1.Close()
	c1 := NewOpenAICompatClient("k", srv1.URL, "zai-org/glm-5.3-flash")
	c1.SetReasoningEffort("none")
	c1.SetMaxThinkingTokens(1024)
	if _, err := c1.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if glmBody.ReasoningEffort != "low" {
		t.Fatalf("zai-org/* reasoning_effort = %q, want low", glmBody.ReasoningEffort)
	}

	// 2. DeepSeek with reasoning_effort "none" must force max_thinking_tokens = 0.
	var dsBody chatRequest
	srv2 := newJSONServer(&dsBody)
	defer srv2.Close()
	c2 := NewOpenAICompatClient("k", srv2.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c2.SetReasoningEffort("none")
	c2.SetMaxThinkingTokens(2048)
	if _, err := c2.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if dsBody.ReasoningEffort != "none" || dsBody.MaxThinkingTokens != 0 {
		t.Fatalf("deepseek body = effort:%q maxThinking:%d, want none / 0", dsBody.ReasoningEffort, dsBody.MaxThinkingTokens)
	}

	// 3. Stage 1 omits referenceMappings instructions for cast/video/audio; Stage 2 (non-grid) keeps them.
	reqBase := PromptRequest{
		ProductTitle:  "Serum",
		ProductImages: []string{"https://cdn.example.com/p1.jpg"},
		Cast: []domain.CastMemberSpec{
			{
				Name:            "May",
				VisualSource:    domain.VisualSourceSaved,
				ImageURL:        "https://cdn.example.com/may.jpg",
				ReferenceTraits: []string{"face", "body"},
				VoiceSource:     domain.VoiceSourceVoiceReference,
				AudioURL:        "https://cdn.example.com/may.wav",
			},
		},
		VideoRefs: []VideoRefSpec{
			{URL: "https://cdn.example.com/v1.mp4", StartSec: 0, EndSec: 4, Purpose: "demo_action"},
		},
	}
	stage1Prompt := buildUserPrompt(reqBase)
	for _, forbidden := range []string{
		"in referenceMappings for @Image2",
		"Include @Video1 in referenceMappings",
		"Include EVERY assigned @AudioN in referenceMappings",
	} {
		if strings.Contains(stage1Prompt, forbidden) {
			t.Fatalf("Stage 1 user prompt must not contain %q:\n%s", forbidden, stage1Prompt)
		}
	}
	stage2Prompt := buildCompileUserPrompt(CompileRequest{
		ProductTitle:   reqBase.ProductTitle,
		ProductImages:  reqBase.ProductImages,
		Cast:           reqBase.Cast,
		VideoRefs:      reqBase.VideoRefs,
		StoryboardJSON: `{"schemaVersion":"2.0","shots":[]}`,
	})
	for _, want := range []string{
		"in referenceMappings for @Image2",
		"Include @Video1 in referenceMappings",
		"Include EVERY assigned @AudioN in referenceMappings",
	} {
		if !strings.Contains(stage2Prompt, want) {
			t.Fatalf("Stage 2 compile prompt (non-grid) missing %q:\n%s", want, stage2Prompt)
		}
	}
	// Legacy audioRefLines separation check.
	stage1Audio := buildUserPrompt(PromptRequest{
		ProductTitle:  "Serum",
		VoiceAudioURL: "https://cdn.example.com/v.wav",
		VoiceMode:     domain.VoiceModeCharacter,
	})
	if strings.Contains(stage1Audio, "Include @Audio1 in referenceMappings") {
		t.Fatalf("Stage 1 legacy audio prompt must not mention referenceMappings:\n%s", stage1Audio)
	}
	stage2Audio := buildCompileUserPrompt(CompileRequest{
		ProductTitle:   "Serum",
		VoiceAudioURL:  "https://cdn.example.com/v.wav",
		VoiceMode:      domain.VoiceModeCharacter,
		StoryboardJSON: `{"schemaVersion":"2.0","shots":[]}`,
	})
	if !strings.Contains(stage2Audio, "Include @Audio1 in referenceMappings") {
		t.Fatalf("Stage 2 legacy audio compile prompt missing referenceMappings:\n%s", stage2Audio)
	}
	// Stage 2 in Storyboard Grid mode omits cast @ImageN referenceMappings clause.
	stage2Grid := buildCompileUserPrompt(CompileRequest{
		ProductTitle:      reqBase.ProductTitle,
		ProductImages:     reqBase.ProductImages,
		Cast:              reqBase.Cast,
		StoryboardJSON:    `{"schemaVersion":"2.0","shots":[]}`,
		StoryboardGridURL: "https://cdn.example.com/grid.png",
	})
	if strings.Contains(stage2Grid, "in referenceMappings for @Image2") {
		t.Fatalf("Stage 2 grid compile prompt must omit @Image2 referenceMappings directive:\n%s", stage2Grid)
	}
}

// TestOpenRouterRequestShaping verifies the OpenRouter branch of
// applyReasoningGuards: reasoning/max_tokens translation, Deploy-only field
// cleanup, Anthropic-route stripping, and the HTTP-Referer/X-Title headers.
// A stub RoundTripper captures the outgoing request so the real
// openrouter.ai URL never leaves the test process.
func TestOpenRouterRequestShaping(t *testing.T) {
	type captured struct {
		body    chatRequest
		headers http.Header
	}
	newStubClient := func(model string, cap *captured) *OpenAICompatClient {
		c := NewOpenAICompatClient("sk-or-test", "https://openrouter.ai/api/v1", model)
		c.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			cap.headers = r.Header.Clone()
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &cap.body)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{}"}}]}`)),
				Request:    r,
			}, nil
		})}
		return c
	}

	// 1. Google route on OpenRouter: reasoning {effort, exclude}, max_tokens,
	//    no Deploy-only fields, plus OpenRouter attribution headers.
	var google captured
	c1 := newStubClient("google/gemini-2.5-flash", &google)
	c1.SetReasoningEffort("low")
	c1.SetMaxCompletionTokens(4000)
	c1.SetMaxThinkingTokens(1024)
	if _, err := c1.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if google.body.Reasoning == nil || google.body.Reasoning.Effort != "low" || !google.body.Reasoning.Exclude {
		t.Fatalf("openrouter google reasoning = %+v, want {effort:low, exclude:true}", google.body.Reasoning)
	}
	if google.body.MaxTokens != 4000 {
		t.Fatalf("openrouter max_tokens = %d, want 4000", google.body.MaxTokens)
	}
	if google.body.ReasoningEffort != "" || google.body.MaxThinkingTokens != 0 || google.body.MaxCompletionTokens != 0 {
		t.Fatalf("openrouter google body must not carry Deploy-only fields: %+v", google.body)
	}
	if got := google.headers.Get("HTTP-Referer"); got != "https://affiliatevideo.app" {
		t.Fatalf("HTTP-Referer = %q", got)
	}
	if got := google.headers.Get("X-Title"); got != "AffiliateVideo" {
		t.Fatalf("X-Title = %q", got)
	}

	// 2. Anthropic route on OpenRouter: response_format/penalties stripped,
	//    temperature clamped to 1.0, effort "none" omits reasoning entirely.
	temp := 1.4
	var anthropic captured
	c2 := newStubClient("anthropic/claude-sonnet-4", &anthropic)
	c2.SetReasoningEffort("none")
	c2.SetMaxCompletionTokens(2000)
	c2.SetSamplingParams(ptrFloat64(0.4), ptrFloat64(0.3), &temp)
	if _, err := c2.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if anthropic.body.Reasoning != nil {
		t.Fatalf("anthropic refine must omit reasoning, got %+v", anthropic.body.Reasoning)
	}
	if anthropic.body.ResponseFormat != nil {
		t.Fatalf("anthropic route must not receive response_format: %+v", anthropic.body.ResponseFormat)
	}
	if anthropic.body.FrequencyPenalty != nil || anthropic.body.PresencePenalty != nil {
		t.Fatalf("anthropic route must not receive penalties: %+v", anthropic.body)
	}
	if anthropic.body.Temperature == nil || *anthropic.body.Temperature != 1.0 {
		t.Fatalf("anthropic temperature = %+v, want clamped 1.0", anthropic.body.Temperature)
	}
	if anthropic.body.MaxTokens != 2000 || anthropic.body.MaxCompletionTokens != 0 {
		t.Fatalf("anthropic max tokens = %d/%d, want max_tokens 2000 and no max_completion_tokens", anthropic.body.MaxTokens, anthropic.body.MaxCompletionTokens)
	}

	// 3. Anthropic with explicit effort keeps reasoning {effort, exclude}.
	var anthropicEffort captured
	c3 := newStubClient("anthropic/claude-sonnet-4", &anthropicEffort)
	c3.SetReasoningEffort("high")
	if _, err := c3.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if anthropicEffort.body.Reasoning == nil || anthropicEffort.body.Reasoning.Effort != "high" || !anthropicEffort.body.Reasoning.Exclude {
		t.Fatalf("anthropic reasoning = %+v, want {effort:high, exclude:true}", anthropicEffort.body.Reasoning)
	}

	// 4. Deploy.com behavior is unchanged: top-level reasoning_effort,
	//    max_thinking_tokens, and max_completion_tokens stay intact. A stub
	//    RoundTripper captures the request so the real deploy.com URL never
	//    leaves the test process.
	var deploy captured
	c4 := NewOpenAICompatClient("k", "https://api-cdn.deploy.com/api/v1", "deepseek-ai/deepseek-v4.1-flash-1214")
	c4.Client = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		deploy.headers = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &deploy.body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{}"}}]}`)),
			Request:    r,
		}, nil
	})}
	c4.SetReasoningEffort("low")
	c4.SetMaxCompletionTokens(4000)
	c4.SetMaxThinkingTokens(1024)
	if _, err := c4.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "x"}); err != nil {
		t.Fatal(err)
	}
	if deploy.body.ReasoningEffort != "low" || deploy.body.MaxThinkingTokens != 1024 || deploy.body.MaxCompletionTokens != 4000 {
		t.Fatalf("deploy body = effort:%q thinking:%d completion:%d, want low/1024/4000", deploy.body.ReasoningEffort, deploy.body.MaxThinkingTokens, deploy.body.MaxCompletionTokens)
	}
	if deploy.body.Reasoning != nil || deploy.body.MaxTokens != 0 {
		t.Fatalf("deploy body must not carry OpenRouter fields: %+v", deploy.body)
	}
	if deploy.headers.Get("HTTP-Referer") != "" || deploy.headers.Get("X-Title") != "" {
		t.Fatalf("deploy request must not carry OpenRouter attribution headers")
	}

	// 5. buildLLMMeta keeps diagnostics for the OpenRouter translation.
	meta := buildLLMMeta(chatRequest{
		Model:     "google/gemini-2.5-flash",
		Reasoning: &openRouterReasoning{Effort: "low", Exclude: true},
		MaxTokens: 4000,
	})
	if meta["reasoning_effort"] != "low" {
		t.Fatalf("meta reasoning_effort = %v, want low", meta["reasoning_effort"])
	}
	if meta["max_tokens"] != 4000 {
		t.Fatalf("meta max_tokens = %v, want 4000", meta["max_tokens"])
	}
}

// roundTripFunc adapts a function into an http.RoundTripper (test helper).
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenAICompatDoesNotRetryMidStreamIdleTimeout(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		flusher.Flush()
		<-release
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	c := NewOpenAICompatClient("sk-test", srv.URL, "deepseek-ai/deepseek-v4.1-flash-1214")
	c.SetTimeouts(5*time.Second, 80*time.Millisecond)
	c.HeaderTimeout = 60 * time.Millisecond

	if _, err := c.GenerateVideoPromptPlan(context.Background(), PromptRequest{ProductTitle: "Dress"}); err == nil {
		t.Fatal("expected mid-stream idle timeout error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("mid-stream stall must not retry; server hits = %d, want 1", got)
	}
}
