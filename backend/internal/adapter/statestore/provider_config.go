// Package statestore: provider-config fetch from the Cloudflare Worker.
package statestore

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

// ProviderConfig carries provider credentials and LLM tuning values fetched
// from the Worker /provider-config endpoint (Wrangler secrets). Empty fields
// mean "not configured" and the caller falls back to its own defaults.
type ProviderConfig struct {
	LLM struct {
		APIKey              string
		BaseURL             string
		Model               string
		CreativeModel       string
		CompilerModel       string
		CompilerAPIKey      string
		CompilerBaseURL     string
		SocialModel         string
		SocialAPIKey        string
		SocialBaseURL       string
		SocialTemperature   *float64
		StoryModel          string
		StoryAPIKey         string
		StoryBaseURL        string
		StoryTemperature    *float64
		QAModel             string
		QAAPIKey            string
		QABaseURL           string
		CreativeTemperature *float64
		CompilerTemperature *float64
		// OpenRouter Stage 1 creative routing (safe multi-provider fallback
		// lives in cmd/api/main.go; empty = fall back to the base LLM).
		OpenRouterAPIKey       string
		CreativeAPIKey         string
		CreativeBaseURL        string
		SocialReasoningEffort  string
		StoryReasoningEffort   string
		JSONMode                  string // "false"/"0" disables JSON mode
		ReasoningEffort           string
		CreativeReasoningEffort   string
		MaxCompletionTokens       int
		FrequencyPenalty          *float64
		PresencePenalty           *float64
		Temperature               *float64
		// Stream: "false"/"0" disables SSE streaming; empty keeps the
		// adapter default (true).
		Stream string
		// MaxThinkingTokens caps reasoning tokens (0 = not configured).
		MaxThinkingTokens         int
		CreativeMaxThinkingTokens int
		// TimeoutSeconds / IdleTimeoutSeconds override per-call timeouts
		// (0 = not configured).
		TimeoutSeconds     int
		IdleTimeoutSeconds int
	}
	Higgsfield struct {
		KeyID           string
		KeySecret       string
		ImageModel      string
		ImageResolution string
	}
	Firebase struct {
		ProjectID string
	}
	Omise struct {
		SecretKey     string
		WebhookSecret string
	}
}

type providerConfigResponse struct {
	LLM struct {
		APIKey              string `json:"apiKey"`
		BaseURL             string `json:"baseUrl"`
		Model               string `json:"model"`
		CreativeModel       string `json:"creativeModel"`
		CompilerModel       string `json:"compilerModel"`
		CompilerAPIKey      string `json:"compilerApiKey"`
		CompilerBaseURL     string `json:"compilerBaseUrl"`
		SocialModel         string `json:"socialModel"`
		SocialAPIKey        string `json:"socialApiKey"`
		SocialBaseURL       string `json:"socialBaseUrl"`
		SocialTemperature   string `json:"socialTemperature"`
		StoryModel          string `json:"storyModel"`
		StoryAPIKey         string `json:"storyApiKey"`
		StoryBaseURL        string `json:"storyBaseUrl"`
		StoryTemperature    string `json:"storyTemperature"`
		QAModel             string `json:"qaModel"`
		QAAPIKey            string `json:"qaApiKey"`
		QABaseURL           string `json:"qaBaseUrl"`
		CreativeTemperature string `json:"creativeTemperature"`
		CompilerTemperature string `json:"compilerTemperature"`
		OpenRouterAPIKey       string `json:"openrouterApiKey"`
		CreativeAPIKey         string `json:"creativeApiKey"`
		CreativeBaseURL        string `json:"creativeBaseUrl"`
		SocialReasoningEffort  string `json:"socialReasoningEffort"`
		StoryReasoningEffort   string `json:"storyReasoningEffort"`
		JSONMode                  string `json:"jsonMode"`
		ReasoningEffort           string `json:"reasoningEffort"`
		CreativeReasoningEffort   string `json:"creativeReasoningEffort"`
		MaxCompletionTokens       string `json:"maxCompletionTokens"`
		FrequencyPenalty          string `json:"frequencyPenalty"`
		PresencePenalty           string `json:"presencePenalty"`
		Temperature               string `json:"temperature"`
		Stream                    string `json:"stream"`
		MaxThinkingTokens         string `json:"maxThinkingTokens"`
		CreativeMaxThinkingTokens string `json:"creativeMaxThinkingTokens"`
		TimeoutSeconds      string `json:"timeoutSeconds"`
		IdleTimeoutSeconds  string `json:"idleTimeoutSeconds"`
	} `json:"llm"`
	Higgsfield struct {
		KeyID           string `json:"keyId"`
		KeySecret       string `json:"keySecret"`
		ImageModel      string `json:"imageModel"`
		ImageResolution string `json:"imageResolution"`
	} `json:"higgsfield"`
	Firebase struct {
		ProjectID string `json:"projectId"`
	} `json:"firebase"`
	Omise struct {
		SecretKey     string `json:"secretKey"`
		WebhookSecret string `json:"webhookSecret"`
	} `json:"omise"`
}

// FetchProviderConfig reads provider secrets from the Worker. The Worker URL
// is the state API base (same origin), authenticated with the state token.
func FetchProviderConfig(ctx context.Context, stateBaseURL, stateToken string) (*ProviderConfig, error) {
	base := strings.TrimRight(stateBaseURL, "/")
	// Accept either the /state base or the worker root.
	base = strings.TrimSuffix(base, "/state")
	url := base + "/provider-config"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-State-Token", stateToken)
	client := &http.Client{Timeout: 15 * time.Second}
	startedAt := time.Now()
	resp, callErr := client.Do(req)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:       "statestore.FetchProviderConfig",
			Msg:          "Read provider config from worker",
			Target:       "worker_config",
			Method:       http.MethodGet,
			URL:          url,
			ElapsedMs:    elapsedMs,
			Phase:        "await_headers",
			ErrorKind:    "request_error",
			RedactOutput: true,
			Err:          fmt.Errorf("provider-config: %w", callErr),
		})
		return nil, fmt.Errorf("provider-config: %w", callErr)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:       "statestore.FetchProviderConfig",
			Msg:          "Read provider config from worker",
			Target:       "worker_config",
			Method:       http.MethodGet,
			URL:          url,
			Status:       resp.StatusCode,
			ElapsedMs:    elapsedMs,
			Phase:        "json_read",
			ErrorKind:    "stream_error",
			RedactOutput: true,
			Err:          err,
		})
		return nil, err
	}
	errorKind := ""
	if resp.StatusCode >= 400 {
		errorKind = "http_error"
	}
	// The response carries provider API keys: never log or dump it.
	logger.LogIO(ctx, logger.IOEvent{
		Source:       "statestore.FetchProviderConfig",
		Msg:          "Read provider config from worker",
		Target:       "worker_config",
		Method:       http.MethodGet,
		URL:          url,
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
		RespBytes:    len(raw),
		Phase:        "done",
		ErrorKind:    errorKind,
		RedactOutput: true,
	})
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider-config: http %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed providerConfigResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("provider-config: decode: %w", err)
	}
	cfg := &ProviderConfig{}
	cfg.LLM.APIKey = parsed.LLM.APIKey
	cfg.LLM.BaseURL = parsed.LLM.BaseURL
	cfg.LLM.Model = parsed.LLM.Model
	cfg.LLM.CreativeModel = parsed.LLM.CreativeModel
	cfg.LLM.CompilerModel = parsed.LLM.CompilerModel
	cfg.LLM.CompilerAPIKey = parsed.LLM.CompilerAPIKey
	cfg.LLM.CompilerBaseURL = parsed.LLM.CompilerBaseURL
	cfg.LLM.SocialModel = parsed.LLM.SocialModel
	cfg.LLM.SocialAPIKey = parsed.LLM.SocialAPIKey
	cfg.LLM.SocialBaseURL = parsed.LLM.SocialBaseURL
	if v, err := strconv.ParseFloat(parsed.LLM.SocialTemperature, 64); err == nil {
		cfg.LLM.SocialTemperature = &v
	}
	cfg.LLM.StoryModel = parsed.LLM.StoryModel
	cfg.LLM.StoryAPIKey = parsed.LLM.StoryAPIKey
	cfg.LLM.StoryBaseURL = parsed.LLM.StoryBaseURL
	if v, err := strconv.ParseFloat(parsed.LLM.StoryTemperature, 64); err == nil {
		cfg.LLM.StoryTemperature = &v
	}
	cfg.LLM.QAModel = parsed.LLM.QAModel
	cfg.LLM.QAAPIKey = parsed.LLM.QAAPIKey
	cfg.LLM.QABaseURL = parsed.LLM.QABaseURL
	cfg.LLM.OpenRouterAPIKey = parsed.LLM.OpenRouterAPIKey
	cfg.LLM.CreativeAPIKey = parsed.LLM.CreativeAPIKey
	cfg.LLM.CreativeBaseURL = parsed.LLM.CreativeBaseURL
	cfg.LLM.SocialReasoningEffort = parsed.LLM.SocialReasoningEffort
	cfg.LLM.StoryReasoningEffort = parsed.LLM.StoryReasoningEffort
	if v, err := strconv.ParseFloat(parsed.LLM.CreativeTemperature, 64); err == nil {
		cfg.LLM.CreativeTemperature = &v
	}
	if v, err := strconv.ParseFloat(parsed.LLM.CompilerTemperature, 64); err == nil {
		cfg.LLM.CompilerTemperature = &v
	}
	cfg.LLM.JSONMode = parsed.LLM.JSONMode
	cfg.LLM.ReasoningEffort = parsed.LLM.ReasoningEffort
	cfg.LLM.CreativeReasoningEffort = parsed.LLM.CreativeReasoningEffort
	if n, err := strconv.Atoi(parsed.LLM.MaxCompletionTokens); err == nil && n > 0 {
		cfg.LLM.MaxCompletionTokens = n
	}
	if n, err := strconv.Atoi(parsed.LLM.MaxThinkingTokens); err == nil && n > 0 {
		cfg.LLM.MaxThinkingTokens = n
	}
	if n, err := strconv.Atoi(parsed.LLM.CreativeMaxThinkingTokens); err == nil && n > 0 {
		cfg.LLM.CreativeMaxThinkingTokens = n
	}
	if n, err := strconv.Atoi(parsed.LLM.TimeoutSeconds); err == nil && n > 0 {
		cfg.LLM.TimeoutSeconds = n
	}
	if n, err := strconv.Atoi(parsed.LLM.IdleTimeoutSeconds); err == nil && n > 0 {
		cfg.LLM.IdleTimeoutSeconds = n
	}
	cfg.LLM.Stream = parsed.LLM.Stream
	if v, err := strconv.ParseFloat(parsed.LLM.FrequencyPenalty, 64); err == nil {
		cfg.LLM.FrequencyPenalty = &v
	}
	if v, err := strconv.ParseFloat(parsed.LLM.PresencePenalty, 64); err == nil {
		cfg.LLM.PresencePenalty = &v
	}
	if v, err := strconv.ParseFloat(parsed.LLM.Temperature, 64); err == nil {
		cfg.LLM.Temperature = &v
	}
	cfg.Higgsfield.KeyID = parsed.Higgsfield.KeyID
	cfg.Higgsfield.KeySecret = parsed.Higgsfield.KeySecret
	cfg.Higgsfield.ImageModel = parsed.Higgsfield.ImageModel
	cfg.Higgsfield.ImageResolution = parsed.Higgsfield.ImageResolution
	cfg.Firebase.ProjectID = parsed.Firebase.ProjectID
	cfg.Omise.SecretKey = parsed.Omise.SecretKey
	cfg.Omise.WebhookSecret = parsed.Omise.WebhookSecret
	return cfg, nil
}
