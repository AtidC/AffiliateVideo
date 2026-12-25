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
			"event", "http.request",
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
		base.Log(ctx, level, describeRoute(r.Method, r.URL.Path), attrs...)
	})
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
	case method == http.MethodPost && strings.HasSuffix(path, "/creative-preview"):
		return "Generate creative preview"
	case method == http.MethodPost && strings.HasSuffix(path, "/refine"):
		return "Refine creative prompt"
	case method == http.MethodPost && strings.HasSuffix(path, "/qa-check"):
		return "Run prompt QA check"
	case method == http.MethodGet && strings.Contains(path, "/estimate"):
		return "Estimate video cost"
	case method == http.MethodPost && strings.HasSuffix(path, "/confirm-and-generate"):
		return "Confirm and generate video"
	case method == http.MethodGet && strings.Contains(path, "/generation-runs/"):
		return "Get generation run"
	case method == http.MethodPost && strings.Contains(path, "/poll"):
		return "Poll generation run"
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
