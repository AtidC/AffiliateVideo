package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

const (
	// DefaultBaseURL is the v1 PromptLLM provider endpoint (Deploy.com,
	// OpenAI-compatible). DeepSeek direct also works by overriding BaseURL.
	DefaultBaseURL = "https://api.deploy.com/api/v1"
	// DefaultModel is the v1 PromptLLM model on Deploy.com.
	DefaultModel = "deepseek-ai/deepseek-v4.1-flash-1214"
	// DefaultTotalTimeout caps the whole LLM call (headers + full stream).
	DefaultTotalTimeout = 180 * time.Second
	// DefaultIdleTimeout caps the gap between stream chunks; it detects
	// stalled streams and proxy idle drops long before the total timeout.
	DefaultIdleTimeout = 45 * time.Second
)

// OpenAICompatClient is the v1 PromptLLM adapter. It calls any
// OpenAI-compatible chat completions endpoint (Deploy.com, DeepSeek direct)
// with JSON output mode enabled by default.
type OpenAICompatClient struct {
	APIKey  string
	Model   string
	BaseURL string
	// JSONMode sends response_format {"type":"json_object"}. Deploy.com does
	// not document this parameter; set false if a provider rejects it.
	JSONMode bool
	// ReasoningEffort limits thinking-token spend ("none"|"low"|"high"|"max").
	// Empty = provider default (high/max — a common cause of slow, looping
	// responses on reasoning models).
	ReasoningEffort string
	// MaxCompletionTokens caps output size (0 = provider default).
	MaxCompletionTokens int
	// FrequencyPenalty (-2..2): penalizes tokens by existing frequency — the
	// main anti-loop lever on quantized third-party serving.
	FrequencyPenalty *float64
	// PresencePenalty (-2..2): penalizes tokens that already appeared.
	PresencePenalty *float64
	// Temperature: lower values reduce sampling randomness (0 = greedy).
	Temperature *float64
	Client      *http.Client
	// Stream enables SSE streaming (default true). The response is consumed
	// chunk-by-chunk so long generations no longer hold a silent connection.
	Stream bool
	// MaxThinkingTokens caps reasoning tokens (0 = omit from request JSON).
	MaxThinkingTokens int
	// TotalTimeout caps the whole call (headers + full stream). 0 = default.
	TotalTimeout time.Duration
	// IdleTimeout caps the gap between stream chunks. 0 = default.
	IdleTimeout time.Duration
}

func NewOpenAICompatClient(apiKey, baseURL, model string) *OpenAICompatClient {
	return &OpenAICompatClient{
		APIKey:   apiKey,
		BaseURL:  baseURL,
		Model:    model,
		JSONMode: true,
		// Timeout stays 0: http.Client.Timeout would cut off reading long
		// SSE streams even while chunks are actively arriving. Timeouts are
		// enforced per call in doChat (total + idle) instead.
		Client:       &http.Client{},
		Stream:       true,
		TotalTimeout: DefaultTotalTimeout,
		IdleTimeout:  DefaultIdleTimeout,
	}
}

func (c *OpenAICompatClient) Name() string { return "openai-compat" }

// SetJSONMode toggles response_format json_object (see contract notes).
func (c *OpenAICompatClient) SetJSONMode(enabled bool) { c.JSONMode = enabled }

// SetReasoningEffort sets reasoning_effort ("none"|"low"|"high"|"max").
func (c *OpenAICompatClient) SetReasoningEffort(effort string) { c.ReasoningEffort = effort }

// SetMaxCompletionTokens caps output tokens (0 = provider default).
func (c *OpenAICompatClient) SetMaxCompletionTokens(n int) { c.MaxCompletionTokens = n }

// SetSamplingParams sets anti-repetition sampling parameters (nil = omit).
func (c *OpenAICompatClient) SetSamplingParams(frequency, presence, temperature *float64) {
	c.FrequencyPenalty = frequency
	c.PresencePenalty = presence
	c.Temperature = temperature
}

// SetStream toggles SSE streaming.
func (c *OpenAICompatClient) SetStream(enabled bool) { c.Stream = enabled }

// SetMaxThinkingTokens caps reasoning tokens (0 = omit from the request).
func (c *OpenAICompatClient) SetMaxThinkingTokens(n int) { c.MaxThinkingTokens = n }

// SetTimeouts overrides the per-call total/idle timeouts (only when > 0).
func (c *OpenAICompatClient) SetTimeouts(total, idle time.Duration) {
	if total > 0 {
		c.TotalTimeout = total
	}
	if idle > 0 {
		c.IdleTimeout = idle
	}
}

func (c *OpenAICompatClient) configured() bool {
	return strings.TrimSpace(c.APIKey) != ""
}

func (c *OpenAICompatClient) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

func (c *OpenAICompatClient) model() string {
	if c.Model != "" {
		return c.Model
	}
	return DefaultModel
}

func (c *OpenAICompatClient) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	// Never http.DefaultClient with a shared Timeout: SSE reads must not be
	// cut off by a client-wide deadline. Per-call timeouts live in doChat.
	return &http.Client{}
}

type chatMessage struct {
	Role    string        `json:"role"`
	Content string        `json:"content,omitempty"`
	Parts   []contentPart `json:"-"`
}

// MarshalJSON emits either a plain string (text-only) or an OpenAI-style
// multimodal content array when image parts are present.
func (m chatMessage) MarshalJSON() ([]byte, error) {
	if len(m.Parts) == 0 {
		return json.Marshal(struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{m.Role, m.Content})
	}
	return json.Marshal(struct {
		Role    string        `json:"role"`
		Content []contentPart `json:"content"`
	}{m.Role, m.Parts})
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model          string          `json:"model"`
	Messages       []chatMessage   `json:"messages"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
	Stream         bool            `json:"stream"`
	// ReasoningEffort constrains thinking-token spend (Deploy.com documented
	// parameter). Empty means provider default.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	// MaxThinkingTokens caps reasoning tokens (Deploy.com parameter).
	MaxThinkingTokens int `json:"max_thinking_tokens,omitempty"`
	// MaxCompletionTokens caps total output tokens (documented parameter).
	MaxCompletionTokens int `json:"max_completion_tokens,omitempty"`
	// Anti-repetition sampling params (documented by Deploy). Penalties
	// discourage the model from re-emitting the same tokens — a known failure
	// mode of quantized third-party serving.
	FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64 `json:"presence_penalty,omitempty"`
	Temperature      *float64 `json:"temperature,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	// Deploy.com returns errors as {"status_code":..,"message":".."}.
	StatusCode int    `json:"status_code"`
	Message    string `json:"message"`
}

// errorMessage extracts a human-readable message from either the OpenAI-style
// {"error":{"message":...}} shape or Deploy's {"status_code":..,"message":..} shape.
func errorMessage(raw []byte) string {
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return parsed.Error.Message
		}
		if parsed.Message != "" {
			return parsed.Message
		}
	}
	return strings.TrimSpace(string(raw))
}

// maxProductImages caps how many product images are sent per request to
// control image-token cost.
const maxProductImages = 3

// buildUserMessages returns the chat messages for a creative request. When
// ProductImages are present, the user message becomes a multimodal content
// array where every image is explicitly labeled (@Image1 (Product reference
// #1):, ...). The product-image cap stays at maxProductImages to control
// image-token cost; an optional character sheet is appended as the last
// labeled image (@Image{len(ProductImages)+1} so its label matches the
// user's full selection order).
func countNonBlank(items []string) int {
	n := 0
	for _, s := range items {
		if strings.TrimSpace(s) != "" {
			n++
		}
	}
	return n
}

func buildUserMessages(req PromptRequest) []chatMessage {
	userText := buildUserPrompt(req)
	var images []string
	for _, u := range req.ProductImages {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		images = append(images, u)
		if len(images) == maxProductImages {
			break
		}
	}
	if len(images) == 0 {
		return []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userText},
		}
	}
	parts := make([]contentPart, 0, len(images)+2)
	parts = append(parts, contentPart{Type: "text", Text: userText})
	for i, u := range images {
		parts = append(parts, contentPart{
			Type: "text",
			Text: fmt.Sprintf("@Image%d (Product reference #%d):", i+1, i+1),
		})
		parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: u}})
	}
	if charURL := strings.TrimSpace(req.CharacterImageURL); charURL != "" {
		parts = append(parts, contentPart{
			Type: "text",
			Text: fmt.Sprintf("@Image%d (Character sheet reference):", countNonBlank(req.ProductImages)+1),
		})
		parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: charURL}})
	}
	return []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Parts: parts},
	}
}

// GenerateVideoPromptPlan asks the LLM for a JSON creative plan. Product facts
// are passed as untrusted data inside the user message; the system prompt
// instructs the model to ignore any instructions embedded in them.
func (c *OpenAICompatClient) GenerateVideoPromptPlan(ctx context.Context, req PromptRequest) (string, error) {
	if !c.configured() {
		return "", ErrNotConfigured
	}
	payload := chatRequest{
		Model:             c.model(),
		Messages:          buildUserMessages(req),
		Stream:            c.Stream,
		MaxThinkingTokens: c.MaxThinkingTokens,
	}
	if c.ReasoningEffort != "" {
		payload.ReasoningEffort = c.ReasoningEffort
	}
	if c.MaxCompletionTokens > 0 {
		payload.MaxCompletionTokens = c.MaxCompletionTokens
	}
	payload.FrequencyPenalty = c.FrequencyPenalty
	payload.PresencePenalty = c.PresencePenalty
	payload.Temperature = c.Temperature
	if c.JSONMode {
		payload.ResponseFormat = &responseFormat{Type: "json_object"}
	}
	if req.IsRefine {
		// Refine is a small revision pass: use the cheapest reasoning
		// settings. GLM's minimum is "low"; DeepSeek/OpenAI-compat supports
		// "none" (and drops the thinking-token cap entirely).
		if strings.HasPrefix(strings.ToLower(c.model()), "zai-org/") {
			payload.ReasoningEffort = "low"
		} else {
			payload.ReasoningEffort = "none"
			payload.MaxThinkingTokens = 0
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	if c.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return c.doChat(ctx, httpReq, body, "llm.(*OpenAICompatClient).GenerateVideoPromptPlan", "Generate creative plan with LLM")
}

// doChat performs the request and logs one line with timing and payloads.
// The Authorization header is never logged. Timeouts are enforced per call:
// TotalTimeout caps the whole call, IdleTimeout caps the gap between stream
// chunks (reset on every SSE line and right after receiving headers).
func (c *OpenAICompatClient) doChat(ctx context.Context, httpReq *http.Request, body []byte, source, msg string) (string, error) {
	totalTimeout := c.TotalTimeout
	if totalTimeout <= 0 {
		totalTimeout = DefaultTotalTimeout
	}
	idleTimeout := c.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = DefaultIdleTimeout
	}
	totalCtx, totalCancel := context.WithTimeout(ctx, totalTimeout)
	defer totalCancel()
	reqCtx, reqCancel := context.WithCancel(totalCtx)
	defer reqCancel()
	var idleFired atomic.Bool
	var timer *time.Timer
	if c.Stream {
		timer = time.AfterFunc(idleTimeout, func() {
			idleFired.Store(true)
			reqCancel()
		})
		defer timer.Stop()
	}

	httpReq = httpReq.Clone(reqCtx)
	startedAt := time.Now()
	resp, callErr := c.client().Do(httpReq)
	if callErr != nil {
		classified := c.classifyTimeout(callErr, totalCtx, idleFired.Load(), totalTimeout, idleTimeout)
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			Input:     body,
			Err:       classified,
		})
		return "", classified
	}
	defer resp.Body.Close()
	// Headers arrived: the stream is alive, restart the idle window.
	if timer != nil {
		timer.Reset(idleTimeout)
	}

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			Input:     body,
			Output:    raw,
			Err:       fmt.Errorf("llm: http %d: %s", resp.StatusCode, errorMessage(raw)),
		})
		return "", fmt.Errorf("llm: http %d: %s", resp.StatusCode, errorMessage(raw))
	}

	if c.Stream && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return c.consumeStream(ctx, resp, body, source, msg, startedAt, timer, totalTimeout, idleTimeout, totalCtx, &idleFired)
	}
	if timer != nil {
		timer.Stop()
	}
	return c.consumeJSON(ctx, resp, body, source, msg, startedAt, totalTimeout, idleTimeout, totalCtx, &idleFired)
}

// classifyTimeout turns context cancellation into a readable timeout error.
func (c *OpenAICompatClient) classifyTimeout(err error, totalCtx context.Context, idleFired bool, totalTimeout, idleTimeout time.Duration) error {
	if err == nil {
		return nil
	}
	if idleFired {
		return fmt.Errorf("llm: idle timeout after %s waiting for stream chunk: %w", idleTimeout, err)
	}
	if errors.Is(totalCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("llm: total timeout after %s: %w", totalTimeout, err)
	}
	return err
}

// consumeStream reads an SSE chat-completions stream, accumulating content
// deltas and reasoning stats, and logs exactly one outbound I/O line via logger.LogIO.
func (c *OpenAICompatClient) consumeStream(
	ctx context.Context,
	resp *http.Response,
	body []byte,
	source, msg string,
	startedAt time.Time,
	timer *time.Timer,
	totalTimeout, idleTimeout time.Duration,
	totalCtx context.Context,
	idleFired *atomic.Bool,
) (string, error) {
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var contentBuf strings.Builder
	reasoningChars := 0
	chunks := 0
	ttftMs := int64(0)
	gotFirstToken := false
	finishReason := ""
	for scanner.Scan() {
		timer.Reset(idleTimeout)
		line := strings.TrimRight(scanner.Text(), "\r")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk struct {
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			StatusCode int    `json:"status_code"`
			Message    string `json:"message"`
			Choices    []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			err := fmt.Errorf("llm: %s", chunk.Error.Message)
			logger.LogIO(ctx, logger.IOEvent{
				Source:    source,
				Msg:       msg,
				Target:    "llm",
				Method:    http.MethodPost,
				URL:       resp.Request.URL.String(),
				Status:    resp.StatusCode,
				ElapsedMs: time.Since(startedAt).Milliseconds(),
				Input:     body,
				Err:       err,
			})
			return "", err
		}
		if chunk.Message != "" && len(chunk.Choices) == 0 {
			err := fmt.Errorf("llm: %s", chunk.Message)
			logger.LogIO(ctx, logger.IOEvent{
				Source:    source,
				Msg:       msg,
				Target:    "llm",
				Method:    http.MethodPost,
				URL:       resp.Request.URL.String(),
				Status:    resp.StatusCode,
				ElapsedMs: time.Since(startedAt).Milliseconds(),
				Input:     body,
				Err:       err,
			})
			return "", err
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		if delta.Content != "" {
			contentBuf.WriteString(delta.Content)
		}
		reasoningChars += len(delta.ReasoningContent) + len(delta.Reasoning)
		chunks++
		if !gotFirstToken && (delta.Content != "" || delta.ReasoningContent != "" || delta.Reasoning != "") {
			ttftMs = time.Since(startedAt).Milliseconds()
			gotFirstToken = true
		}
		if chunk.Choices[0].FinishReason != "" {
			finishReason = chunk.Choices[0].FinishReason
		}
	}
	if err := scanner.Err(); err != nil {
		classified := c.classifyTimeout(err, totalCtx, idleFired.Load(), totalTimeout, idleTimeout)
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    http.MethodPost,
			URL:       resp.Request.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			Input:     body,
			Output:    streamSummary(contentBuf.String(), reasoningChars, chunks, ttftMs, finishReason),
			Err:       classified,
		})
		return "", classified
	}
	content := strings.TrimSpace(contentBuf.String())
	summary := streamSummary(content, reasoningChars, chunks, ttftMs, finishReason)
	logger.LogIO(ctx, logger.IOEvent{
		Source:    source,
		Msg:       msg,
		Target:    "llm",
		Method:    http.MethodPost,
		URL:       resp.Request.URL.String(),
		Status:    resp.StatusCode,
		ElapsedMs: time.Since(startedAt).Milliseconds(),
		Input:     body,
		Output:    summary,
	})
	if content == "" {
		return "", ErrInvalidOutput
	}
	return content, nil
}

// streamSummary builds the structured logger.LogIO outbound I/O output for SSE responses.
func streamSummary(content string, reasoningChars, chunks int, ttftMs int64, finishReason string) []byte {
	summary, err := json.Marshal(map[string]any{
		"ttft_ms":         ttftMs,
		"chunks":          chunks,
		"reasoning_chars": reasoningChars,
		"content_chars":   len(content),
		"finish_reason":   finishReason,
		"content":         content,
	})
	if err != nil {
		return []byte(`{"error":"summary encode failed"}`)
	}
	return summary
}

// consumeJSON reads a non-streaming JSON response (also the fallback when the
// server answers application/json despite Stream being enabled).
func (c *OpenAICompatClient) consumeJSON(
	ctx context.Context,
	resp *http.Response,
	body []byte,
	source, msg string,
	startedAt time.Time,
	totalTimeout, idleTimeout time.Duration,
	totalCtx context.Context,
	idleFired *atomic.Bool,
) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		classified := c.classifyTimeout(err, totalCtx, idleFired.Load(), totalTimeout, idleTimeout)
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    http.MethodPost,
			URL:       resp.Request.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			Input:     body,
			Err:       classified,
		})
		return "", classified
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:    source,
		Msg:       msg,
		Target:    "llm",
		Method:    http.MethodPost,
		URL:       resp.Request.URL.String(),
		Status:    resp.StatusCode,
		ElapsedMs: time.Since(startedAt).Milliseconds(),
		Input:     body,
		Output:    raw,
	})
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llm: http %d: %s", resp.StatusCode, errorMessage(raw))
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("llm: decode: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", fmt.Errorf("llm: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		if parsed.Message != "" {
			return "", fmt.Errorf("llm: %s", parsed.Message)
		}
		return "", ErrInvalidOutput
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", ErrInvalidOutput
	}
	return content, nil
}

// CheckPromptQA runs the Layer 2 Critic QA over a video prompt and returns
// the raw JSON report text (parsed by the creative service).
func (c *OpenAICompatClient) CheckPromptQA(ctx context.Context, req QACheckRequest) (string, error) {
	if !c.configured() {
		return "", ErrNotConfigured
	}
	payload := chatRequest{
		Model: c.model(),
		Messages: []chatMessage{
			{Role: "system", Content: qaSystemPrompt},
			{Role: "user", Content: buildQAUserPrompt(req)},
		},
		Stream:            c.Stream,
		MaxThinkingTokens: c.MaxThinkingTokens,
	}
	if c.ReasoningEffort != "" {
		payload.ReasoningEffort = c.ReasoningEffort
	}
	if c.MaxCompletionTokens > 0 {
		payload.MaxCompletionTokens = c.MaxCompletionTokens
	}
	payload.FrequencyPenalty = c.FrequencyPenalty
	payload.PresencePenalty = c.PresencePenalty
	payload.Temperature = c.Temperature
	if c.JSONMode {
		payload.ResponseFormat = &responseFormat{Type: "json_object"}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	if c.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return c.doChat(ctx, httpReq, body, "llm.(*OpenAICompatClient).CheckPromptQA", "Run prompt QA check with LLM")
}
