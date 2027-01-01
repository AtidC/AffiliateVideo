package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"unicode/utf8"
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
	SetDumpDir("")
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
		Phase:     "done",
		Input:     []byte(`{"id":"p1"}`),
		Output:    []byte(`{"ok":true}`),
		Meta:      map[string]any{"reused_conn": true},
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
	if entry["elapsed_ms"] != float64(42) || entry["phase"] != "done" {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["req_bytes"] != float64(len(`{"id":"p1"}`)) || entry["resp_bytes"] != float64(len(`{"ok":true}`)) {
		t.Fatalf("bytes = req:%v resp:%v", entry["req_bytes"], entry["resp_bytes"])
	}
	if _, ok := entry["input"]; ok {
		t.Fatalf("raw input must not be emitted: %+v", entry)
	}
	if _, ok := entry["output"]; ok {
		t.Fatalf("raw output must not be emitted: %+v", entry)
	}
	meta, ok := entry["meta"].(map[string]any)
	if !ok || meta["reused_conn"] != true {
		t.Fatalf("meta = %+v", entry["meta"])
	}
	if entry["msg"] != "Save project to state store" {
		t.Fatalf("msg = %q", entry["msg"])
	}
	if _, ok := entry["event"]; ok {
		t.Fatalf("event field must be gone: %+v", entry)
	}
}

func TestLogIORedactsOutput(t *testing.T) {
	SetDumpDir("")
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

func TestLogIOOmitsLargeRawBodiesAndPreservesUTF8Snippet(t *testing.T) {
	SetDumpDir("")
	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-1", newTestLogger(&buf))
	bigThai := `{"data":"` + strings.Repeat("ทดสอบภาษาไทยยาวมาก", 1200) + `"}`
	snippet := strings.Repeat("ข้อผิดพลาดภาษาไทย-", 80)
	LogIO(ctx, IOEvent{
		Target:       "llm",
		Method:       "POST",
		URL:          "https://llm.test/chat/completions",
		Status:       500,
		ElapsedMs:    10,
		ErrorKind:    "http_error",
		ErrorSnippet: snippet,
		Input:        []byte(bigThai),
		Output:       []byte(bigThai),
	})
	line := strings.TrimSpace(buf.String())
	if !json.Valid([]byte(line)) {
		t.Fatalf("log line is invalid JSON: %s", line)
	}
	var entry map[string]any
	if err := parseLastLine(line, &entry); err != nil {
		t.Fatal(err)
	}
	if _, ok := entry["input"]; ok {
		t.Fatalf("raw input must be omitted")
	}
	if _, ok := entry["output"]; ok {
		t.Fatalf("raw output must be omitted")
	}
	if entry["req_bytes"] != float64(len(bigThai)) || entry["resp_bytes"] != float64(len(bigThai)) {
		t.Fatalf("req_bytes=%v resp_bytes=%v, want %d", entry["req_bytes"], entry["resp_bytes"], len(bigThai))
	}
	gotSnippet, ok := entry["error_snippet"].(string)
	if !ok || gotSnippet == "" {
		t.Fatalf("error_snippet = %+v", entry["error_snippet"])
	}
	if len(gotSnippet) > MaxErrorSnippetBytes {
		t.Fatalf("error_snippet len = %d, want <= %d", len(gotSnippet), MaxErrorSnippetBytes)
	}
	if !utf8.ValidString(gotSnippet) {
		t.Fatalf("error_snippet is not valid UTF-8: %q", gotSnippet)
	}
}

func TestTruncateUTF8MultiByteBoundary(t *testing.T) {
	thai := "กขคงจฉชซ" // each Thai rune is 3 bytes
	for limit := 0; limit <= len(thai)+3; limit++ {
		got := TruncateUTF8(thai, limit)
		if !utf8.ValidString(got) {
			t.Fatalf("limit=%d produced invalid UTF-8: %q", limit, got)
		}
		if len(got) > limit {
			t.Fatalf("limit=%d produced len=%d > limit", limit, len(got))
		}
		if limit >= 3 && limit < len(thai) && len(got)%3 != 0 {
			t.Fatalf("limit=%d cut mid-rune: len=%d got=%q", limit, len(got), got)
		}
	}
	invalid := "abc\xff\xfeกข"
	if got := TruncateUTF8(invalid, 100); !utf8.ValidString(got) {
		t.Fatalf("expected invalid bytes stripped, got %q", got)
	}
}

func TestLogIOErrorLevel(t *testing.T) {
	SetDumpDir("")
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
		ErrorKind: "http_error",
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
	if entry["error_kind"] != "http_error" {
		t.Fatalf("error_kind = %+v", entry["error_kind"])
	}
}

func TestLogIOExpected404StaysInfo(t *testing.T) {
	SetDumpDir("")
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
