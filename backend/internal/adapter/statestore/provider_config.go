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
		JSONMode            string // "false"/"0" disables JSON mode
		ReasoningEffort     string
		MaxCompletionTokens int
		FrequencyPenalty    *float64
		PresencePenalty     *float64
		Temperature         *float64
		// Stream: "false"/"0" disables SSE streaming; empty keeps the
		// adapter default (true).
		Stream string
		// MaxThinkingTokens caps reasoning tokens (0 = not configured).
		MaxThinkingTokens int
		// TimeoutSeconds / IdleTimeoutSeconds override per-call timeouts
		// (0 = not configured).
		TimeoutSeconds     int
		IdleTimeoutSeconds int
	}
	Higgsfield struct {
		KeyID     string
		KeySecret string
	}
}

type providerConfigResponse struct {
	LLM struct {
		APIKey              string `json:"apiKey"`
		BaseURL             string `json:"baseUrl"`
		Model               string `json:"model"`
		JSONMode            string `json:"jsonMode"`
		ReasoningEffort     string `json:"reasoningEffort"`
		MaxCompletionTokens string `json:"maxCompletionTokens"`
		FrequencyPenalty    string `json:"frequencyPenalty"`
		PresencePenalty     string `json:"presencePenalty"`
		Temperature         string `json:"temperature"`
		Stream              string `json:"stream"`
		MaxThinkingTokens   string `json:"maxThinkingTokens"`
		TimeoutSeconds      string `json:"timeoutSeconds"`
		IdleTimeoutSeconds  string `json:"idleTimeoutSeconds"`
	} `json:"llm"`
	Higgsfield struct {
		KeyID     string `json:"keyId"`
		KeySecret string `json:"keySecret"`
	} `json:"higgsfield"`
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
			Source:    "statestore.FetchProviderConfig",
			Msg:       "Read provider config from worker",
			Target:    "worker_config",
			Method:    http.MethodGet,
			URL:       url,
			ElapsedMs: elapsedMs,
			Err:       fmt.Errorf("provider-config: %w", callErr),
		})
		return nil, fmt.Errorf("provider-config: %w", callErr)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    "statestore.FetchProviderConfig",
			Msg:       "Read provider config from worker",
			Target:    "worker_config",
			Method:    http.MethodGet,
			URL:       url,
			Status:    resp.StatusCode,
			ElapsedMs: elapsedMs,
			Err:       err,
		})
		return nil, err
	}
	// The response carries provider API keys: never log it.
	logger.LogIO(ctx, logger.IOEvent{
		Source:       "statestore.FetchProviderConfig",
		Msg:          "Read provider config from worker",
		Target:       "worker_config",
		Method:       http.MethodGet,
		URL:          url,
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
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
	cfg.LLM.JSONMode = parsed.LLM.JSONMode
	cfg.LLM.ReasoningEffort = parsed.LLM.ReasoningEffort
	if n, err := strconv.Atoi(parsed.LLM.MaxCompletionTokens); err == nil && n > 0 {
		cfg.LLM.MaxCompletionTokens = n
	}
	if n, err := strconv.Atoi(parsed.LLM.MaxThinkingTokens); err == nil && n > 0 {
		cfg.LLM.MaxThinkingTokens = n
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
	return cfg, nil
}
