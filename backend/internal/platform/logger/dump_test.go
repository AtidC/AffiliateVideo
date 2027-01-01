package logger

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDumpDisabledByDefault(t *testing.T) {
	SetDumpDir("")
	if DumpEnabled() {
		t.Fatal("expected dump disabled by default")
	}
	path, err := WriteDump("req-1", "llm", []byte(`{"a":1}`), []byte(`{"b":2}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if path != "" {
		t.Fatalf("expected empty dump path when disabled, got %q", path)
	}
}

func TestDumpWritesFilesWith0600AndLogsPath(t *testing.T) {
	dir := t.TempDir()
	SetDumpDir(dir)
	defer SetDumpDir("")

	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-abc-123", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Source:    "llm.(*OpenAICompatClient).GenerateVideoPromptPlan",
		Msg:       "Generate creative plan with LLM",
		Target:    "llm",
		Method:    "POST",
		URL:       "https://llm.test/chat/completions",
		Status:    200,
		ElapsedMs: 120,
		Input:     []byte(`{"model":"m1"}`),
		Output:    []byte(`{"ok":true}`),
	})

	var entry map[string]any
	if err := parseLastLine(buf.String(), &entry); err != nil {
		t.Fatal(err)
	}
	dumpPath, ok := entry["dump_path"].(string)
	if !ok || dumpPath == "" {
		t.Fatalf("expected dump_path in log entry, got %+v", entry)
	}
	if _, hasIn := entry["input"]; hasIn {
		t.Fatalf("raw input must never appear in JSONL even when dump enabled")
	}
	if _, hasOut := entry["output"]; hasOut {
		t.Fatalf("raw output must never appear in JSONL even when dump enabled")
	}

	reqFile := dumpPath + "-req.bin"
	respFile := dumpPath + "-resp.bin"
	reqInfo, err := os.Stat(reqFile)
	if err != nil {
		t.Fatalf("stat req dump: %v", err)
	}
	if perm := reqInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("req dump perm = %o, want 0600", perm)
	}
	respInfo, err := os.Stat(respFile)
	if err != nil {
		t.Fatalf("stat resp dump: %v", err)
	}
	if perm := respInfo.Mode().Perm(); perm != 0o600 {
		t.Fatalf("resp dump perm = %o, want 0600", perm)
	}
	reqBytes, _ := os.ReadFile(reqFile)
	respBytes, _ := os.ReadFile(respFile)
	if string(reqBytes) != `{"model":"m1"}` || string(respBytes) != `{"ok":true}` {
		t.Fatalf("unexpected dump contents: req=%q resp=%q", reqBytes, respBytes)
	}
}

func TestDumpSanitizesPathTraversal(t *testing.T) {
	dir := t.TempDir()
	SetDumpDir(dir)
	defer SetDumpDir("")

	basePath, err := WriteDump("../../etc/passwd", "../secret/target", []byte("req"), []byte("resp"))
	if err != nil {
		t.Fatalf("WriteDump error: %v", err)
	}
	rel, err := filepath.Rel(dir, basePath)
	if err != nil || strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)) {
		t.Fatalf("dump escaped dir: base=%q rel=%q err=%v", basePath, rel, err)
	}
	if strings.Contains(basePath, "..") {
		t.Fatalf("expected sanitized filename without ..: %q", basePath)
	}
}

func TestDumpSkippedWhenRedactOutputTrue(t *testing.T) {
	dir := t.TempDir()
	SetDumpDir(dir)
	defer SetDumpDir("")

	var buf bytes.Buffer
	ctx := WithRequest(context.Background(), "req-secret", newTestLogger(&buf))
	LogIO(ctx, IOEvent{
		Target:       "worker_config",
		Method:       "GET",
		URL:          "https://worker.test/provider-config",
		Status:       200,
		ElapsedMs:    5,
		Input:        []byte(`{"secret":"should-not-dump"}`),
		Output:       []byte(`{"apiKey":"sk-secret"}`),
		RedactOutput: true,
	})

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero dump files for redacted event, got %d", len(entries))
	}
	if strings.Contains(buf.String(), "sk-secret") || strings.Contains(buf.String(), "should-not-dump") {
		t.Fatal("secret leaked into JSONL log")
	}
}
