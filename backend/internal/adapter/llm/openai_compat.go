package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

const (
	// DefaultBaseURL is the v1 CreativeLLM provider endpoint (Deploy.com,
	// OpenAI-compatible). DeepSeek direct also works by overriding BaseURL.
	DefaultBaseURL = "https://api.deploy.com/api/v1"
	// DefaultModel is the v1 CreativeLLM model on Deploy.com.
	DefaultModel = "deepseek-ai/deepseek-v4.1-flash-1214"
)

// OpenAICompatClient is the v1 CreativeLLM adapter. It calls any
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
}

func NewOpenAICompatClient(apiKey, baseURL, model string) *OpenAICompatClient {
	return &OpenAICompatClient{
		APIKey:   apiKey,
		BaseURL:  baseURL,
		Model:    model,
		JSONMode: true,
		Client:   &http.Client{Timeout: 90 * time.Second},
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
	return http.DefaultClient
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
// array with the text prompt followed by image_url parts (capped). The cap
// applies to non-blank URLs: blanks are skipped first, then the first
// maxProductImages remaining URLs are kept.
func buildUserMessages(req CreativeRequest) []chatMessage {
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
	parts := make([]contentPart, 0, len(images)+1)
	parts = append(parts, contentPart{Type: "text", Text: userText})
	for _, u := range images {
		parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: u}})
	}
	return []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Parts: parts},
	}
}

// GenerateCreativePlan asks the LLM for a JSON creative plan. Product facts
// are passed as untrusted data inside the user message; the system prompt
// instructs the model to ignore any instructions embedded in them.
func (c *OpenAICompatClient) GenerateCreativePlan(ctx context.Context, req CreativeRequest) (string, error) {
	if !c.configured() {
		return "", ErrNotConfigured
	}
	payload := chatRequest{
		Model:    c.model(),
		Messages: buildUserMessages(req),
		Stream:   false,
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
	return c.doChat(ctx, httpReq, body)
}

// doChat performs the request and logs one io.call line with timing and
// payloads. The Authorization header is never logged.
func (c *OpenAICompatClient) doChat(ctx context.Context, httpReq *http.Request, body []byte) (string, error) {
	startedAt := time.Now()
	resp, callErr := c.client().Do(httpReq)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Target:    "llm",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			ElapsedMs: elapsedMs,
			Input:     body,
			Err:       callErr,
		})
		return "", callErr
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Target:    "llm",
			Method:    httpReq.Method,
			URL:       httpReq.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: elapsedMs,
			Input:     body,
			Err:       err,
		})
		return "", err
	}
	logger.LogIO(ctx, logger.IOEvent{
		Target:    "llm",
		Method:    httpReq.Method,
		URL:       httpReq.URL.String(),
		Status:    resp.StatusCode,
		ElapsedMs: elapsedMs,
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
		Stream: false,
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
	return c.doChat(ctx, httpReq, body)
}
