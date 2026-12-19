package pricing

import "time"

// Config is a versioned pricing snapshot. Prices are in THB satang per output
// second. v1 does not convert FX: the THB rate is configured directly and
// already includes any operating buffer/markup.
type Config struct {
	Version       string    `json:"version"`
	EffectiveFrom time.Time `json:"effectiveFrom"`
	THBPerSecond  int64     `json:"thbPerSecondSatang"` // satang per output second
	MarkupBps     int64     `json:"markupBps"`          // basis points, 100 = 1%
}

// EstimateTHB converts output seconds to THB satang using the config.
func (c Config) EstimateTHB(seconds int) int64 {
	if seconds <= 0 {
		return 0
	}
	base := int64(seconds) * c.THBPerSecond
	markup := base * c.MarkupBps / 10000
	return base + markup
}
