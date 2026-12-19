package pricing

import "testing"

func TestEstimateTHB(t *testing.T) {
	// ฿7.00 per second = 700 satang/s, no FX conversion.
	c := Config{Version: "test", THBPerSecond: 700, MarkupBps: 0}
	if got := c.EstimateTHB(10); got != 7000 {
		t.Fatalf("got %d want 7000", got)
	}
	c.MarkupBps = 1000 // 10%
	if got := c.EstimateTHB(10); got != 7700 {
		t.Fatalf("got %d want 7700", got)
	}
	if got := c.EstimateTHB(0); got != 0 {
		t.Fatalf("got %d want 0", got)
	}
}
