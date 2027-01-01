// Package statestore provides D1-backed implementations of the wallet and
// creative/generation stores via the Cloudflare Worker state API. The Go
// backend keeps the same invariants as the in-memory implementations while
// persisting state across restarts and instances.
package statestore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"

	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
)

var (
	ErrStateUnavailable  = errors.New("state store unavailable")
	ErrDuplicateKey      = errors.New("duplicate idempotency key")
	ErrInsufficientFunds = errors.New("insufficient funds")
)

// D1Ledger stores wallet state in D1 through the Worker state API.
type D1Ledger struct {
	BaseURL string // e.g. https://<worker>.workers.dev/state
	Token   string
	Client  *http.Client
}

func NewD1Ledger(baseURL, token string) *D1Ledger {
	return &D1Ledger{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		Client:  &http.Client{Timeout: 20 * time.Second},
	}
}

type stateError struct {
	Status  int
	Code    string
	Message string
}

func (e *stateError) Error() string { return fmt.Sprintf("state: %d %s: %s", e.Status, e.Code, e.Message) }

func (l *D1Ledger) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return http.DefaultClient
}

// ioMsg maps a Worker state API path to a short human-readable action.
func ioMsg(method, path string) string {
	switch {
	case strings.HasPrefix(path, "/wallet/"):
		switch strings.TrimPrefix(path, "/wallet/") {
		case "reserve":
			return "Reserve wallet balance"
		case "capture":
			return "Capture wallet charge"
		case "release":
			return "Release wallet reservation"
		default:
			return "Update wallet balance"
		}
	case strings.HasPrefix(path, "/wallet"):
		return "Read wallet balance"
	case strings.HasPrefix(path, "/transactions"):
		return "List wallet transactions"
	case strings.HasPrefix(path, "/project?"):
		return "Read project from state store"
	case path == "/project":
		return "Save project to state store"
	case strings.HasPrefix(path, "/projects"):
		return "List projects from state store"
	case strings.HasPrefix(path, "/character?"):
		return "Read character from state store"
	case path == "/character":
		return "Save character to state store"
	case strings.HasPrefix(path, "/pricing"):
		return "Read pricing rates from state store"
	case strings.HasPrefix(path, "/characters"):
		return "List characters from state store"
	case strings.HasPrefix(path, "/plan/approve"):
		return "Approve creative plan"
	case strings.HasPrefix(path, "/plan?"):
		return "Read creative plan from state store"
	case path == "/plan":
		return "Save creative plan to state store"
	case strings.HasPrefix(path, "/components"):
		return "Read creative components from state store"
	case strings.HasPrefix(path, "/component-history"):
		return "Read component history from state store"
	case strings.HasPrefix(path, "/runs"):
		return "List generation runs"
	case strings.HasPrefix(path, "/run/by-key"):
		return "Find generation run by key"
	case strings.HasPrefix(path, "/run?"):
		return "Read generation run from state store"
	case strings.HasPrefix(path, "/run/update"):
		return "Update generation run"
	case strings.HasPrefix(path, "/run"):
		return "Save generation run to state store"
	default:
		return "Call state store"
	}
}

func (l *D1Ledger) do(ctx context.Context, method, path string, body any) ([]byte, error) {
	var rd io.Reader
	var reqBytes []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reqBytes = b
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, l.BaseURL+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-State-Token", l.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	startedAt := time.Now()
	resp, callErr := l.client().Do(req)
	elapsedMs := time.Since(startedAt).Milliseconds()
	if callErr != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    "statestore.(*D1Ledger).do",
			Msg:       ioMsg(method, path),
			Target:    "worker_state",
			Method:    method,
			URL:       l.BaseURL + path,
			ElapsedMs: elapsedMs,
			ReqBytes:  len(reqBytes),
			Phase:     "await_headers",
			ErrorKind: "request_error",
			Input:     reqBytes,
			Err:       fmt.Errorf("%w: %v", ErrStateUnavailable, callErr),
		})
		return nil, fmt.Errorf("%w: %v", ErrStateUnavailable, callErr)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		logger.LogIO(ctx, logger.IOEvent{
			Source:    "statestore.(*D1Ledger).do",
			Msg:       ioMsg(method, path),
			Target:    "worker_state",
			Method:    method,
			URL:       l.BaseURL + path,
			Status:    resp.StatusCode,
			ElapsedMs: elapsedMs,
			ReqBytes:  len(reqBytes),
			Phase:     "json_read",
			ErrorKind: "stream_error",
			Input:     reqBytes,
			Err:       err,
		})
		return nil, err
	}
	// A 404 on GET /wallet is expected for users who have never topped up;
	// log it as INFO instead of ERROR.
	level := slog.LevelInfo
	errorKind := ""
	errorSnippet := ""
	if resp.StatusCode >= 400 {
		errorKind = "http_error"
		errorSnippet = string(raw)
		if !(method == http.MethodGet && resp.StatusCode == http.StatusNotFound) {
			level = slog.LevelError
		}
	}
	logger.LogIO(ctx, logger.IOEvent{
		Source:       "statestore.(*D1Ledger).do",
		Msg:          ioMsg(method, path),
		Target:       "worker_state",
		Method:       method,
		URL:          l.BaseURL + path,
		Status:       resp.StatusCode,
		ElapsedMs:    elapsedMs,
		ReqBytes:     len(reqBytes),
		RespBytes:    len(raw),
		Phase:        "done",
		ErrorKind:    errorKind,
		ErrorSnippet: errorSnippet,
		Input:        reqBytes,
		Output:       raw,
		Level:        &level,
	})
	if resp.StatusCode >= 400 {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		code, msg := "error", strings.TrimSpace(string(raw))
		if json.Unmarshal(raw, &e) == nil && e.Error.Code != "" {
			code, msg = e.Error.Code, e.Error.Message
		}
		return nil, &stateError{Status: resp.StatusCode, Code: code, Message: msg}
	}
	return raw, nil
}

type walletDTO struct {
	UserID    string `json:"userId"`
	Available int64  `json:"available"`
	Reserved  int64  `json:"reserved"`
	UpdatedAt string `json:"updatedAt"`
}

// Wallet reads the current wallet. A missing wallet reads as zero balances.
func (l *D1Ledger) Wallet(ctx context.Context, userID string) (domain.Wallet, error) {
	raw, err := l.do(ctx, http.MethodGet, "/wallet?userId="+userID, nil)
	if err != nil {
		var se *stateError
		if errors.As(err, &se) && se.Status == http.StatusNotFound {
			return domain.Wallet{UserID: userID}, nil
		}
		return domain.Wallet{}, err
	}
	var w walletDTO
	if err := json.Unmarshal(raw, &w); err != nil {
		return domain.Wallet{}, err
	}
	updated, _ := time.Parse(time.RFC3339, w.UpdatedAt)
	return domain.Wallet{
		UserID:    w.UserID,
		Available: domain.Satang(w.Available),
		Reserved:  domain.Satang(w.Reserved),
		UpdatedAt: updated,
	}, nil
}

// mutate posts a wallet mutation. The Worker applies the ledger insert and
// wallet update atomically and enforces the idempotency key.
func (l *D1Ledger) mutate(ctx context.Context, kind string, userID string, amount domain.Satang, ref, key, desc string, newAvail, newReserved domain.Satang) error {
	return l.mutateWithFields(ctx, kind, userID, amount, ref, key, desc, newAvail, newReserved, nil)
}

func (l *D1Ledger) mutateWithFields(ctx context.Context, kind string, userID string, amount domain.Satang, ref, key, desc string, newAvail, newReserved domain.Satang, extra map[string]any) error {
	body := map[string]any{
		"userId":      userID,
		"amount":      int64(amount),
		"ref":         ref,
		"key":         key,
		"description": desc,
		"wallet": map[string]int64{
			"available": int64(newAvail),
			"reserved":  int64(newReserved),
		},
	}
	for k, v := range extra {
		body[k] = v
	}
	_, err := l.do(ctx, http.MethodPost, "/wallet/"+kind, body)
	if err != nil {
		return translateStateErr(err)
	}
	return nil
}

func translateStateErr(err error) error {
	var se *stateError
	if errors.As(err, &se) {
		switch se.Code {
		case "duplicate_key":
			return ErrDuplicateKey
		case "insufficient_funds":
			return ErrInsufficientFunds
		case "invalid_amount":
			return domain.ErrInvalidAmount
		}
	}
	return err
}

// Topup credits the wallet. The Worker validates the minimum amount and
// applies the credit atomically.
func (l *D1Ledger) Topup(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount < domain.MinTopupSatang {
		return domain.ErrInvalidAmount
	}
	w, err := l.Wallet(ctx, userID)
	if err != nil {
		return err
	}
	return l.mutate(ctx, "topup", userID, amount, ref, key, "top-up", w.Available+amount, w.Reserved)
}

// Reserve moves funds from available to reserved.
func (l *D1Ledger) Reserve(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount <= 0 {
		return domain.ErrInvalidAmount
	}
	w, err := l.Wallet(ctx, userID)
	if err != nil {
		return err
	}
	if w.Available < amount {
		return ErrInsufficientFunds
	}
	return l.mutate(ctx, "reserve", userID, -amount, ref, key, "reserve for generation", w.Available-amount, w.Reserved+amount)
}

// Capture settles actual usage against the reservation and releases the rest.
func (l *D1Ledger) Capture(ctx context.Context, userID string, reserved, actual domain.Satang, ref, key string) (domain.Satang, error) {
	if actual < 0 || actual > reserved {
		return 0, domain.ErrInvalidAmount
	}
	w, err := l.Wallet(ctx, userID)
	if err != nil {
		return 0, err
	}
	if w.Reserved < reserved {
		return 0, ErrInsufficientFunds
	}
	released := reserved - actual
	extra := map[string]any{
		"reserved": int64(reserved),
		"actual":   int64(actual),
	}
	if err := l.mutateWithFields(ctx, "capture", userID, -actual, ref, key, "capture actual usage", w.Available+released, w.Reserved-reserved, extra); err != nil {
		return 0, err
	}
	return released, nil
}

// Release returns reserved funds to available.
func (l *D1Ledger) Release(ctx context.Context, userID string, amount domain.Satang, ref, key string) error {
	if amount <= 0 {
		return domain.ErrInvalidAmount
	}
	w, err := l.Wallet(ctx, userID)
	if err != nil {
		return err
	}
	if w.Reserved < amount {
		return ErrInsufficientFunds
	}
	return l.mutate(ctx, "release", userID, amount, ref, key, "release reservation", w.Available+amount, w.Reserved-amount)
}

type txDTO struct {
	ID             string `json:"id"`
	UserID         string `json:"userId"`
	Type           string `json:"type"`
	Amount         int64  `json:"amount"`
	ReferenceID    string `json:"referenceId"`
	IdempotencyKey string `json:"idempotencyKey"`
	Description    string `json:"description"`
	CreatedAt      string `json:"createdAt"`
}

// Entries lists the user's ledger transactions (newest first).
func (l *D1Ledger) Entries(ctx context.Context, userID string) ([]domain.WalletTransaction, error) {
	raw, err := l.do(ctx, http.MethodGet, "/transactions?userId="+userID, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Transactions []txDTO `json:"transactions"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	entries := make([]domain.WalletTransaction, 0, len(out.Transactions))
	for _, t := range out.Transactions {
		created, _ := time.Parse(time.RFC3339, t.CreatedAt)
		entries = append(entries, domain.WalletTransaction{
			ID:             t.ID,
			UserID:         t.UserID,
			Type:           domain.LedgerEntryType(t.Type),
			Amount:         domain.Satang(t.Amount),
			ReferenceID:    t.ReferenceID,
			IdempotencyKey: t.IdempotencyKey,
			Description:    t.Description,
			CreatedAt:      created,
		})
	}
	return entries, nil
}
