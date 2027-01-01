package main

import (
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/image"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	paymentadapter "github.com/AtidC/AffiliateVideo/backend/internal/adapter/payment"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	applog "github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/server"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/character"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/prompt"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/generation"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/payment"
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

	baseAPIKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	creativeModel := firstNonEmpty(os.Getenv("LLM_CREATIVE_MODEL"), os.Getenv("LLM_MODEL"))
	compilerModel := firstNonEmpty(os.Getenv("LLM_COMPILER_MODEL"), os.Getenv("LLM_MODEL"))
	socialModel := os.Getenv("LLM_SOCIAL_MODEL")
	storyModel := os.Getenv("LLM_STORY_MODEL")
	qaModel := os.Getenv("LLM_QA_MODEL")

	// Safe multi-provider routing: the Stage 1 creative tier may point at
	// OpenRouter, but the Deploy.com LLM_API_KEY must NEVER be sent there.
	// When a non-base creative base URL is configured without any creative
	// API key, fall back to the base LLM and warn loudly.
	openrouterKey := os.Getenv("OPENROUTER_API_KEY")
	creativeAPIKey := firstNonEmpty(os.Getenv("LLM_CREATIVE_API_KEY"), openrouterKey)
	creativeBaseURL := os.Getenv("LLM_CREATIVE_BASE_URL")
	if creativeBaseURL != "" && creativeBaseURL != baseURL && creativeAPIKey == "" {
		logger.Warn(
			"creative provider API key not configured; falling back to base LLM",
			"creative_base_url", creativeBaseURL,
			"base_url", baseURL,
		)
		creativeAPIKey = ""
		creativeBaseURL = ""
	}
	creativeClient := llm.NewOpenAICompatClient(creativeAPIKey, firstNonEmpty(creativeBaseURL, baseURL), creativeModel)
	compilerClient := llm.NewOpenAICompatClient(
		firstNonEmpty(os.Getenv("LLM_COMPILER_API_KEY"), baseAPIKey),
		firstNonEmpty(os.Getenv("LLM_COMPILER_BASE_URL"), baseURL),
		compilerModel,
	)
	var socialClient *llm.OpenAICompatClient
	if socialModel != "" || os.Getenv("LLM_SOCIAL_API_KEY") != "" || os.Getenv("LLM_SOCIAL_BASE_URL") != "" {
		socialClient = llm.NewOpenAICompatClient(
			firstNonEmpty(os.Getenv("LLM_SOCIAL_API_KEY"), creativeAPIKey, baseAPIKey),
			firstNonEmpty(os.Getenv("LLM_SOCIAL_BASE_URL"), creativeBaseURL, baseURL),
			firstNonEmpty(socialModel, creativeModel),
		)
	}
	var storyClient *llm.OpenAICompatClient
	if storyModel != "" || os.Getenv("LLM_STORY_API_KEY") != "" || os.Getenv("LLM_STORY_BASE_URL") != "" {
		storyClient = llm.NewOpenAICompatClient(
			firstNonEmpty(os.Getenv("LLM_STORY_API_KEY"), creativeAPIKey, baseAPIKey),
			firstNonEmpty(os.Getenv("LLM_STORY_BASE_URL"), creativeBaseURL, baseURL),
			firstNonEmpty(storyModel, creativeModel),
		)
	}
	var qaClient *llm.OpenAICompatClient
	if qaModel != "" || os.Getenv("LLM_QA_API_KEY") != "" || os.Getenv("LLM_QA_BASE_URL") != "" {
		qaClient = llm.NewOpenAICompatClient(
			firstNonEmpty(os.Getenv("LLM_QA_API_KEY"), baseAPIKey),
			firstNonEmpty(os.Getenv("LLM_QA_BASE_URL"), baseURL),
			firstNonEmpty(qaModel, creativeModel),
		)
	}

	promptService := prompt.NewService(creativeClient)
	promptService.SetCompilerLLM(compilerClient)
	if socialClient != nil {
		promptService.SetSocialLLM(socialClient)
	}
	if storyClient != nil {
		promptService.SetStoryLLM(storyClient)
	}
	if qaClient != nil {
		promptService.SetQALLM(qaClient)
	}
	optionalClients := []*llm.OpenAICompatClient{compilerClient}
	for _, c := range []*llm.OpenAICompatClient{socialClient, storyClient, qaClient} {
		if c != nil {
			optionalClients = append(optionalClients, c)
		}
	}
	if v := os.Getenv("LLM_JSON_MODE"); v == "false" || v == "0" {
		promptService.SetLLMJSONMode(false)
		for _, c := range optionalClients {
			c.SetJSONMode(false)
		}
	}
	globalEffort := os.Getenv("LLM_REASONING_EFFORT")
	creativeEffort := firstNonEmpty(os.Getenv("LLM_CREATIVE_REASONING_EFFORT"), globalEffort)
	if creativeEffort != "" {
		promptService.SetLLMReasoningEffort(creativeEffort)
	}
	if globalEffort != "" {
		for _, c := range optionalClients {
			c.SetReasoningEffort(globalEffort)
		}
	} else {
		compilerClient.SetReasoningEffort("low")
	}
	// Per-tier reasoning effort overrides (creative tier already applied via
	// SetLLMReasoningEffort; social/story fall back to creative then global).
	if socialClient != nil {
		if socialEffort := firstNonEmpty(os.Getenv("LLM_SOCIAL_REASONING_EFFORT"), creativeEffort, globalEffort); socialEffort != "" {
			socialClient.SetReasoningEffort(socialEffort)
		}
	}
	if storyClient != nil {
		if storyEffort := firstNonEmpty(os.Getenv("LLM_STORY_REASONING_EFFORT"), creativeEffort, globalEffort); storyEffort != "" {
			storyClient.SetReasoningEffort(storyEffort)
		}
	}
	if compilerEffort := firstNonEmpty(globalEffort, "low"); compilerEffort != "" {
		compilerClient.SetReasoningEffort(compilerEffort)
	}
	if v := os.Getenv("LLM_STREAM"); v != "" {
		streamEnabled := v != "false" && v != "0"
		promptService.SetLLMStream(streamEnabled)
		for _, c := range optionalClients {
			c.SetStream(streamEnabled)
		}
	}
	if v := os.Getenv("LLM_MAX_THINKING_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			for _, c := range optionalClients {
				c.SetMaxThinkingTokens(n)
			}
		}
	}
	creativeThinking := firstNonEmpty(os.Getenv("LLM_CREATIVE_MAX_THINKING_TOKENS"), os.Getenv("LLM_MAX_THINKING_TOKENS"))
	if creativeThinking != "" {
		if n, err := strconv.Atoi(creativeThinking); err == nil && n > 0 {
			promptService.SetLLMMaxThinkingTokens(n)
		}
	}
	totalSeconds, idleSeconds := 0, 0
	if v := os.Getenv("LLM_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			totalSeconds = n
		}
	}
	if v := os.Getenv("LLM_IDLE_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			idleSeconds = n
		}
	}
	if totalSeconds > 0 || idleSeconds > 0 {
		promptService.SetLLMTimeouts(
			time.Duration(totalSeconds)*time.Second,
			time.Duration(idleSeconds)*time.Second,
		)
		for _, c := range optionalClients {
			c.SetTimeouts(
				time.Duration(totalSeconds)*time.Second,
				time.Duration(idleSeconds)*time.Second,
			)
		}
	}
	if v := os.Getenv("LLM_MAX_COMPLETION_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			promptService.SetLLMMaxCompletionTokens(n)
			for _, c := range optionalClients {
				c.SetMaxCompletionTokens(n)
			}
		}
	}
	creativeTemp := firstNonEmpty(os.Getenv("LLM_CREATIVE_TEMPERATURE"), os.Getenv("LLM_TEMPERATURE"), "0.8")
	compilerTemp := firstNonEmpty(os.Getenv("LLM_COMPILER_TEMPERATURE"), "0.35")
	socialTemp := firstNonEmpty(os.Getenv("LLM_SOCIAL_TEMPERATURE"), "0.8")
	storyTemp := firstNonEmpty(os.Getenv("LLM_STORY_TEMPERATURE"), "0.9")
	applySampling(promptService, os.Getenv("LLM_FREQUENCY_PENALTY"), os.Getenv("LLM_PRESENCE_PENALTY"), creativeTemp)
	applyClientSampling(compilerClient, os.Getenv("LLM_FREQUENCY_PENALTY"), os.Getenv("LLM_PRESENCE_PENALTY"), compilerTemp)
	if socialClient != nil {
		applyClientSampling(socialClient, os.Getenv("LLM_FREQUENCY_PENALTY"), os.Getenv("LLM_PRESENCE_PENALTY"), socialTemp)
	}
	if storyClient != nil {
		applyClientSampling(storyClient, os.Getenv("LLM_FREQUENCY_PENALTY"), os.Getenv("LLM_PRESENCE_PENALTY"), storyTemp)
	}
	logger.Info(
		"multi-model llm pipeline configured",
		"creative_model", creativeModel,
		"creative_temperature", creativeTemp,
		"creative_reasoning_effort", firstNonEmpty(creativeEffort, "(default)"),
		"creative_base_url", firstNonEmpty(creativeBaseURL, baseURL),
		"social_model", firstNonEmpty(socialModel, "(fallback:creative)"),
		"social_reasoning_effort", firstNonEmpty(os.Getenv("LLM_SOCIAL_REASONING_EFFORT"), creativeEffort, globalEffort, "(default)"),
		"story_model", firstNonEmpty(storyModel, "(fallback:creative)"),
		"story_reasoning_effort", firstNonEmpty(os.Getenv("LLM_STORY_REASONING_EFFORT"), creativeEffort, globalEffort, "(default)"),
		"compiler_model", compilerModel,
		"compiler_base_url", firstNonEmpty(os.Getenv("LLM_COMPILER_BASE_URL"), baseURL),
		"compiler_temperature", compilerTemp,
		"qa_model", firstNonEmpty(qaModel, "(fallback:creative)"),
	)

	var ledger wallet.Store = wallet.NewLedger()
	if stateURL, token := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN"); stateURL != "" && token != "" {
		ledger = statestore.NewD1Ledger(stateURL, token)
	}

	var generator video.Generator = video.StubGenerator{}
	var imageGen image.Generator
	hfKeyID, hfSecret := os.Getenv("HF_API_KEY_ID"), os.Getenv("HF_API_KEY_SECRET")
	if hfKeyID != "" && hfSecret != "" {
		generator = video.NewHiggsfieldGenerator(hfKeyID, hfSecret)
		if v := os.Getenv("HF_IMAGE_ENABLED"); v != "false" && v != "0" {
			imageGen = image.NewHiggsfieldGenerator(hfKeyID, hfSecret, os.Getenv("HF_IMAGE_MODEL"), os.Getenv("HF_IMAGE_RESOLUTION"))
			promptService.SetImageGenerator(imageGen)
			logger.Info(
				"storyboard grid image generator configured",
				"image_model", imageGen.ModelName(),
				"image_resolution", firstNonEmpty(os.Getenv("HF_IMAGE_RESOLUTION"), image.DefaultResolution),
			)
		}
	}

	cfg := pricing.Config{
		Version:          "default-v1",
		THBPerSecond:     400,
		THBPerSecond480p: 200,
		THBPerSecond720p: 400,
	}
	pricingSource := "default"
	if stateURL, token := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN"); stateURL != "" && token != "" {
		pCtx, pCancel := context.WithTimeout(context.Background(), 10*time.Second)
		if d1Cfg, err := statestore.FetchPricingConfig(pCtx, stateURL, token, "higgsfield", video.DefaultModel); err == nil {
			cfg = d1Cfg
			pricingSource = "d1"
		} else {
			logger.Warn("pricing load from D1 failed; falling back to defaults/env", "error", err)
		}
		pCancel()
	}
	if v := os.Getenv("PRICING_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			cfg.THBPerSecond = parsed
			pricingSource = "env"
		}
	}
	if v := os.Getenv("PRICING_480P_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			cfg.THBPerSecond480p = parsed
			pricingSource = "env"
		}
	}
	if v := os.Getenv("PRICING_720P_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			cfg.THBPerSecond720p = parsed
			pricingSource = "env"
		}
	}
	logger.Info(
		"active pricing loaded",
		"source", pricingSource,
		"version", cfg.Version,
		"480p_satang_sec", cfg.THBPerSecond480p,
		"720p_satang_sec", cfg.THBPerSecond720p,
	)

	// Group 1 hardening defaults (all configurable via env; 0 disables).
	pollMinIntervalSec := envIntDefault("GENERATION_POLL_MIN_INTERVAL_SECONDS", 5)
	terminalTTLMin := envIntDefault("GENERATION_TERMINAL_TTL_MINUTES", 15)
	llmDailyFree := envIntDefault("LLM_DAILY_LIMIT_FREE", 10)
	llmDailyPaid := envIntDefault("LLM_DAILY_LIMIT_PAID", 50)
	logMaxBodyBytes := envIntDefault("LOG_MAX_BODY_BYTES", 65536)
	logDumpDir := strings.TrimSpace(os.Getenv("LOG_DUMP_DIR"))
	applog.SetDumpDir(logDumpDir)
	logger.Info(
		"hardening config loaded",
		"poll_min_interval_sec", pollMinIntervalSec,
		"terminal_ttl_min", terminalTTLMin,
		"llm_daily_limit_free", llmDailyFree,
		"llm_daily_limit_paid", llmDailyPaid,
		"log_max_body_bytes", logMaxBodyBytes,
		"log_dump_enabled", applog.DumpEnabled(),
	)

	// ADR-05: when the Worker state API is configured, creative plans and
	// generation runs persist to D1 and survive restarts.
	if stateURL, token := os.Getenv("STATE_API_URL"), os.Getenv("STATE_TOKEN"); stateURL != "" && token != "" {
		promptStore := statestore.NewD1PromptStore(stateURL, token)
		generationStore := statestore.NewD1GenerationStore(stateURL, token)
		projectStore := statestore.NewD1ProjectStore(stateURL, token)
		characterStore := statestore.NewD1CharacterStore(stateURL, token)
		promptService = prompt.NewServiceWithStore(promptService.LLM(), promptStore)
		promptService.SetCompilerLLM(compilerClient)
		if socialClient != nil {
			promptService.SetSocialLLM(socialClient)
		}
		if storyClient != nil {
			promptService.SetStoryLLM(storyClient)
		}
		if qaClient != nil {
			promptService.SetQALLM(qaClient)
		}
		if imageGen != nil {
			promptService.SetImageGenerator(imageGen)
		}
		generationService := generation.NewServiceWithStore(ledger, generator, cfg, generationStore)
		if pollMinIntervalSec > 0 {
			generationService.SetPollThrottle(time.Duration(pollMinIntervalSec) * time.Second)
		}
		if terminalTTLMin > 0 {
			generationService.SetTerminalCacheTTL(time.Duration(terminalTTLMin) * time.Minute)
		}
		projectService := project.NewService(projectStore)
		characterService := character.NewService(characterStore)
		srv := server.NewWithFullServices(promptService, ledger, generator, cfg, generationService, logger)
		srv.SetDomainServices(projectService, characterService)
		srv.SetLLMRateLimiter(llmDailyFree, llmDailyPaid)
		srv.SetMaxLoggedBodyBytes(logMaxBodyBytes)
		configureAuthAndPayments(srv, ledger, statestore.NewD1PaymentStore(stateURL, token), logger)
		logger.Info("api listening on :" + port)
		if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
			logger.Error("api stopped", "error", err)
			closeLog()
			os.Exit(1)
		}
		return
	}

	generationService := generation.NewService(ledger, generator, cfg)
	if pollMinIntervalSec > 0 {
		generationService.SetPollThrottle(time.Duration(pollMinIntervalSec) * time.Second)
	}
	srv := server.NewWithFullServices(promptService, ledger, generator, cfg, generationService, logger)
	srv.SetLLMRateLimiter(llmDailyFree, llmDailyPaid)
	srv.SetMaxLoggedBodyBytes(logMaxBodyBytes)
	configureAuthAndPayments(srv, ledger, payment.NewMemoryStore(), logger)
	logger.Info("api listening on :" + port)
	if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
		logger.Error("api stopped", "error", err)
		closeLog()
		os.Exit(1)
	}
}

func configureAuthAndPayments(srv *server.Server, ledger wallet.Store, paymentStore payment.Store, logger *slog.Logger) {
	fbProject := os.Getenv("FIREBASE_PROJECT_ID")
	if fbProject != "" {
		srv.SetAuthVerifier(server.NewFirebaseVerifier(fbProject))
	}
	omiseMock := strings.EqualFold(os.Getenv("OMISE_MOCK_MODE"), "true") || os.Getenv("OMISE_MOCK_MODE") == "1"
	omiseKey := os.Getenv("OMISE_SECRET_KEY")
	omiseWebhookSecret := os.Getenv("OMISE_WEBHOOK_SECRET")
	if omiseMock {
		// Use in-memory store for mock payment intents so local tests don't
		// require deploying /state/payment-intent or pollute remote D1.
		// Wallet crediting still writes to the real D1 ledger.
		srv.SetPaymentService(payment.NewService(paymentadapter.NewMockOmiseGateway(), payment.NewMemoryStore(), ledger))
	} else if omiseKey != "" {
		omiseClient := paymentadapter.NewOmiseClient(omiseKey, omiseWebhookSecret)
		srv.SetPaymentService(payment.NewService(omiseClient, paymentStore, ledger))
	}
	logger.Info(
		"auth and payment config loaded",
		"firebase_auth_enabled", fbProject != "",
		"omise_promptpay_enabled", omiseMock || omiseKey != "",
		"omise_mock_mode", omiseMock,
		"omise_webhook_secret_set", !omiseMock && omiseWebhookSecret != "",
	)
}

func envIntDefault(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return fallback
	}
	return n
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
		return slog.String(slog.TimeKey, attr.Value.Time().Format("2006-01-02T15:04:05.000"))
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
	setDefaultEnv("LLM_CREATIVE_MODEL", cfg.LLM.CreativeModel)
	setDefaultEnv("LLM_COMPILER_MODEL", cfg.LLM.CompilerModel)
	setDefaultEnv("LLM_COMPILER_API_KEY", cfg.LLM.CompilerAPIKey)
	setDefaultEnv("LLM_COMPILER_BASE_URL", cfg.LLM.CompilerBaseURL)
	setDefaultEnv("LLM_SOCIAL_MODEL", cfg.LLM.SocialModel)
	setDefaultEnv("LLM_SOCIAL_API_KEY", cfg.LLM.SocialAPIKey)
	setDefaultEnv("LLM_SOCIAL_BASE_URL", cfg.LLM.SocialBaseURL)
	if cfg.LLM.SocialTemperature != nil {
		setDefaultEnv("LLM_SOCIAL_TEMPERATURE", strconv.FormatFloat(*cfg.LLM.SocialTemperature, 'f', -1, 64))
	}
	setDefaultEnv("LLM_STORY_MODEL", cfg.LLM.StoryModel)
	setDefaultEnv("LLM_STORY_API_KEY", cfg.LLM.StoryAPIKey)
	setDefaultEnv("LLM_STORY_BASE_URL", cfg.LLM.StoryBaseURL)
	if cfg.LLM.StoryTemperature != nil {
		setDefaultEnv("LLM_STORY_TEMPERATURE", strconv.FormatFloat(*cfg.LLM.StoryTemperature, 'f', -1, 64))
	}
	setDefaultEnv("LLM_QA_MODEL", cfg.LLM.QAModel)
	setDefaultEnv("LLM_QA_API_KEY", cfg.LLM.QAAPIKey)
	setDefaultEnv("LLM_QA_BASE_URL", cfg.LLM.QABaseURL)
	setDefaultEnv("OPENROUTER_API_KEY", cfg.LLM.OpenRouterAPIKey)
	setDefaultEnv("LLM_CREATIVE_API_KEY", cfg.LLM.CreativeAPIKey)
	setDefaultEnv("LLM_CREATIVE_BASE_URL", cfg.LLM.CreativeBaseURL)
	setDefaultEnv("LLM_SOCIAL_REASONING_EFFORT", cfg.LLM.SocialReasoningEffort)
	setDefaultEnv("LLM_STORY_REASONING_EFFORT", cfg.LLM.StoryReasoningEffort)
	if cfg.LLM.CreativeTemperature != nil {
		setDefaultEnv("LLM_CREATIVE_TEMPERATURE", strconv.FormatFloat(*cfg.LLM.CreativeTemperature, 'f', -1, 64))
	}
	if cfg.LLM.CompilerTemperature != nil {
		setDefaultEnv("LLM_COMPILER_TEMPERATURE", strconv.FormatFloat(*cfg.LLM.CompilerTemperature, 'f', -1, 64))
	}
	setDefaultEnv("LLM_JSON_MODE", cfg.LLM.JSONMode)
	setDefaultEnv("LLM_REASONING_EFFORT", cfg.LLM.ReasoningEffort)
	setDefaultEnv("LLM_CREATIVE_REASONING_EFFORT", cfg.LLM.CreativeReasoningEffort)
	setDefaultEnv("LLM_STREAM", cfg.LLM.Stream)
	if cfg.LLM.MaxThinkingTokens > 0 {
		setDefaultEnv("LLM_MAX_THINKING_TOKENS", strconv.Itoa(cfg.LLM.MaxThinkingTokens))
	}
	if cfg.LLM.CreativeMaxThinkingTokens > 0 {
		setDefaultEnv("LLM_CREATIVE_MAX_THINKING_TOKENS", strconv.Itoa(cfg.LLM.CreativeMaxThinkingTokens))
	}
	if cfg.LLM.TimeoutSeconds > 0 {
		setDefaultEnv("LLM_TIMEOUT_SECONDS", strconv.Itoa(cfg.LLM.TimeoutSeconds))
	}
	if cfg.LLM.IdleTimeoutSeconds > 0 {
		setDefaultEnv("LLM_IDLE_TIMEOUT_SECONDS", strconv.Itoa(cfg.LLM.IdleTimeoutSeconds))
	}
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
	setDefaultEnv("HF_IMAGE_MODEL", cfg.Higgsfield.ImageModel)
	setDefaultEnv("HF_IMAGE_RESOLUTION", cfg.Higgsfield.ImageResolution)
	setDefaultEnv("FIREBASE_PROJECT_ID", cfg.Firebase.ProjectID)
	setDefaultEnv("OMISE_SECRET_KEY", cfg.Omise.SecretKey)
	setDefaultEnv("OMISE_WEBHOOK_SECRET", cfg.Omise.WebhookSecret)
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
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func applyClientSampling(c *llm.OpenAICompatClient, freq, pres, temp string) {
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
		c.SetSamplingParams(f, p, t)
	}
}

func applySampling(s *prompt.Service, freq, pres, temp string) {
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
