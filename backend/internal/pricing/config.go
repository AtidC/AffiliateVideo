package pricing

import "time"

// Config is a versioned pricing snapshot. Prices are in THB satang per output
// second. v1 does not convert FX: the THB rate is configured directly and
// already includes any operating buffer/markup.
type Config struct {
	Version          string    `json:"version"`
	EffectiveFrom    time.Time `json:"effectiveFrom"`
	THBPerSecond     int64     `json:"thbPerSecondSatang"` // legacy fallback
	THBPerSecond480p int64     `json:"thbPerSecond480pSatang"`
	THBPerSecond720p int64     `json:"thbPerSecond720pSatang"`
	MarkupBps        int64     `json:"markupBps"` // basis points, 100 = 1%
}

// EstimateTHB converts output seconds to THB satang using the config.
func (c Config) EstimateTHB(seconds int) int64 {
	return c.EstimateTHBForResolution(seconds, "")
}

// EstimateTHBForResolution applies the resolution-specific THB-per-second
// rate. An empty resolution uses the legacy single-rate fallback.
func (c Config) EstimateTHBForResolution(seconds int, resolution string) int64 {
	if seconds <= 0 {
		return 0
	}
	rate := c.THBPerSecond
	switch resolution {
	case "480p":
		if c.THBPerSecond480p > 0 {
			rate = c.THBPerSecond480p
		}
	case "720p":
		if c.THBPerSecond720p > 0 {
			rate = c.THBPerSecond720p
		}
	}
	base := int64(seconds) * rate
	markup := base * c.MarkupBps / 10000
	return base + markup
}
