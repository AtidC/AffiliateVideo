package llm

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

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
	// DefaultHeaderTimeout fails fast when the upstream stalls before sending
	// HTTP response headers (healthy Deploy.com TTFB is ~1.3-3.0s) so doChat
	// can retry once on a fresh TCP/TLS connection inside the total budget.
	DefaultHeaderTimeout = 18 * time.Second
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
	// HeaderTimeout caps waiting for HTTP response headers on attempt 1 of a
	// streaming call before retrying once on a fresh connection. 0 = default.
	HeaderTimeout time.Duration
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

// ptrFloat64 returns a pointer to the given float64 (test helper).
func ptrFloat64(v float64) *float64 { return &v }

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

// openRouterReasoning is OpenRouter's unified reasoning parameter. Effort
// ("none"|"low"|"medium"|"high") maps from the OpenAI-style reasoning_effort;
// Exclude keeps reasoning tokens out of the response text.
type openRouterReasoning struct {
	Effort  string `json:"effort,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
	Exclude bool   `json:"exclude,omitempty"`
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
	// MaxTokens is the OpenAI/OpenRouter-compatible output cap. applyReasoningGuards
	// moves MaxCompletionTokens here for OpenRouter routes (Google & Anthropic
	// both accept it; max_completion_tokens is not universally supported).
	MaxTokens int `json:"max_tokens,omitempty"`
	// Reasoning is OpenRouter's unified reasoning parameter (nil = omit).
	Reasoning *openRouterReasoning `json:"reasoning,omitempty"`
	// Anti-repetition sampling params (documented by Deploy). Penalties
	// discourage the model from re-emitting the same tokens — a known failure
	// mode of quantized third-party serving.
	FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`
	PresencePenalty  *float64 `json:"presence_penalty,omitempty"`
	Temperature      *float64 `json:"temperature,omitempty"`
}

// isOpenRouterURL reports whether the configured base URL points at
// openrouter.ai so provider-specific request shaping can be applied.
func isOpenRouterURL(baseURL string) bool {
	return strings.Contains(strings.ToLower(baseURL), "openrouter.ai")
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
// control image-token cost (matches the app/UI cap of 10).
const maxProductImages = 10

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
	sysPrompt := buildCreativeSystemPrompt(req.Archetype, req.VoiceMode, req.PresetID)
	sceneURL := strings.TrimSpace(req.SceneImageURL)
	if len(images) == 0 && sceneURL == "" {
		return []chatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userText},
		}
	}
	// Multimodal invariant: only image_url parts are sent to OpenAI-compatible
	// models (e.g. DeepSeek). Video/audio URLs are NEVER attached as media parts
	// or embedded in text — only @VideoN / @AudioN structured metadata is sent.
	parts := make([]contentPart, 0, len(images)*2+5)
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
	if sceneURL != "" {
		sceneIdx := sceneImageRefIndex(req.ProductImages, req.Cast, req.CharacterImageURL)
		parts = append(parts, contentPart{
			Type: "text",
			Text: fmt.Sprintf("@Image%d (Scene / environment reference):", sceneIdx),
		})
		parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: sceneURL}})
	}
	return []chatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Parts: parts},
	}
}

// applyReasoningGuards prevents invalid reasoning_effort / max_thinking_tokens
// combinations across providers (e.g. zai-org/* rejects "none", and "none"
// must never be paired with a non-zero thinking-token budget). When the base
// URL points at OpenRouter, Deploy.com-only fields are translated into
// OpenRouter's unified `reasoning` / `max_tokens` parameters and Anthropic
// routes get their unsupported sampling fields stripped.
func applyReasoningGuards(baseURL, model string, payload *chatRequest) {
	if isOpenRouterURL(baseURL) {
		applyOpenRouterGuards(model, payload)
		return
	}
	effort := strings.ToLower(strings.TrimSpace(payload.ReasoningEffort))
	if effort == "none" && strings.HasPrefix(strings.ToLower(model), "zai-org/") {
		payload.ReasoningEffort = "low"
		return
	}
	if effort == "none" {
		payload.ReasoningEffort = "none"
		payload.MaxThinkingTokens = 0
	}
}

// applyOpenRouterGuards translates Deploy.com-only request fields into
// OpenRouter-compatible ones. It never sends reasoning_effort,
// max_thinking_tokens, or max_completion_tokens to OpenRouter, and it strips
// fields the Anthropic route rejects (response_format json_object, penalties,
// temperature > 1.0).
func applyOpenRouterGuards(model string, payload *chatRequest) {
	isAnthropic := strings.HasPrefix(strings.ToLower(model), "anthropic/")
	// Move the output cap to the universally supported max_tokens field.
	if payload.MaxCompletionTokens > 0 {
		payload.MaxTokens = payload.MaxCompletionTokens
		payload.MaxCompletionTokens = 0
	}
	// Deploy.com-only thinking budget is meaningless on OpenRouter.
	payload.MaxThinkingTokens = 0
	// Translate reasoning_effort into OpenRouter's unified reasoning param.
	effort := strings.ToLower(strings.TrimSpace(payload.ReasoningEffort))
	payload.ReasoningEffort = ""
	switch {
	case effort == "none" && isAnthropic:
		// Anthropic routes reject effort "none": omit reasoning entirely so
		// refine passes stay cheap and accepted.
		payload.Reasoning = nil
	case effort == "none":
		payload.Reasoning = &openRouterReasoning{Effort: "none", Exclude: true}
	case effort != "":
		payload.Reasoning = &openRouterReasoning{Effort: effort, Exclude: true}
	default:
		payload.Reasoning = nil
	}
	if isAnthropic {
		// The Anthropic route rejects response_format json_object (parsePlan
		// already tolerates code fences) and the OpenAI-only penalty params.
		payload.ResponseFormat = nil
		payload.FrequencyPenalty = nil
		payload.PresencePenalty = nil
		if payload.Temperature != nil && *payload.Temperature > 1.0 {
			clamped := 1.0
			payload.Temperature = &clamped
		}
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
		// settings. applyReasoningGuards clamps zai-org/* to "low" and drops
		// max_thinking_tokens when reasoning_effort is "none".
		payload.ReasoningEffort = "none"
	}
	applyReasoningGuards(c.baseURL(), c.model(), &payload)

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
	if isOpenRouterURL(c.baseURL()) {
		httpReq.Header.Set("HTTP-Referer", "https://affiliatevideo.app")
		httpReq.Header.Set("X-Title", "AffiliateVideo")
	}
	if c.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return c.doChat(ctx, httpReq, body, buildLLMMeta(payload), "llm.(*OpenAICompatClient).GenerateVideoPromptPlan", "Generate creative plan with LLM")
}

// httpTraceTracker captures httptrace phase timings safely across goroutines.
type httpTraceTracker struct {
	mu          sync.Mutex
	startedAt   time.Time
	dnsStart    time.Time
	connStart   time.Time
	tlsStart    time.Time
	dnsMs       int64
	connectMs   int64
	tlsMs       int64
	wroteReqMs  int64
	ttfbMs      int64
	hasDNS      bool
	hasConnect  bool
	hasTLS      bool
	hasWroteReq bool
	hasTTFB     bool
	gotConn     bool
	reusedConn  bool
	phase       string
}

func newHTTPTraceTracker(startedAt time.Time) *httpTraceTracker {
	return &httpTraceTracker{
		startedAt: startedAt,
		phase:     "init",
	}
}

func (t *httpTraceTracker) attach(ctx context.Context) context.Context {
	trace := &httptrace.ClientTrace{
		DNSStart: func(_ httptrace.DNSStartInfo) {
			t.mu.Lock()
			t.dnsStart = time.Now()
			t.phase = "dns"
			t.mu.Unlock()
		},
		DNSDone: func(_ httptrace.DNSDoneInfo) {
			t.mu.Lock()
			if !t.dnsStart.IsZero() {
				t.dnsMs = time.Since(t.dnsStart).Milliseconds()
				t.hasDNS = true
			}
			t.mu.Unlock()
		},
		ConnectStart: func(_, _ string) {
			t.mu.Lock()
			t.connStart = time.Now()
			t.phase = "connect"
			t.mu.Unlock()
		},
		ConnectDone: func(_, _ string, _ error) {
			t.mu.Lock()
			if !t.connStart.IsZero() {
				t.connectMs = time.Since(t.connStart).Milliseconds()
				t.hasConnect = true
			}
			t.mu.Unlock()
		},
		TLSHandshakeStart: func() {
			t.mu.Lock()
			t.tlsStart = time.Now()
			t.phase = "tls"
			t.mu.Unlock()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, _ error) {
			t.mu.Lock()
			if !t.tlsStart.IsZero() {
				t.tlsMs = time.Since(t.tlsStart).Milliseconds()
				t.hasTLS = true
			}
			t.mu.Unlock()
		},
		GotConn: func(info httptrace.GotConnInfo) {
			t.mu.Lock()
			t.gotConn = true
			t.reusedConn = info.Reused
			t.phase = "write_req"
			t.mu.Unlock()
		},
		WroteRequest: func(_ httptrace.WroteRequestInfo) {
			t.mu.Lock()
			t.wroteReqMs = time.Since(t.startedAt).Milliseconds()
			t.hasWroteReq = true
			t.phase = "await_headers"
			t.mu.Unlock()
		},
		GotFirstResponseByte: func() {
			t.mu.Lock()
			t.ttfbMs = time.Since(t.startedAt).Milliseconds()
			t.hasTTFB = true
			t.phase = "got_headers"
			t.mu.Unlock()
		},
	}
	return httptrace.WithClientTrace(ctx, trace)
}

func (t *httpTraceTracker) setPhase(phase string) {
	t.mu.Lock()
	t.phase = phase
	t.mu.Unlock()
}

func (t *httpTraceTracker) currentPhase() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.phase
}

func (t *httpTraceTracker) fillMeta(meta map[string]any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hasDNS {
		meta["dns_ms"] = t.dnsMs
	}
	if t.hasConnect {
		meta["connect_ms"] = t.connectMs
	}
	if t.hasTLS {
		meta["tls_ms"] = t.tlsMs
	}
	if t.gotConn {
		meta["reused_conn"] = t.reusedConn
	}
	if t.hasWroteReq {
		meta["wrote_req_ms"] = t.wroteReqMs
	}
	if t.hasTTFB {
		meta["ttfb_ms"] = t.ttfbMs
	}
}

func cloneMeta(base map[string]any) map[string]any {
	out := make(map[string]any, len(base)+12)
	for k, v := range base {
		out[k] = v
	}
	return out
}

func buildLLMMeta(payload chatRequest) map[string]any {
	systemBytes := 0
	userTextBytes := 0
	imageCount := 0
	var imageHosts []string
	seenHost := map[string]bool{}
	for _, m := range payload.Messages {
		if m.Role == "system" {
			systemBytes += len(m.Content)
			continue
		}
		if len(m.Parts) == 0 {
			userTextBytes += len(m.Content)
			continue
		}
		for _, p := range m.Parts {
			if p.Type == "text" {
				userTextBytes += len(p.Text)
			} else if p.Type == "image_url" && p.ImageURL != nil {
				imageCount++
				if u, err := url.Parse(strings.TrimSpace(p.ImageURL.URL)); err == nil && u.Host != "" && !seenHost[u.Host] {
					seenHost[u.Host] = true
					imageHosts = append(imageHosts, u.Host)
				}
			}
		}
	}
	meta := map[string]any{
		"model":           payload.Model,
		"stream":          payload.Stream,
		"json_mode":       payload.ResponseFormat != nil && payload.ResponseFormat.Type == "json_object",
		"system_bytes":    systemBytes,
		"user_text_bytes": userTextBytes,
		"image_count":     imageCount,
	}
	if len(imageHosts) > 0 {
		meta["image_hosts"] = imageHosts
	}
	if payload.ReasoningEffort != "" {
		meta["reasoning_effort"] = payload.ReasoningEffort
	}
	if payload.Reasoning != nil && payload.Reasoning.Effort != "" {
		meta["reasoning_effort"] = payload.Reasoning.Effort
	}
	if payload.MaxThinkingTokens > 0 {
		meta["max_thinking_tokens"] = payload.MaxThinkingTokens
	}
	if payload.MaxCompletionTokens > 0 {
		meta["max_completion_tokens"] = payload.MaxCompletionTokens
	}
	if payload.MaxTokens > 0 {
		meta["max_tokens"] = payload.MaxTokens
	}
	if payload.Temperature != nil {
		meta["temperature"] = *payload.Temperature
	}
	return meta
}

func addResponseHeadersMeta(meta map[string]any, h http.Header) {
	if h == nil {
		return
	}
	if ray := strings.TrimSpace(h.Get("Cf-Ray")); ray != "" {
		meta["cf_ray"] = ray
	}
	for _, key := range []string{"X-Request-Id", "X-Amzn-Requestid", "X-Trace-Id"} {
		if v := strings.TrimSpace(h.Get(key)); v != "" {
			meta["x_request_id"] = v
			break
		}
	}
}

func addErrorMeta(meta map[string]any, parentCtx, totalCtx context.Context, idleFired bool) {
	meta["idle_fired"] = idleFired
	meta["total_timeout_fired"] = errors.Is(totalCtx.Err(), context.DeadlineExceeded)
	if err := parentCtx.Err(); err != nil {
		meta["parent_ctx_err"] = err.Error()
	}
}

func classifyErrorKind(err error, parentCtx, totalCtx context.Context, idleFired bool, statusCode int, phase string) string {
	if idleFired {
		return "idle_timeout"
	}
	if errors.Is(totalCtx.Err(), context.DeadlineExceeded) {
		return "total_timeout"
	}
	if parentCtx.Err() != nil {
		return "parent_canceled"
	}
	if statusCode >= 400 {
		return "http_error"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dial_error"
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return "dial_error"
	}
	var recErr tls.RecordHeaderError
	var unknownAuth x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var hostErr x509.HostnameError
	if errors.As(err, &recErr) || errors.As(err, &unknownAuth) || errors.As(err, &certInvalid) || errors.As(err, &hostErr) || phase == "tls" {
		return "tls_error"
	}
	if phase == "stream_read" {
		return "stream_error"
	}
	if phase == "json_read" {
		return "decode_error"
	}
	return "request_error"
}

// doChat performs the request and logs one compact structured line with
// httptrace phase timing. The Authorization header is never logged. Timeouts
// are enforced per call: TotalTimeout caps the whole call, IdleTimeout caps
// the gap between stream chunks (reset on every SSE line and right after
// receiving headers), and HeaderTimeout fails fast on attempt 1 if upstream
// stalls before HTTP headers arrive so we can retry once on a fresh connection.
func (c *OpenAICompatClient) doChat(ctx context.Context, httpReq *http.Request, body []byte, baseMeta map[string]any, source, msg string) (string, error) {
	totalTimeout := c.TotalTimeout
	if totalTimeout <= 0 {
		totalTimeout = DefaultTotalTimeout
	}
	idleTimeout := c.IdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = DefaultIdleTimeout
	}
	headerTimeout := c.HeaderTimeout
	if headerTimeout <= 0 {
		headerTimeout = DefaultHeaderTimeout
	}
	if headerTimeout > idleTimeout {
		headerTimeout = idleTimeout
	}

	origMethod := httpReq.Method
	origURL := httpReq.URL.String()
	origHeaders := httpReq.Header.Clone()

	totalCtx, totalCancel := context.WithTimeout(ctx, totalTimeout)
	defer totalCancel()

	const maxAttempts = 2
	var retryMeta map[string]any

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		reqCtx, reqCancel := context.WithCancel(totalCtx)
		var idleFired atomic.Bool
		var timer *time.Timer
		waitTimeout := idleTimeout
		if attempt == 1 {
			waitTimeout = headerTimeout
		}
		if c.Stream {
			timer = time.AfterFunc(waitTimeout, func() {
				idleFired.Store(true)
				reqCancel()
			})
		}

		attemptReq, reqErr := http.NewRequestWithContext(reqCtx, origMethod, origURL, bytes.NewReader(body))
		if reqErr != nil {
			if timer != nil {
				timer.Stop()
			}
			reqCancel()
			return "", reqErr
		}
		attemptReq.Header = origHeaders.Clone()
		if attempt > 1 {
			// Force a fresh TCP/TLS connection instead of reusing a degraded pool socket.
			attemptReq.Close = true
		}

		startedAt := time.Now()
		trace := newHTTPTraceTracker(startedAt)
		attemptReq = attemptReq.WithContext(trace.attach(reqCtx))
		meta := cloneMeta(baseMeta)
		for k, v := range retryMeta {
			meta[k] = v
		}

		resp, callErr := c.client().Do(attemptReq)
		if callErr != nil {
			phase := trace.currentPhase()
			trace.fillMeta(meta)
			fired := idleFired.Load()
			attemptElapsedMs := time.Since(startedAt).Milliseconds()
			if timer != nil {
				timer.Stop()
			}
			reqCancel()

			// Retry once ONLY when failure happens before HTTP headers arrive,
			// the parent context is still alive, and total budget remains.
			if attempt < maxAttempts && ctx.Err() == nil && totalCtx.Err() == nil {
				reason := "pre_header_error"
				if fired {
					reason = "await_headers_timeout"
				}
				retryMeta = map[string]any{
					"attempts":            attempt + 1,
					"retry_reason":        reason,
					"attempt1_phase":      phase,
					"attempt1_elapsed_ms": attemptElapsedMs,
				}
				continue
			}

			addErrorMeta(meta, ctx, totalCtx, fired)
			classified := c.classifyTimeout(callErr, totalCtx, fired, totalTimeout, idleTimeout)
			logger.LogIO(ctx, logger.IOEvent{
				Source:    source,
				Msg:       msg,
				Target:    "llm",
				Method:    origMethod,
				URL:       origURL,
				ElapsedMs: attemptElapsedMs,
				ReqBytes:  len(body),
				Phase:     phase,
				ErrorKind: classifyErrorKind(callErr, ctx, totalCtx, fired, 0, phase),
				Meta:      meta,
				Input:     body,
				Err:       classified,
			})
			return "", classified
		}
		defer resp.Body.Close()
		defer reqCancel()
		if timer != nil {
			defer timer.Stop()
		}

		addResponseHeadersMeta(meta, resp.Header)
		// Headers arrived: the stream is alive, switch to full idle window.
		if timer != nil {
			timer.Reset(idleTimeout)
		}

		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			phase := trace.currentPhase()
			trace.fillMeta(meta)
			errMsg := errorMessage(raw)
			logger.LogIO(ctx, logger.IOEvent{
				Source:       source,
				Msg:          msg,
				Target:       "llm",
				Method:       origMethod,
				URL:          origURL,
				Status:       resp.StatusCode,
				ElapsedMs:    time.Since(startedAt).Milliseconds(),
				ReqBytes:     len(body),
				RespBytes:    len(raw),
				Phase:        phase,
				ErrorKind:    "http_error",
				ErrorSnippet: errMsg,
				Meta:         meta,
				Input:        body,
				Output:       raw,
				Err:          fmt.Errorf("llm: http %d: %s", resp.StatusCode, errMsg),
			})
			return "", fmt.Errorf("llm: http %d: %s", resp.StatusCode, errMsg)
		}

		if c.Stream && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
			return c.consumeStream(ctx, resp, body, meta, trace, source, msg, startedAt, timer, totalTimeout, idleTimeout, totalCtx, &idleFired)
		}
		if timer != nil {
			timer.Stop()
		}
		return c.consumeJSON(ctx, resp, body, meta, trace, source, msg, startedAt, totalTimeout, idleTimeout, totalCtx, &idleFired)
	}

	return "", errors.New("llm: exhausted retry attempts")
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
// deltas and reasoning stats, and logs exactly one compact line via logger.LogIO.
func (c *OpenAICompatClient) consumeStream(
	ctx context.Context,
	resp *http.Response,
	body []byte,
	meta map[string]any,
	trace *httpTraceTracker,
	source, msg string,
	startedAt time.Time,
	timer *time.Timer,
	totalTimeout, idleTimeout time.Duration,
	totalCtx context.Context,
	idleFired *atomic.Bool,
) (string, error) {
	trace.setPhase("stream_read")
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	var contentBuf strings.Builder
	reasoningChars := 0
	chunks := 0
	respBytes := 0
	ttftMs := int64(0)
	gotFirstToken := false
	finishReason := ""
	fillStreamMeta := func(content string, includeTail bool) {
		meta["ttft_ms"] = ttftMs
		meta["chunks"] = chunks
		meta["reasoning_chars"] = reasoningChars
		meta["content_chars"] = len(content)
		meta["finish_reason"] = finishReason
		if includeTail {
			if tail := utf8TailRunes(content, 200); tail != "" {
				meta["content_tail"] = tail
			}
		}
	}
	for scanner.Scan() {
		timer.Reset(idleTimeout)
		rawLine := scanner.Bytes()
		respBytes += len(rawLine) + 1
		line := strings.TrimRight(string(rawLine), "\r")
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
			trace.fillMeta(meta)
			fillStreamMeta(contentBuf.String(), true)
			logger.LogIO(ctx, logger.IOEvent{
				Source:       source,
				Msg:          msg,
				Target:       "llm",
				Method:       http.MethodPost,
				URL:          resp.Request.URL.String(),
				Status:       resp.StatusCode,
				ElapsedMs:    time.Since(startedAt).Milliseconds(),
				ReqBytes:     len(body),
				RespBytes:    respBytes,
				Phase:        "stream_read",
				ErrorKind:    "stream_error",
				ErrorSnippet: chunk.Error.Message,
				Meta:         meta,
				Input:        body,
				Output:       []byte(contentBuf.String()),
				Err:          err,
			})
			return "", err
		}
		if chunk.Message != "" && len(chunk.Choices) == 0 {
			err := fmt.Errorf("llm: %s", chunk.Message)
			trace.fillMeta(meta)
			fillStreamMeta(contentBuf.String(), true)
			logger.LogIO(ctx, logger.IOEvent{
				Source:       source,
				Msg:          msg,
				Target:       "llm",
				Method:       http.MethodPost,
				URL:          resp.Request.URL.String(),
				Status:       resp.StatusCode,
				ElapsedMs:    time.Since(startedAt).Milliseconds(),
				ReqBytes:     len(body),
				RespBytes:    respBytes,
				Phase:        "stream_read",
				ErrorKind:    "stream_error",
				ErrorSnippet: chunk.Message,
				Meta:         meta,
				Input:        body,
				Output:       []byte(contentBuf.String()),
				Err:          err,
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
		fired := idleFired.Load()
		classified := c.classifyTimeout(err, totalCtx, fired, totalTimeout, idleTimeout)
		trace.fillMeta(meta)
		addErrorMeta(meta, ctx, totalCtx, fired)
		content := contentBuf.String()
		fillStreamMeta(content, true)
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    http.MethodPost,
			URL:       resp.Request.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			ReqBytes:  len(body),
			RespBytes: respBytes,
			Phase:     "stream_read",
			ErrorKind: classifyErrorKind(err, ctx, totalCtx, fired, 0, "stream_read"),
			Meta:      meta,
			Input:     body,
			Output:    []byte(content),
			Err:       classified,
		})
		return "", classified
	}
	content := strings.TrimSpace(contentBuf.String())
	trace.setPhase("done")
	trace.fillMeta(meta)
	fillStreamMeta(content, finishReason != "stop")
	logger.LogIO(ctx, logger.IOEvent{
		Source:    source,
		Msg:       msg,
		Target:    "llm",
		Method:    http.MethodPost,
		URL:       resp.Request.URL.String(),
		Status:    resp.StatusCode,
		ElapsedMs: time.Since(startedAt).Milliseconds(),
		ReqBytes:  len(body),
		RespBytes: respBytes,
		Phase:     "done",
		Meta:      meta,
		Input:     body,
		Output:    []byte(content),
	})
	if content == "" {
		return "", ErrInvalidOutput
	}
	return content, nil
}

type llmStreamSummary struct {
	TTFTMs         int64  `json:"ttft_ms"`
	Chunks         int    `json:"chunks"`
	ReasoningChars int    `json:"reasoning_chars"`
	ContentChars   int    `json:"content_chars"`
	FinishReason   string `json:"finish_reason"`
	ContentTail    string `json:"content_tail,omitempty"`
}

func utf8TailRunes(s string, maxRunes int) string {
	if s == "" || maxRunes <= 0 {
		return ""
	}
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[len(runes)-maxRunes:])
	}
	return s
}

// streamSummary builds a compact JSON summary for SSE responses without
// embedding full raw content.
func streamSummary(content string, reasoningChars, chunks int, ttftMs int64, finishReason string) []byte {
	var tail string
	if finishReason != "stop" || len(content) > 6000 {
		tail = utf8TailRunes(content, 200)
	}
	summary, err := json.Marshal(llmStreamSummary{
		TTFTMs:         ttftMs,
		Chunks:         chunks,
		ReasoningChars: reasoningChars,
		ContentChars:   len(content),
		FinishReason:   finishReason,
		ContentTail:    tail,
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
	meta map[string]any,
	trace *httpTraceTracker,
	source, msg string,
	startedAt time.Time,
	totalTimeout, idleTimeout time.Duration,
	totalCtx context.Context,
	idleFired *atomic.Bool,
) (string, error) {
	trace.setPhase("json_read")
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		fired := idleFired.Load()
		classified := c.classifyTimeout(err, totalCtx, fired, totalTimeout, idleTimeout)
		trace.fillMeta(meta)
		addErrorMeta(meta, ctx, totalCtx, fired)
		logger.LogIO(ctx, logger.IOEvent{
			Source:    source,
			Msg:       msg,
			Target:    "llm",
			Method:    http.MethodPost,
			URL:       resp.Request.URL.String(),
			Status:    resp.StatusCode,
			ElapsedMs: time.Since(startedAt).Milliseconds(),
			ReqBytes:  len(body),
			Phase:     "json_read",
			ErrorKind: classifyErrorKind(err, ctx, totalCtx, fired, 0, "json_read"),
			Meta:      meta,
			Input:     body,
			Err:       classified,
		})
		return "", classified
	}
	trace.setPhase("done")
	trace.fillMeta(meta)
	var parsed chatResponse
	if decodeErr := json.Unmarshal(raw, &parsed); decodeErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:       source,
			Msg:          msg,
			Target:       "llm",
			Method:       http.MethodPost,
			URL:          resp.Request.URL.String(),
			Status:       resp.StatusCode,
			ElapsedMs:    time.Since(startedAt).Milliseconds(),
			ReqBytes:     len(body),
			RespBytes:    len(raw),
			Phase:        "json_read",
			ErrorKind:    "decode_error",
			ErrorSnippet: decodeErr.Error(),
			Meta:         meta,
			Input:        body,
			Output:       raw,
			Err:          fmt.Errorf("llm: decode: %w", decodeErr),
		})
		return "", fmt.Errorf("llm: decode: %w", decodeErr)
	}
	if len(parsed.Choices) > 0 && parsed.Choices[0].FinishReason != "" {
		meta["finish_reason"] = parsed.Choices[0].FinishReason
	}
	if len(parsed.Choices) > 0 {
		meta["content_chars"] = len(strings.TrimSpace(parsed.Choices[0].Message.Content))
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:    source,
		Msg:       msg,
		Target:    "llm",
		Method:    http.MethodPost,
		URL:       resp.Request.URL.String(),
		Status:    resp.StatusCode,
		ElapsedMs: time.Since(startedAt).Milliseconds(),
		ReqBytes:  len(body),
		RespBytes: len(raw),
		Phase:     "done",
		Meta:      meta,
		Input:     body,
		Output:    raw,
	})
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llm: http %d: %s", resp.StatusCode, errorMessage(raw))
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
	userText := buildQAUserPrompt(req)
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
	var userMsg chatMessage
	if len(images) == 0 {
		userMsg = chatMessage{Role: "user", Content: userText}
	} else {
		parts := make([]contentPart, 0, len(images)*2+1)
		parts = append(parts, contentPart{Type: "text", Text: userText})
		for i, u := range images {
			parts = append(parts, contentPart{
				Type: "text",
				Text: fmt.Sprintf("@Image%d (Product reference #%d):", i+1, i+1),
			})
			parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: u}})
		}
		userMsg = chatMessage{Role: "user", Parts: parts}
	}
	payload := chatRequest{
		Model: c.model(),
		Messages: []chatMessage{
			{Role: "system", Content: qaSystemPrompt},
			userMsg,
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
	applyReasoningGuards(c.baseURL(), c.model(), &payload)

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
	if isOpenRouterURL(c.baseURL()) {
		httpReq.Header.Set("HTTP-Referer", "https://affiliatevideo.app")
		httpReq.Header.Set("X-Title", "AffiliateVideo")
	}
	if c.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return c.doChat(ctx, httpReq, body, buildLLMMeta(payload), "llm.(*OpenAICompatClient).CheckPromptQA", "Run prompt QA check with LLM")
}

// CompileHappyWanPrompt runs Stage 2: compiling an approved Thai storyboard
// (plus selected reference images) into a film-grade English HappyWan v2.0 JSON.
func (c *OpenAICompatClient) CompileHappyWanPrompt(ctx context.Context, req CompileRequest) (string, error) {
	if !c.configured() {
		return "", ErrNotConfigured
	}
	userText := buildCompileUserPrompt(req)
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
	var userMsg chatMessage
	sceneURL := strings.TrimSpace(req.SceneImageURL)
	if gridURL := strings.TrimSpace(req.StoryboardGridURL); gridURL != "" {
		panels := req.StoryboardGridPanels
		if panels <= 0 {
			panels = 1
		}
		// In Storyboard Shot Grid mode, attach ONLY @Image1 (the keyframe grid)
		// so Stage 2 never leaks store-model body shape from raw product photos.
		parts := []contentPart{
			{Type: "text", Text: userText},
			{Type: "text", Text: fmt.Sprintf("@Image1 (Storyboard shot grid keyframes for Shots 1–%d):", panels)},
			{Type: "image_url", ImageURL: &imageURL{URL: gridURL}},
		}
		userMsg = chatMessage{Role: "user", Parts: parts}
	} else if len(images) == 0 && sceneURL == "" {
		userMsg = chatMessage{Role: "user", Content: userText}
	} else {
		// Multimodal invariant: send only image_url parts (never video/audio URLs).
		parts := make([]contentPart, 0, len(images)*2+5)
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
		if sceneURL != "" {
			sceneIdx := sceneImageRefIndex(req.ProductImages, req.Cast, req.CharacterImageURL)
			parts = append(parts, contentPart{
				Type: "text",
				Text: fmt.Sprintf("@Image%d (Scene / environment reference):", sceneIdx),
			})
			parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: sceneURL}})
		}
		userMsg = chatMessage{Role: "user", Parts: parts}
	}

	payload := chatRequest{
		Model: c.model(),
		Messages: []chatMessage{
			{Role: "system", Content: buildCompilerSystemPrompt(req.PresetID, req.Archetype, req.VoiceMode)},
			userMsg,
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
	applyReasoningGuards(c.baseURL(), c.model(), &payload)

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
	if isOpenRouterURL(c.baseURL()) {
		httpReq.Header.Set("HTTP-Referer", "https://affiliatevideo.app")
		httpReq.Header.Set("X-Title", "AffiliateVideo")
	}
	if c.Stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return c.doChat(ctx, httpReq, body, buildLLMMeta(payload), "llm.(*OpenAICompatClient).CompileHappyWanPrompt", "Compile HappyWan English prompt with LLM")
}
