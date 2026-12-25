package main

import (
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/server"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/project"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	logger, closeLog := newLogger()
	defer closeLog()
	// Make the ordered JSONL logger the default so adapters that log without
	// a request context (e.g. startup I/O) write to LOG_FILE too.
	slog.SetDefault(logger)

	// Provider secrets live in Cloudflare (Wrangler secrets) and are fetched
	// from the Worker /provider-config endpoint at startup. Plain env vars
	// still win when set, so local dev works without the Worker.
	applyProviderConfig(logger)

	creativeService := creative.NewService(llm.NewOpenAICompatClient(
		os.Getenv("LLM_API_KEY"),
		os.Getenv("LLM_BASE_URL"),
		os.Getenv("LLM_MODEL"),
	))
	if v := os.Getenv("LLM_JSON_MODE"); v == "false" || v == "0" {
		creativeService.SetLLMJSONMode(false)
	}
	if v := os.Getenv("LLM_REASONING_EFFORT"); v != "" {
		creativeService.SetLLMReasoningEffort(v)
	}
	if v := os.Getenv("LLM_MAX_COMPLETION_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			creativeService.SetLLMMaxCompletionTokens(n)
		}
	}
	applySampling(creativeService, os.Getenv("LLM_FREQUENCY_PENALTY"), os.Getenv("LLM_PRESENCE_PENALTY"), os.Getenv("LLM_TEMPERATURE"))

	var ledger wallet.Store = wallet.NewLedger()
	if stateURL, token := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN"); stateURL != "" && token != "" {
		ledger = statestore.NewD1Ledger(stateURL, token)
	}

	var generator video.Generator = video.StubGenerator{}
	hfKeyID, hfSecret := os.Getenv("HF_API_KEY_ID"), os.Getenv("HF_API_KEY_SECRET")
	if hfKeyID != "" && hfSecret != "" {
		generator = video.NewHiggsfieldGenerator(hfKeyID, hfSecret)
	}

	thbPerSecond := int64(700)
	if v := os.Getenv("PRICING_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			thbPerSecond = parsed
		}
	}
	thbPerSecond480p := thbPerSecond
	if v := os.Getenv("PRICING_480P_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			thbPerSecond480p = parsed
		}
	}
	thbPerSecond720p := thbPerSecond
	if v := os.Getenv("PRICING_720P_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			thbPerSecond720p = parsed
		}
	}
	cfg := pricing.Config{
		Version:          "dev",
		THBPerSecond:     thbPerSecond,
		THBPerSecond480p: thbPerSecond480p,
		THBPerSecond720p: thbPerSecond720p,
	}

	// ADR-05: when the Worker state API is configured, creative plans and
	// generation runs persist to D1 and survive restarts.
	if stateURL, token := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN"); stateURL != "" && token != "" {
		creativeStore := statestore.NewD1CreativeStore(stateURL, token)
		generationStore := statestore.NewD1GenerationStore(stateURL, token)
		projectStore := statestore.NewD1ProjectStore(stateURL, token)
		characterStore := statestore.NewD1CharacterStore(stateURL, token)
		creativeService = creative.NewServiceWithStore(creativeService.LLM(), creativeStore)
		generationService := generation.NewServiceWithStore(ledger, generator, cfg, generationStore)
		projectService := project.NewService(projectStore)
		characterService := character.NewService(characterStore)
		srv := server.NewWithFullServices(creativeService, ledger, generator, cfg, generationService, logger)
		srv.SetDomainServices(projectService, characterService)
		logger.Info("api listening on :" + port)
		if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
			logger.Error("api stopped", "error", err)
			closeLog()
			os.Exit(1)
		}
		return
	}

	srv := server.NewWithServicesAndLogger(creativeService, ledger, generator, cfg, logger)
	logger.Info("api listening on :" + port)
	if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
		logger.Error("api stopped", "error", err)
		closeLog()
		os.Exit(1)
	}
}

func newLogger() (*slog.Logger, func()) {
	output := io.Writer(os.Stdout)
	var file *os.File
	if path := os.Getenv("LOG_FILE"); path != "" {
		var err error
		file, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			log.Fatalf("open LOG_FILE: %v", err)
		}
		output = io.MultiWriter(os.Stdout, file)
	}
	logger := slog.New(newOrderedJSONHandler(output, &slog.HandlerOptions{
		ReplaceAttr: replaceLogTime,
	}))
	return logger, func() {
		if file != nil {
			_ = file.Close()
		}
	}
}

func replaceLogTime(_ []string, attr slog.Attr) slog.Attr {
	if attr.Key == slog.TimeKey && attr.Value.Kind() == slog.KindTime {
		return slog.String(slog.TimeKey, attr.Value.Time().Format("2006-01-02T15:04:05"))
	}
	return attr
}

// applyProviderConfig fills provider env vars from the Cloudflare Worker
// /provider-config endpoint when STATE_API_URL/STATE_TOKEN are set. Values
// already present in the environment take precedence (local dev override).
func applyProviderConfig(logger *slog.Logger) {
	stateURL, stateToken := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN")
	if stateURL == "" || stateToken == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := statestore.FetchProviderConfig(ctx, stateURL, stateToken)
	if err != nil {
		logger.Warn(
			"provider-config fetch failed; falling back to env vars",
			"error", err,
		)
		return
	}
	setDefaultEnv("LLM_API_KEY", cfg.LLM.APIKey)
	setDefaultEnv("LLM_BASE_URL", cfg.LLM.BaseURL)
	setDefaultEnv("LLM_MODEL", cfg.LLM.Model)
	setDefaultEnv("LLM_JSON_MODE", cfg.LLM.JSONMode)
	setDefaultEnv("LLM_REASONING_EFFORT", cfg.LLM.ReasoningEffort)
	if cfg.LLM.MaxCompletionTokens > 0 {
		setDefaultEnv("LLM_MAX_COMPLETION_TOKENS", strconv.Itoa(cfg.LLM.MaxCompletionTokens))
	}
	if cfg.LLM.FrequencyPenalty != nil {
		setDefaultEnv("LLM_FREQUENCY_PENALTY", strconv.FormatFloat(*cfg.LLM.FrequencyPenalty, 'f', -1, 64))
	}
	if cfg.LLM.PresencePenalty != nil {
		setDefaultEnv("LLM_PRESENCE_PENALTY", strconv.FormatFloat(*cfg.LLM.PresencePenalty, 'f', -1, 64))
	}
	if cfg.LLM.Temperature != nil {
		setDefaultEnv("LLM_TEMPERATURE", strconv.FormatFloat(*cfg.LLM.Temperature, 'f', -1, 64))
	}
	setDefaultEnv("HF_API_KEY_ID", cfg.Higgsfield.KeyID)
	setDefaultEnv("HF_API_KEY_SECRET", cfg.Higgsfield.KeySecret)
}

func setDefaultEnv(key, value string) {
	if value == "" {
		return
	}
	if os.Getenv(key) == "" {
		os.Setenv(key, value)
	}
}

// applySampling parses optional sampling params and forwards them to the LLM
// adapter. Invalid or empty values are skipped (provider defaults apply).
func applySampling(s *creative.Service, freq, pres, temp string) {
	var f, p, t *float64
	if v, err := strconv.ParseFloat(freq, 64); err == nil && v >= -2 && v <= 2 {
		f = &v
	}
	if v, err := strconv.ParseFloat(pres, 64); err == nil && v >= -2 && v <= 2 {
		p = &v
	}
	if v, err := strconv.ParseFloat(temp, 64); err == nil && v >= 0 && v <= 2 {
		t = &v
	}
	if f != nil || p != nil || t != nil {
		s.SetLLMSamplingParams(f, p, t)
	}
}
