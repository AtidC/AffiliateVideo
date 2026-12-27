// Package logger provides request-scoped logging helpers: a context-carried
// logger + request ID, a mutable error slot for root-cause reporting, and a
// structured helper for outbound web service / I/O calls.
package logger

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
)

const maxIOBodyBytes = 8 << 10 // 8 KB

type ctxKey struct{}

type errorSlot struct {
	mu  sync.Mutex
	msg string
}

// WithRequest stores the request ID, the logger and a mutable error slot in
// the context so handlers and outbound adapters can correlate their logs.
func WithRequest(ctx context.Context, requestID string, l *slog.Logger) context.Context {
	if l == nil {
		l = slog.Default()
	}
	return context.WithValue(ctx, ctxKey{}, &ctxState{
		requestID: requestID,
		logger:    l,
		errors:    &errorSlot{},
	})
}

type ctxState struct {
	requestID string
	logger    *slog.Logger
	errors    *errorSlot
}

func state(ctx context.Context) *ctxState {
	if s, ok := ctx.Value(ctxKey{}).(*ctxState); ok {
		return s
	}
	return nil
}

// RequestID returns the request ID stored in the context (empty when absent).
func RequestID(ctx context.Context) string {
	if s := state(ctx); s != nil {
		return s.requestID
	}
	return ""
}

// FromContext returns the request-scoped logger, falling back to slog.Default.
func FromContext(ctx context.Context) *slog.Logger {
	if s := state(ctx); s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}

// RecordError stores the root-cause error message in the request's error slot
// so the HTTP summary line can report it without leaking it to the client.
func RecordError(ctx context.Context, err error) {
	if err == nil {
		return
	}
	s := state(ctx)
	if s == nil || s.errors == nil {
		return
	}
	s.errors.mu.Lock()
	defer s.errors.mu.Unlock()
	if s.errors.msg == "" {
		s.errors.msg = err.Error()
	}
}

// RecordedError returns the first recorded root-cause error message (empty
// when nothing was recorded).
func RecordedError(ctx context.Context) string {
	s := state(ctx)
	if s == nil || s.errors == nil {
		return ""
	}
	s.errors.mu.Lock()
	defer s.errors.mu.Unlock()
	return s.errors.msg
}

// IOEvent describes one outbound web service / I/O call.
type IOEvent struct {
	// Source identifies the emitting code location as
	// "package.(*Type).Function" (e.g. "statestore.(*D1Ledger).do").
	Source string
	// Msg is a short human-readable description of what the call does
	// (e.g. "Save project to state store"). Method, URL and target are
	// logged as separate fields, so they must not be repeated here.
	Msg          string
	Target       string
	Method       string
	URL          string
	Status       int
	ElapsedMs    int64
	Input        []byte
	Output       []byte
	RedactOutput bool
	Err          error
	// Level overrides the default level (ERROR when Err != nil, INFO
	// otherwise) for expected outcomes such as a 404 on GET /wallet. A nil
	// pointer means "unset"; slog.LevelInfo == 0 so a plain field cannot
	// distinguish an explicit INFO from an unset level.
	Level *slog.Level
}

// LogIO writes one structured line for an outbound call, identified by the
// `source` field (package/function) instead of a free-form event tag.
func LogIO(ctx context.Context, ev IOEvent) {
	l := FromContext(ctx)
	attrs := []any{}
	if ev.Source != "" {
		attrs = append(attrs, "source", ev.Source)
	}
	if id := RequestID(ctx); id != "" {
		attrs = append(attrs, "requestID", id)
	}
	attrs = append(attrs,
		"target", ev.Target,
		"method", ev.Method,
		"url", ev.URL,
		"elapsed_ms", ev.ElapsedMs,
	)
	if ev.Status > 0 {
		attrs = append(attrs, "status", ev.Status)
	}
	if len(ev.Input) > 0 {
		attrs = append(attrs, "input", loggedBody(ev.Input))
	}
	if ev.RedactOutput {
		attrs = append(attrs, "output", "[redacted]")
	} else if len(ev.Output) > 0 {
		attrs = append(attrs, "output", loggedBody(ev.Output))
	}
	level := slog.LevelInfo
	if ev.Level != nil {
		level = *ev.Level
	}
	msg := ev.Msg
	if msg == "" {
		msg = "Outbound service call"
	}
	if ev.Err != nil {
		attrs = append(attrs, "error", ev.Err.Error())
		// Default to ERROR for failures unless the caller explicitly marked
		// the outcome as expected (e.g. a 404 on GET /wallet).
		if ev.Level == nil {
			level = slog.LevelError
		}
	}
	l.Log(ctx, level, msg, attrs...)
}

// loggedBody truncates to 8 KB and parses valid JSON into json.RawMessage so
// the log line stays structured instead of escaping the payload as a string.
func loggedBody(body []byte) any {
	if len(body) == 0 {
		return nil
	}
	truncated := body
	if len(body) > maxIOBodyBytes {
		truncated = body[:maxIOBodyBytes]
	}
	if json.Valid(truncated) {
		return json.RawMessage(truncated)
	}
	return string(truncated)
}
