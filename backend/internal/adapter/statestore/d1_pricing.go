package statestore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/pricing"
)

// PricingRate mirrors a row in D1 pricing_rates (integer units only).
type PricingRate struct {
	ID                 string `json:"id"`
	Provider           string `json:"provider"`
	Model              string `json:"model"`
	Resolution         string `json:"resolution"`
	UserPriceSatangSec int64  `json:"userPriceSatangSec"`
	CostUSDMicrosSec   int64  `json:"costUsdMicrosSec"`
	MarkupBps          int64  `json:"markupBps"`
	Version            string `json:"version"`
	EffectiveFrom      string `json:"effectiveFrom"`
	EffectiveTo        string `json:"effectiveTo"`
	Notes              string `json:"notes"`
	UpdatedAt          string `json:"updatedAt"`
}

// FetchPricingConfig reads active resolution rates from the Worker state API
// (/state/pricing) and converts them into a pricing.Config snapshot.
func FetchPricingConfig(ctx context.Context, stateBaseURL, stateToken, provider, model string) (pricing.Config, error) {
	ledger := NewD1Ledger(stateBaseURL, stateToken)
	params := url.Values{}
	if strings.TrimSpace(provider) != "" {
		params.Set("provider", provider)
	}
	if strings.TrimSpace(model) != "" {
		params.Set("model", model)
	}
	path := "/pricing"
	if qs := params.Encode(); qs != "" {
		path += "?" + qs
	}
	raw, err := ledger.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return pricing.Config{}, err
	}
	var payload struct {
		Rates []PricingRate `json:"rates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return pricing.Config{}, fmt.Errorf("pricing: decode: %w", err)
	}
	if len(payload.Rates) == 0 {
		return pricing.Config{}, fmt.Errorf("pricing: no active rates found")
	}
	cfg := pricing.Config{}
	// Rows arrive ordered newest effective_from first; take the first active
	// entry per resolution.
	for _, r := range payload.Rates {
		if r.UserPriceSatangSec <= 0 {
			continue
		}
		switch r.Resolution {
		case "480p":
			if cfg.THBPerSecond480p == 0 {
				cfg.THBPerSecond480p = r.UserPriceSatangSec
				if cfg.MarkupBps == 0 {
					cfg.MarkupBps = r.MarkupBps
				}
				if cfg.Version == "" {
					cfg.Version = r.Version
				}
				if cfg.EffectiveFrom.IsZero() {
					cfg.EffectiveFrom, _ = time.Parse(time.RFC3339, r.EffectiveFrom)
				}
			}
		case "720p":
			if cfg.THBPerSecond720p == 0 {
				cfg.THBPerSecond720p = r.UserPriceSatangSec
				cfg.MarkupBps = r.MarkupBps
				cfg.Version = r.Version
				cfg.EffectiveFrom, _ = time.Parse(time.RFC3339, r.EffectiveFrom)
			}
		}
	}
	if cfg.THBPerSecond480p == 0 && cfg.THBPerSecond720p == 0 {
		return pricing.Config{}, fmt.Errorf("pricing: no supported 480p/720p rates found")
	}
	if cfg.THBPerSecond720p > 0 {
		cfg.THBPerSecond = cfg.THBPerSecond720p
	} else {
		cfg.THBPerSecond = cfg.THBPerSecond480p
	}
	if cfg.Version == "" {
		cfg.Version = "d1"
	}
	return cfg, nil
}
