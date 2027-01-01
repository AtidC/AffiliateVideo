// Package logger provides request-scoped logging helpers: a context-carried
// logger + request ID, a mutable error slot for root-cause reporting, and a
// structured compact helper for outbound web service / I/O calls.
package logger

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"unicode/utf8"
)

// MaxErrorSnippetBytes caps UTF-8-safe short error snippets emitted to JSONL.
const MaxErrorSnippetBytes = 512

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
// Input and Output are used strictly for byte sizing and optional opt-in raw
// payload dumps (LOG_DUMP_DIR); they are never emitted into the main JSONL log.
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
	ReqBytes     int
	RespBytes    int
	Phase        string
	ErrorKind    string
	ErrorSnippet string
	Meta         map[string]any
	// Input and Output are never written to the main JSONL log. They are used
	// only to compute req_bytes/resp_bytes (when unset) and to write opt-in
	// dump files when LOG_DUMP_DIR is enabled and RedactOutput is false.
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

// LogIO writes one compact structured JSONL line for an outbound call,
// identified by the `source` field (package/function). Raw request/response
// bodies are never emitted to the main log.
func LogIO(ctx context.Context, ev IOEvent) {
	l := FromContext(ctx)
	attrs := []any{}
	if ev.Source != "" {
		attrs = append(attrs, "source", ev.Source)
	}
	id := RequestID(ctx)
	if id != "" {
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
	reqBytes := ev.ReqBytes
	if reqBytes == 0 && len(ev.Input) > 0 {
		reqBytes = len(ev.Input)
	}
	if reqBytes > 0 {
		attrs = append(attrs, "req_bytes", reqBytes)
	}
	respBytes := ev.RespBytes
	if respBytes == 0 && len(ev.Output) > 0 {
		respBytes = len(ev.Output)
	}
	if respBytes > 0 {
		attrs = append(attrs, "resp_bytes", respBytes)
	}
	if ev.Phase != "" {
		attrs = append(attrs, "phase", ev.Phase)
	}
	if ev.ErrorKind != "" {
		attrs = append(attrs, "error_kind", ev.ErrorKind)
	}
	if ev.ErrorSnippet != "" {
		attrs = append(attrs, "error_snippet", TruncateUTF8(ev.ErrorSnippet, MaxErrorSnippetBytes))
	}
	if ev.RedactOutput {
		attrs = append(attrs, "output", "[redacted]")
	}
	if len(ev.Meta) > 0 {
		attrs = append(attrs, "meta", ev.Meta)
	}
	if DumpEnabled() && !ev.RedactOutput && (len(ev.Input) > 0 || len(ev.Output) > 0) {
		path, err := WriteDump(id, ev.Target, ev.Input, ev.Output)
		if err != nil {
			attrs = append(attrs, "dump_error", TruncateUTF8(err.Error(), 200))
		} else if path != "" {
			attrs = append(attrs, "dump_path", path)
		}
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

// TruncateUTF8 truncates s to at most maxBytes bytes on a valid UTF-8 rune
// boundary and ensures the returned string contains valid UTF-8.
func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}
	if len(s) > maxBytes {
		end := maxBytes
		for end > 0 && !utf8.RuneStart(s[end]) {
			end--
		}
		s = s[:end]
	}
	if !utf8.ValidString(s) {
		return strings.ToValidUTF8(s, "")
	}
	return s
}
