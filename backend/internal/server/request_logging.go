package server

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
)

const maxLoggedBodyBytes = 64 << 10

var requestIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func (w *loggingResponseWriter) WriteHeader(statusCode int) {
	if w.statusCode != 0 {
		return
	}
	w.statusCode = statusCode
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *loggingResponseWriter) Write(p []byte) (int, error) {
	if w.statusCode == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.body.Len() < maxLoggedBodyBytes {
		remaining := maxLoggedBodyBytes - w.body.Len()
		if remaining > len(p) {
			remaining = len(p)
		}
		_, _ = w.body.Write(p[:remaining])
	}
	return w.ResponseWriter.Write(p)
}

func requestLoggingMiddleware(next http.Handler, base *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := validRequestID(r.Header.Get("X-Request-ID"))
		w.Header().Set("X-Request-ID", requestID)

		requestBody := readRequestBody(r)
		ctx := logger.WithRequest(r.Context(), requestID, base)
		r = r.WithContext(ctx)

		recorder := &loggingResponseWriter{ResponseWriter: w}
		next.ServeHTTP(recorder, r)

		statusCode := recorder.statusCode
		if statusCode == 0 {
			statusCode = http.StatusOK
		}
		// Skip successful CORS preflight responses: they carry no useful
		// signal and would double every browser request in the log.
		if r.Method == http.MethodOptions && statusCode < http.StatusBadRequest {
			return
		}

		attrs := []any{
			"requestID", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", statusCode,
			"user_id", r.Header.Get("X-User-ID"),
		}
		if len(requestBody) > 0 {
			attrs = append(attrs, "input", loggedJSON(requestBody))
		}
		if recorder.body.Len() > 0 {
			attrs = append(attrs, "output", loggedJSON(recorder.body.Bytes()))
		}
		errMsg := logger.RecordedError(ctx)
		level := slog.LevelInfo
		if statusCode >= http.StatusInternalServerError || errMsg != "" {
			level = slog.LevelError
		}
		if errMsg != "" {
			attrs = append(attrs, "error", errMsg)
		}
		info := routeLogInfoFor(r.Method, r.URL.Path)
		attrs = append(attrs, "source", info.source)
		base.Log(ctx, level, info.msg, attrs...)
	})
}

// routeLogInfo pairs the log message with the emitting code location.
type routeLogInfo struct {
	msg    string
	source string
}

// routeSource returns the handler code location for a route, following the
// registration table in server.go.
func routeSource(method, path string) string {
	switch {
	case method == http.MethodGet && path == "/healthz":
		// healthz is an anonymous closure registered in routes().
		return "server.(*Server).routes"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt"):
		return "server.(*Server).handleGeneratePrompt"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt/refine"):
		return "server.(*Server).handleRefinePrompt"
	case method == http.MethodGet && strings.Contains(path, "/prompts/"):
		return "server.(*Server).handleGetPrompt"
	case method == http.MethodPatch && strings.Contains(path, "/prompt/components/"):
		return "server.(*Server).handleEditPromptComponent"
	case method == http.MethodGet && strings.HasSuffix(path, "/prompt/components"):
		return "server.(*Server).handleListPromptComponents"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt/qa-check"):
		return "server.(*Server).handlePromptQACheck"
	case method == http.MethodGet && path == "/v1/wallet":
		return "server.(*Server).handleGetWallet"
	case method == http.MethodGet && path == "/v1/wallet/transactions":
		return "server.(*Server).handleWalletTransactions"
	case method == http.MethodPost && path == "/v1/wallet/topups":
		return "server.(*Server).handleTopup"
	case method == http.MethodPost && strings.HasSuffix(path, "/generation-runs"):
		return "server.(*Server).handleCreateGenerationRun"
	case method == http.MethodGet && strings.HasSuffix(path, "/generation-runs"):
		return "server.(*Server).handleListProjectRuns"
	case method == http.MethodGet && strings.Contains(path, "/estimate"):
		return "server.(*Server).handleEstimate"
	case method == http.MethodGet && strings.HasPrefix(path, "/v1/generation-runs/"):
		return "server.(*Server).handleGetRun"
	case method == http.MethodPost && strings.HasSuffix(path, "/sync"):
		return "server.(*Server).handleSyncRun"
	case method == http.MethodPost && strings.Contains(path, "/retry"):
		return "server.(*Server).handleRetryScene"
	case method == http.MethodPost && path == "/v1/uploads/image":
		return "server.(*Server).handleCreateImageUploadURL"
	case method == http.MethodPost && path == "/v1/projects":
		return "server.(*Server).handleCreateProject"
	case method == http.MethodGet && path == "/v1/projects":
		return "server.(*Server).handleListProjects"
	case method == http.MethodGet && matchProjectID(path):
		return "server.(*Server).handleGetProject"
	case method == http.MethodPatch && matchProjectID(path):
		return "server.(*Server).handleUpdateProject"
	case method == http.MethodGet && path == "/v1/characters":
		return "server.(*Server).handleListCharacters"
	case method == http.MethodPost && path == "/v1/characters":
		return "server.(*Server).handleCreateCharacter"
	case method == http.MethodGet && matchCharacterID(path):
		return "server.(*Server).handleGetCharacter"
	case method == http.MethodPatch && matchCharacterID(path):
		return "server.(*Server).handleRenameCharacter"
	case method == http.MethodDelete && matchCharacterID(path):
		return "server.(*Server).handleDeleteCharacter"
	default:
		return "server.requestLoggingMiddleware"
	}
}

// routeLogInfoFor returns the log message and source for a request.
func routeLogInfoFor(method, path string) routeLogInfo {
	return routeLogInfo{
		msg:    describeRoute(method, path),
		source: routeSource(method, path),
	}
}

// describeRoute returns a human-readable description of the request action.
func describeRoute(method, path string) string {
	switch {
	case method == http.MethodGet && path == "/v1/wallet":
		return "Read wallet balance"
	case method == http.MethodGet && path == "/v1/wallet/transactions":
		return "List wallet transactions"
	case method == http.MethodPost && path == "/v1/wallet/topups":
		return "Top up wallet"
	case method == http.MethodPost && path == "/v1/projects":
		return "Create project"
	case method == http.MethodGet && path == "/v1/projects":
		return "List projects"
	case method == http.MethodGet && matchProjectID(path):
		return "Get project"
	case method == http.MethodPatch && matchProjectID(path):
		return "Update project"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt"):
		return "Generate video prompt"
	case method == http.MethodGet && strings.Contains(path, "/prompts/"):
		return "Get video prompt"
	case method == http.MethodPatch && strings.Contains(path, "/prompt/components/"):
		return "Edit prompt component"
	case method == http.MethodGet && strings.HasSuffix(path, "/prompt/components"):
		return "List prompt components"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt/refine"):
		return "Refine video prompt"
	case method == http.MethodPost && strings.HasSuffix(path, "/prompt/qa-check"):
		return "Run prompt QA check"
	case method == http.MethodGet && strings.Contains(path, "/estimate"):
		return "Estimate video cost"
	case method == http.MethodPost && strings.HasSuffix(path, "/generation-runs"):
		return "Create generation run"
	case method == http.MethodGet && strings.HasSuffix(path, "/generation-runs"):
		return "List project generation runs"
	case method == http.MethodGet && strings.Contains(path, "/generation-runs/"):
		return "Get generation run"
	case method == http.MethodPost && strings.HasSuffix(path, "/sync"):
		return "Sync generation run"
	case method == http.MethodPost && strings.Contains(path, "/retry"):
		return "Retry failed scene"
	case method == http.MethodGet && path == "/v1/characters":
		return "List characters"
	case method == http.MethodPost && path == "/v1/characters":
		return "Create character"
	case method == http.MethodPatch && matchCharacterID(path):
		return "Rename character"
	case method == http.MethodDelete && matchCharacterID(path):
		return "Delete character"
	case method == http.MethodPost && path == "/v1/uploads/image":
		return "Create image upload URL"
	default:
		return method + " " + path
	}
}

func matchProjectID(path string) bool {
	return len(path) > len("/v1/projects/") && strings.HasPrefix(path, "/v1/projects/") &&
		!strings.Contains(strings.TrimPrefix(path, "/v1/projects/"), "/")
}

func matchCharacterID(path string) bool {
	return len(path) > len("/v1/characters/") && strings.HasPrefix(path, "/v1/characters/")
}

func readRequestBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, maxLoggedBodyBytes+1))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
	if len(body) > maxLoggedBodyBytes {
		return body[:maxLoggedBodyBytes]
	}
	return body
}

func loggedJSON(body []byte) any {
	if len(body) == 0 {
		return nil
	}
	if json.Valid(body) {
		return json.RawMessage(body)
	}
	return string(body)
}

func validRequestID(raw string) string {
	id := strings.ToLower(strings.TrimSpace(raw))
	if requestIDPattern.MatchString(id) {
		return id
	}
	return newRequestID()
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
