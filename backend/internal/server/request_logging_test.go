package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLoggingMiddleware(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]any
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}), logger)

	requestID := "123e4567-e89b-42d3-a456-426614174000"
	req := httptest.NewRequest(http.MethodPost, "/v1/test", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("X-Request-ID", requestID)
	req.Header.Set("X-User-ID", "demo-user")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("X-Request-ID"); got != requestID {
		t.Fatalf("requestID header = %q", got)
	}

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatalf("log JSON: %v; output=%s", err, logs.String())
	}
	if entry["event"] != "http.request.completed" ||
		entry["requestID"] != requestID ||
		entry["method"] != http.MethodPost ||
		entry["path"] != "/v1/test" ||
		entry["status"] != float64(http.StatusCreated) {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["input"].(map[string]any)["name"] != "x" {
		t.Fatalf("input = %+v", entry["input"])
	}
	if entry["output"].(map[string]any)["ok"] != true {
		t.Fatalf("output = %+v", entry["output"])
	}
	if _, ok := entry["elapsed_ms"].(float64); !ok {
		t.Fatalf("elapsed_ms = %+v", entry["elapsed_ms"])
	}

	var startEntry map[string]any
	startLine := lines[0]
	if err := json.Unmarshal([]byte(startLine), &startEntry); err != nil {
		t.Fatalf("start log JSON: %v", err)
	}
	if startEntry["event"] != "http.request.started" ||
		startEntry["requestID"] != requestID ||
		startEntry["method"] != http.MethodPost ||
		startEntry["path"] != "/v1/test" {
		t.Fatalf("start entry = %+v", startEntry)
	}
}

func TestRequestLoggingMiddlewareGeneratesRequestID(t *testing.T) {
	var logs bytes.Buffer
	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), slog.New(slog.NewJSONHandler(&logs, nil)))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	requestID := rec.Header().Get("X-Request-ID")
	if !requestIDPattern.MatchString(requestID) {
		t.Fatalf("requestID = %q", requestID)
	}
	var entry map[string]any
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["requestID"] != requestID {
		t.Fatalf("log requestID = %+v", entry["requestID"])
	}
}
