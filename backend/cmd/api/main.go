package main

import (
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/llm"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/statestore"
	"github.com/AtidC/AffiliateVideo/backend/internal/adapter/video"
	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
	"github.com/AtidC/AffiliateVideo/backend/internal/server"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/creative"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/wallet"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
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
	if keyID, secret := os.Getenv("HF_API_KEY_ID"), os.Getenv("HF_API_KEY_SECRET"); keyID != "" && secret != "" {
		generator = video.NewHiggsfieldGenerator(keyID, secret)
	}

	thbPerSecond := int64(700)
	if v := os.Getenv("PRICING_THB_PER_SECOND_SATANG"); v != "" {
		if parsed, err := strconv.ParseInt(v, 10, 64); err == nil && parsed > 0 {
			thbPerSecond = parsed
		}
	}
	cfg := pricing.Config{Version: "dev", THBPerSecond: thbPerSecond}

	srv := server.NewWithServices(creativeService, ledger, generator, cfg)
	log.Printf("api listening on :%s", port)
	if err := http.ListenAndServe(":"+port, srv.Handler()); err != nil {
		log.Fatal(err)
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
