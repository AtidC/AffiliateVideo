package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

func TestRequestLoggingMiddlewareOneLinePerRequest(t *testing.T) {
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
	if len(lines) != 1 {
		t.Fatalf("expected exactly 1 log line, got %d: %s", len(lines), logs.String())
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("log JSON: %v; output=%s", err, logs.String())
	}
	if entry["event"] != nil ||
		entry["requestID"] != requestID ||
		entry["method"] != http.MethodPost ||
		entry["path"] != "/v1/test" ||
		entry["status"] != float64(http.StatusCreated) {
		t.Fatalf("entry = %+v", entry)
	}
	if entry["source"] != "server.requestLoggingMiddleware" {
		t.Fatalf("source = %+v, want the middleware fallback for unregistered routes", entry["source"])
	}
	if entry["input"].(map[string]any)["name"] != "x" {
		t.Fatalf("input = %+v", entry["input"])
	}
	if entry["output"].(map[string]any)["ok"] != true {
		t.Fatalf("output = %+v", entry["output"])
	}
	// elapsed_ms belongs to io.call lines only.
	if _, ok := entry["elapsed_ms"]; ok {
		t.Fatalf("http.request must not carry elapsed_ms: %+v", entry)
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

func TestRequestLoggingSkipsOptionsPreflight(t *testing.T) {
	var logs bytes.Buffer
	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), slog.New(slog.NewJSONHandler(&logs, nil)))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodOptions, "/v1/wallet", nil))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.TrimSpace(logs.String()) != "" {
		t.Fatalf("OPTIONS preflight must not be logged: %s", logs.String())
	}
}

func TestRequestLoggingOmitsEmptyInputOutput(t *testing.T) {
	var logs bytes.Buffer
	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), slog.New(slog.NewJSONHandler(&logs, nil)))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/wallet", nil))

	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &entry); err != nil {
		t.Fatal(err)
	}
	if _, ok := entry["input"]; ok {
		t.Fatalf("input must be omitted when empty: %+v", entry)
	}
	if _, ok := entry["output"]; ok {
		t.Fatalf("output must be omitted when empty: %+v", entry)
	}
}

func TestRequestLoggingDescribesRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path, want string
	}{
		{http.MethodGet, "/v1/wallet", "Read wallet balance"},
		{http.MethodGet, "/v1/wallet/transactions", "List wallet transactions"},
		{http.MethodPost, "/v1/wallet/topups", "Top up wallet"},
		{http.MethodPost, "/v1/projects", "Create project"},
		{http.MethodGet, "/v1/projects", "List projects"},
		{http.MethodGet, "/v1/projects/p1", "Get project"},
		{http.MethodPatch, "/v1/projects/p1", "Update project"},
		{http.MethodPost, "/v1/projects/p1/prompt", "Generate video prompt"},
		{http.MethodGet, "/v1/projects/p1/prompts/latest", "Get video prompt"},
		{http.MethodPatch, "/v1/projects/p1/prompt/components/video_prompt", "Edit prompt component"},
		{http.MethodGet, "/v1/projects/p1/prompt/components", "List prompt components"},
		{http.MethodPost, "/v1/projects/p1/prompt/refine", "Refine video prompt"},
		{http.MethodPost, "/v1/projects/p1/prompt/qa-check", "Run prompt QA check"},
		{http.MethodGet, "/v1/projects/p1/estimate?durationSeconds=5", "Estimate video cost"},
		{http.MethodPost, "/v1/projects/p1/generation-runs", "Create generation run"},
		{http.MethodGet, "/v1/projects/p1/generation-runs", "List project generation runs"},
		{http.MethodGet, "/v1/generation-runs/run-1", "Get generation run"},
		{http.MethodPost, "/v1/generation-runs/run-1/sync", "Sync generation run"},
		{http.MethodPost, "/v1/generation-runs/run-1/scenes/scene-01/retry", "Retry failed scene"},
		{http.MethodGet, "/v1/characters", "List characters"},
		{http.MethodPost, "/v1/characters", "Create character"},
		{http.MethodPatch, "/v1/characters/char-1", "Rename character"},
		{http.MethodDelete, "/v1/characters/char-1", "Delete character"},
		{http.MethodPost, "/v1/uploads/image", "Create image upload URL"},
	} {
		var logs bytes.Buffer
		handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}), slog.New(slog.NewJSONHandler(&logs, nil)))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.path, nil))
		var entry map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &entry); err != nil {
			t.Fatalf("%s %s: %v", tc.method, tc.path, err)
		}
		if entry["msg"] != tc.want {
			t.Fatalf("%s %s: msg = %q, want %q", tc.method, tc.path, entry["msg"], tc.want)
		}
		// source must point at the registered handler, not the middleware
		// fallback.
		if entry["source"] == "server.requestLoggingMiddleware" {
			t.Fatalf("%s %s: source = %q, want the route handler", tc.method, tc.path, entry["source"])
		}
		if !strings.HasPrefix(entry["source"].(string), "server.(*Server).") {
			t.Fatalf("%s %s: source = %q, want a server.(*Server) handler", tc.method, tc.path, entry["source"])
		}
	}
}

func TestRequestLoggingSourcePerRoute(t *testing.T) {
	for _, tc := range []struct {
		method, path, want string
	}{
		{http.MethodGet, "/healthz", "server.(*Server).routes"},
		{http.MethodPost, "/v1/projects", "server.(*Server).handleCreateProject"},
		{http.MethodGet, "/v1/projects/p1", "server.(*Server).handleGetProject"},
		{http.MethodPatch, "/v1/projects/p1", "server.(*Server).handleUpdateProject"},
		{http.MethodPost, "/v1/projects/p1/prompt", "server.(*Server).handleGeneratePrompt"},
		{http.MethodGet, "/v1/projects/p1/prompts/0", "server.(*Server).handleGetPrompt"},
		{http.MethodPatch, "/v1/projects/p1/prompt/components/overview", "server.(*Server).handleEditPromptComponent"},
		{http.MethodGet, "/v1/projects/p1/prompt/components", "server.(*Server).handleListPromptComponents"},
		{http.MethodPost, "/v1/projects/p1/prompt/qa-check", "server.(*Server).handlePromptQACheck"},
		{http.MethodGet, "/v1/wallet", "server.(*Server).handleGetWallet"},
		{http.MethodGet, "/v1/wallet/transactions", "server.(*Server).handleWalletTransactions"},
		{http.MethodPost, "/v1/wallet/topups", "server.(*Server).handleTopup"},
		{http.MethodPost, "/v1/projects/p1/generation-runs", "server.(*Server).handleCreateGenerationRun"},
		{http.MethodGet, "/v1/projects/p1/generation-runs", "server.(*Server).handleListProjectRuns"},
		{http.MethodGet, "/v1/projects/p1/estimate", "server.(*Server).handleEstimate"},
		{http.MethodGet, "/v1/generation-runs/run-1", "server.(*Server).handleGetRun"},
		{http.MethodPost, "/v1/generation-runs/run-1/sync", "server.(*Server).handleSyncRun"},
		{http.MethodPost, "/v1/generation-runs/run-1/scenes/scene-01/retry", "server.(*Server).handleRetryScene"},
		{http.MethodPost, "/v1/uploads/image", "server.(*Server).handleCreateImageUploadURL"},
		{http.MethodGet, "/v1/projects", "server.(*Server).handleListProjects"},
		{http.MethodGet, "/v1/characters", "server.(*Server).handleListCharacters"},
		{http.MethodPost, "/v1/characters", "server.(*Server).handleCreateCharacter"},
		{http.MethodGet, "/v1/characters/char-1", "server.(*Server).handleGetCharacter"},
		{http.MethodPatch, "/v1/characters/char-1", "server.(*Server).handleRenameCharacter"},
		{http.MethodDelete, "/v1/characters/char-1", "server.(*Server).handleDeleteCharacter"},
	} {
		if got := routeSource(tc.method, tc.path); got != tc.want {
			t.Fatalf("%s %s: source = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestRequestLoggingRecordsRootCauseError(t *testing.T) {
	var logs bytes.Buffer
	handler := requestLoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.RecordError(r.Context(), errors.New("state: 404 not_found: no such table: projects"))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"internal_error","message":"internal error"}}`))
	}), slog.New(slog.NewJSONHandler(&logs, nil)))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/projects/p1", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	// The client response stays safe.
	if strings.Contains(rec.Body.String(), "no such table") {
		t.Fatalf("internal error leaked to the client: %s", rec.Body.String())
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logs.String())), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "ERROR" {
		t.Fatalf("level = %+v, want ERROR", entry["level"])
	}
	if entry["error"] != "state: 404 not_found: no such table: projects" {
		t.Fatalf("error = %+v, want the root cause", entry["error"])
	}
}
