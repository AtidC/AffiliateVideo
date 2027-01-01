package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

const defaultOmiseBaseURL = "https://api.omise.co"

var (
	ErrNotConfigured = errors.New("omise payment gateway not configured")
	ErrProviderError = errors.New("omise payment gateway error")
)

// PromptPayCharge is the normalized charge state returned by a payment gateway.
type PromptPayCharge struct {
	ChargeID   string
	SourceID   string
	Amount     domain.Satang
	Currency   string
	Status     string
	Paid       bool
	QRImageURL string
	ExpiresAt  *time.Time
}

// Gateway abstracts Omise PromptPay operations for testability.
type Gateway interface {
	CreatePromptPayCharge(ctx context.Context, amount domain.Satang, metadata map[string]string, idempotencyKey string) (PromptPayCharge, error)
	GetCharge(ctx context.Context, chargeID string) (PromptPayCharge, error)
	VerifyWebhookSignature(signatureHeader, timestampHeader string, payload []byte) bool
	HasWebhookSecret() bool
}

// OmiseClient calls the Omise REST API using Go stdlib only.
// PromptPay charges use a two-step flow: POST /sources -> POST /charges.
type OmiseClient struct {
	secretKey     string
	webhookSecret string
	baseURL       string
	client        *http.Client
}

func NewOmiseClient(secretKey, webhookSecret string) *OmiseClient {
	return &OmiseClient{
		secretKey:     strings.TrimSpace(secretKey),
		webhookSecret: strings.TrimSpace(webhookSecret),
		baseURL:       defaultOmiseBaseURL,
		client:        &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *OmiseClient) SetBaseURL(baseURL string) {
	if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
		c.baseURL = trimmed
	}
}

func (c *OmiseClient) HasWebhookSecret() bool {
	return c != nil && c.webhookSecret != ""
}

func (c *OmiseClient) CreatePromptPayCharge(
	ctx context.Context,
	amount domain.Satang,
	metadata map[string]string,
	idempotencyKey string,
) (PromptPayCharge, error) {
	if c == nil || c.secretKey == "" {
		return PromptPayCharge{}, ErrNotConfigured
	}
	sourcePayload := map[string]any{
		"type":     "promptpay",
		"amount":   int64(amount),
		"currency": "THB",
	}
	var sourceResp struct {
		ID string `json:"id"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/sources", sourcePayload, "", &sourceResp); err != nil {
		return PromptPayCharge{}, err
	}
	if strings.TrimSpace(sourceResp.ID) == "" {
		return PromptPayCharge{}, fmt.Errorf("%w: empty source id", ErrProviderError)
	}

	chargePayload := map[string]any{
		"amount":   int64(amount),
		"currency": "THB",
		"source":   sourceResp.ID,
	}
	if len(metadata) > 0 {
		chargePayload["metadata"] = metadata
	}
	var chargeResp omiseChargeResponse
	if err := c.doJSON(ctx, http.MethodPost, "/charges", chargePayload, idempotencyKey, &chargeResp); err != nil {
		return PromptPayCharge{}, err
	}
	return normalizeCharge(chargeResp, sourceResp.ID), nil
}

func (c *OmiseClient) GetCharge(ctx context.Context, chargeID string) (PromptPayCharge, error) {
	if c == nil || c.secretKey == "" {
		return PromptPayCharge{}, ErrNotConfigured
	}
	id := strings.TrimSpace(chargeID)
	if id == "" {
		return PromptPayCharge{}, fmt.Errorf("%w: empty charge id", ErrProviderError)
	}
	var chargeResp omiseChargeResponse
	if err := c.doJSON(ctx, http.MethodGet, "/charges/"+url.PathEscape(id), nil, "", &chargeResp); err != nil {
		return PromptPayCharge{}, err
	}
	return normalizeCharge(chargeResp, chargeResp.Source.ID), nil
}

// VerifyWebhookSignature validates Omise HMAC-SHA256 webhook signatures in
// constant time. Supports optional Omise-Signature-Timestamp prefix and
// comma-separated signatures for key rotation.
func (c *OmiseClient) VerifyWebhookSignature(signatureHeader, timestampHeader string, payload []byte) bool {
	if c == nil || c.webhookSecret == "" {
		return false
	}
	sigHeader := strings.TrimSpace(signatureHeader)
	if sigHeader == "" {
		return false
	}
	var signed []byte
	if ts := strings.TrimSpace(timestampHeader); ts != "" {
		signed = make([]byte, 0, len(ts)+1+len(payload))
		signed = append(signed, ts...)
		signed = append(signed, '.')
		signed = append(signed, payload...)
	} else {
		signed = payload
	}
	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	_, _ = mac.Write(signed)
	expectedHex := strings.ToLower(hex.EncodeToString(mac.Sum(nil)))
	expectedBytes := []byte(expectedHex)

	for _, part := range strings.Split(sigHeader, ",") {
		cand := strings.TrimSpace(part)
		if cand == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(cand), "v1=") {
			cand = cand[3:]
		}
		candBytes := []byte(strings.ToLower(cand))
		if hmac.Equal(candBytes, expectedBytes) {
			return true
		}
	}
	return false
}

type omiseChargeResponse struct {
	ID        string `json:"id"`
	Amount    int64  `json:"amount"`
	Currency  string `json:"currency"`
	Status    string `json:"status"`
	Paid      bool   `json:"paid"`
	ExpiresAt string `json:"expires_at"`
	Source    struct {
		ID            string `json:"id"`
		ScannableCode struct {
			Image struct {
				DownloadURI string `json:"download_uri"`
			} `json:"image"`
		} `json:"scannable_code"`
	} `json:"source"`
	Message string `json:"message"`
}

func normalizeCharge(resp omiseChargeResponse, fallbackSourceID string) PromptPayCharge {
	srcID := resp.Source.ID
	if srcID == "" {
		srcID = fallbackSourceID
	}
	var expiresAt *time.Time
	if strings.TrimSpace(resp.ExpiresAt) != "" {
		if t, err := time.Parse(time.RFC3339, resp.ExpiresAt); err == nil {
			utc := t.UTC()
			expiresAt = &utc
		}
	}
	return PromptPayCharge{
		ChargeID:   resp.ID,
		SourceID:   srcID,
		Amount:     domain.Satang(resp.Amount),
		Currency:   resp.Currency,
		Status:     strings.ToLower(strings.TrimSpace(resp.Status)),
		Paid:       resp.Paid,
		QRImageURL: resp.Source.ScannableCode.Image.DownloadURI,
		ExpiresAt:  expiresAt,
	}
}

func (c *OmiseClient) doJSON(
	ctx context.Context,
	method, path string,
	payload any,
	idempotencyKey string,
	out any,
) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	fullURL := c.baseURL + path
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.secretKey, "")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key := strings.TrimSpace(idempotencyKey); key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	startedAt := time.Now()
	resp, callErr := c.client.Do(req)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:       "payment.OmiseClient.doJSON",
			Msg:          "Call Omise API",
			Target:       "omise",
			Method:       method,
			URL:          fullURL,
			ElapsedMs:    elapsedMs,
			Phase:        "await_headers",
			ErrorKind:    "request_error",
			RedactOutput: true,
			Err:          callErr,
		})
		return fmt.Errorf("%w: %v", ErrProviderError, callErr)
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:       "payment.OmiseClient.doJSON",
			Msg:          "Read Omise API response",
			Target:       "omise",
			Method:       method,
			URL:          fullURL,
			Status:       resp.StatusCode,
			ElapsedMs:    elapsedMs,
			Phase:        "json_read",
			ErrorKind:    "stream_error",
			RedactOutput: true,
			Err:          err,
		})
		return fmt.Errorf("%w: %v", ErrProviderError, err)
	}
	errorKind := ""
	if resp.StatusCode >= 400 {
		errorKind = "http_error"
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:       "payment.OmiseClient.doJSON",
		Msg:          "Call Omise API",
		Target:       "omise",
		Method:       method,
		URL:          fullURL,
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
		RespBytes:    len(rawResp),
		Phase:        "done",
		ErrorKind:    errorKind,
		RedactOutput: true,
	})
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errBody struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rawResp, &errBody)
		msg := strings.TrimSpace(errBody.Message)
		if msg == "" {
			msg = fmt.Sprintf("http %d", resp.StatusCode)
		}
		return fmt.Errorf("%w: %s", ErrProviderError, msg)
	}
	if out != nil {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("%w: decode response: %v", ErrProviderError, err)
		}
	}
	return nil
}
