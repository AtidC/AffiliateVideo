package logger

import (
	"encoding/json"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, nil))
}

func TestWithRequestAndRequestID(t *testing.T) {
	ctx := WithRequest(context.Background(), "req-1", nil)
	if got := RequestID(ctx); got != "req-1" {
		t.Fatalf("RequestID = %q, want req-1", got)
	}
	if got := RequestID(context.Background()); got != "" {
		t.Fatalf("RequestID without ctx = %q, want empty", got)
	}
}

func TestFromContextFallsBackToDefault(t *testing.T) {
	if FromContext(context.Background()) != slog.Default() {
		t.Fatal("expected slog.Default fallback")
	}
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	if FromContext(ctx) == slog.Default() {
		t.Fatal("expected the request-scoped logger")
	}
}

func TestRecordErrorAndRecordedError(t *testing.T) {
	ctx := WithRequest(context.Background(), "req-1", nil)
	if got := RecordedError(ctx); got != "" {
		t.Fatalf("RecordedError = %q, want empty", got)
	}
	RecordError(ctx, errors.New("state: 404 not_found: no such table: projects"))
	if got := RecordedError(ctx); !strings.Contains(got, "no such table: projects") {
		t.Fatalf("RecordedError = %q", got)
	}
	// The first recorded error wins.
	RecordError(ctx, errors.New("second error"))
	if got := RecordedError(ctx); strings.Contains(got, "second error") {
		t.Fatalf("RecordedError = %q, want the first error", got)
	}
	// Recording without a request context must not panic.
	RecordError(context.Background(), errors.New("ignored"))
	if got := RecordedError(context.Background()); got != "" {
		t.Fatalf("RecordedError without ctx = %q", got)
	}
	// Recording a nil error must be a no-op.
	RecordError(ctx, nil)
}

func TestLogIOBasicFields(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Source:    "statestore.(*D1Ledger).do",
		Msg:       "Save project to state store",
		Target:    "worker_state",
		Method:    "POST",
		URL:       "https://worker.test/state/project",
		Status:    201,
		ElapsedMs: 42,
		Input:     []byte(`{"id":"p1"}`),
		Output:    []byte(`{"ok":true}`),
	})
	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["source"] != "statestore.(*D1Ledger).do" || entry["requestID"] != "req-1" {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["target"] != "worker_state" || entry["method"] != "POST" || entry["status"] != float64(201) {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["elapsed_ms"] != float64(42) {
		t.Fatalf("elapsed_ms = %+v", entry["elapsed_ms"])
	}
	input, ok := entry["input"].(map[string]any)
	if !ok || input["id"] != "p1" {
		t.Fatalf("input = %+v", entry["input"])
	}
	output, ok := entry["output"].(map[string]any)
	if !ok || output["ok"] != true {
		t.Fatalf("output = %+v", entry["output"])
	}
	if entry["msg"] != "Save project to state store" {
		t.Fatalf("msg = %q", entry["msg"])
	}
	// The event field was replaced by source; it must not come back.
	if _, ok := entry["event"]; ok {
		t.Fatalf("event field must be gone: %+v", entry)
	}
}

func TestLogIORedactsOutput(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Target:       "worker_config",
		Method:       "GET",
		URL:          "https://worker.test/provider-config",
		Status:       200,
		ElapsedMs:    5,
		Output:       []byte(`{"llm":{"apiKey":"sk-secret"}}`),
		RedactOutput: true,
	})
	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["output"] != "[redacted]" {
		t.Fatalf("output = %+v, want [redacted]", entry["output"])
	}
	if strings.Contains(buf.String(), "sk-secret") {
		t.Fatal("secret leaked into the log")
	}
}

func TestLogIOTruncatesLargeBodies(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	big := `{"data":"` + strings.Repeat("x", 20_000) + `"}`
	LogIO(ctx, IOEvent{
		Target:    "llm",
		Method:    "POST",
		URL:       "https://llm.test/chat/completions",
		Status:    200,
		ElapsedMs: 10,
		Input:     []byte(big),
		Output:    []byte(big),
	})
	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	input, ok := entry["input"].(string)
	if !ok {
		t.Fatalf("input = %T", entry["input"])
	}
	if len(input) > 8192 {
		t.Fatalf("input length = %d, want <= 8192", len(input))
	}
}

func TestLogIOErrorLevel(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Source:    "video.(*HiggsfieldGenerator).Submit",
		Msg:       "Submit video generation to Higgsfield",
		Target:    "higgsfield",
		Method:    "POST",
		URL:       "https://hf.test/submit",
		Status:    500,
		ElapsedMs: 7,
		Err:       errors.New("http 500: provider exploded"),
	})
	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "ERROR" {
		t.Fatalf("level = %+v, want ERROR", entry["level"])
	}
	if entry["error"] != "http 500: provider exploded" {
		t.Fatalf("error = %+v", entry["error"])
	}
	if entry["source"] != "video.(*HiggsfieldGenerator).Submit" {
		t.Fatalf("source = %+v", entry["source"])
	}
}

func TestLogIOExpected404StaysInfo(t *testing.T) {
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Target:    "worker_state",
		Method:    "GET",
		URL:       "https://worker.test/state/wallet?userId=u1",
		Status:    404,
		ElapsedMs: 3,
		Err:       errors.New("state: 404 not_found: wallet not found"),
		Level:     levelPtr(slog.LevelInfo),
	})
	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "INFO" {
		t.Fatalf("level = %+v, want INFO", entry["level"])
	}
	if entry["status"] != float64(404) {
		t.Fatalf("status = %+v", entry["status"])
	}
}

func parseLastLine(raw string, entry *map[string]any) error {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) == 0 {
		return errors.New("no log lines")
	}
	return jsonUnmarshal([]byte(lines[len(lines)-1]), entry)
}

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

func levelPtr(l slog.Level) *slog.Level { return &l }
