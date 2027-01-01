package payment

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

// MockOmiseGateway simulates Omise PromptPay charges in-memory for local
// development when live/test Omise activation is unavailable.
type MockOmiseGateway struct {
	mu      sync.RWMutex
	charges map[string]PromptPayCharge
	seq     atomic.Int64
	now     func() time.Time
}

func NewMockOmiseGateway() *MockOmiseGateway {
	return &MockOmiseGateway{
		charges: map[string]PromptPayCharge{},
		now:     time.Now,
	}
}

func (m *MockOmiseGateway) HasWebhookSecret() bool { return false }

func (m *MockOmiseGateway) VerifyWebhookSignature(_, _ string, _ []byte) bool { return false }

func (m *MockOmiseGateway) CreatePromptPayCharge(
	_ context.Context,
	amount domain.Satang,
	_ map[string]string,
	_ string,
) (PromptPayCharge, error) {
	n := m.seq.Add(1)
	chargeID := fmt.Sprintf("chrg_mock_%d_%04d", m.now().UnixNano(), n)
	sourceID := fmt.Sprintf("src_mock_%d_%04d", m.now().UnixNano(), n)
	exp := m.now().UTC().Add(15 * time.Minute)
	charge := PromptPayCharge{
		ChargeID:   chargeID,
		SourceID:   sourceID,
		Amount:     amount,
		Currency:   "THB",
		Status:     "pending",
		Paid:       false,
		QRImageURL: buildMockQRDataURI(chargeID, amount),
		ExpiresAt:  &exp,
	}
	m.mu.Lock()
	m.charges[chargeID] = charge
	m.mu.Unlock()
	return charge, nil
}

func (m *MockOmiseGateway) GetCharge(_ context.Context, chargeID string) (PromptPayCharge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	charge, ok := m.charges[strings.TrimSpace(chargeID)]
	if !ok {
		return PromptPayCharge{}, fmt.Errorf("%w: mock charge not found", ErrProviderError)
	}
	if charge.Status == "pending" && charge.ExpiresAt != nil && m.now().UTC().After(*charge.ExpiresAt) {
		charge.Status = "expired"
		m.charges[charge.ChargeID] = charge
	}
	return charge, nil
}

// SimulateResult updates a mock charge to successful, failed, or expired.
func (m *MockOmiseGateway) SimulateResult(chargeID, status string) error {
	normalized := strings.ToLower(strings.TrimSpace(status))
	if normalized != "successful" && normalized != "failed" && normalized != "expired" {
		return fmt.Errorf("%w: unsupported mock status %q", ErrProviderError, status)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	charge, ok := m.charges[strings.TrimSpace(chargeID)]
	if !ok {
		return fmt.Errorf("%w: mock charge not found", ErrProviderError)
	}
	charge.Status = normalized
	charge.Paid = normalized == "successful"
	m.charges[charge.ChargeID] = charge
	return nil
}

// buildMockQRDataURI renders a deterministic inline SVG QR placeholder so the
// PromptPay modal works cleanly offline with zero external requests.
func buildMockQRDataURI(seed string, amount domain.Satang) string {
	const grid = 21
	const cell = 8
	const pad = 16
	size := grid*cell + pad*2
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", seed, amount)))

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">`, size, size+32, size, size+32)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" rx="12" fill="#ffffff"/>`, size, size+32)

	isFinder := func(r, c int) (bool, bool) {
		corners := [][2]int{{0, 0}, {0, grid - 7}, {grid - 7, 0}}
		for _, cr := range corners {
			dr, dc := r-cr[0], c-cr[1]
			if dr >= 0 && dr < 7 && dc >= 0 && dc < 7 {
				outer := dr == 0 || dr == 6 || dc == 0 || dc == 6
				inner := dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4
				return true, outer || inner
			}
		}
		return false, false
	}

	for r := 0; r < grid; r++ {
		for c := 0; c < grid; c++ {
			fill := false
			if inFinder, on := isFinder(r, c); inFinder {
				fill = on
			} else {
				idx := (r*grid + c) % len(hash)
				bit := (r + c) % 8
				fill = (hash[idx]>>bit)&1 == 1
			}
			if fill {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#1f2a22"/>`, pad+c*cell, pad+r*cell, cell, cell)
			}
		}
	}

	baht := int64(amount) / 100
	satang := int64(amount) % 100
	fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" font-family="sans-serif" font-size="11" font-weight="700" fill="#1b5e3a">PromptPay TEST · ฿%d.%02d</text>`, size/2, size+14, baht, satang)
	b.WriteString(`</svg>`)

	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(b.String()))
}
