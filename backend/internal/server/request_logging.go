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

const defaultMaxLoggedBodyBytes = 64 << 10

var requestIDPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`,
)

type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode   int
	maxBodyBytes int
	bytesWritten int
	body         bytes.Buffer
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
	w.bytesWritten += len(p)
	if w.maxBodyBytes > 0 && w.body.Len() < w.maxBodyBytes {
		remaining := w.maxBodyBytes - w.body.Len()
		if len(p) > remaining {
			_, _ = w.body.Write(p[:remaining])
		} else {
			_, _ = w.body.Write(p)
		}
	}
	return w.ResponseWriter.Write(p)
}

func requestLoggingMiddleware(next http.Handler, base *slog.Logger) http.Handler {
	return requestLoggingMiddlewareWithLimit(next, base, defaultMaxLoggedBodyBytes)
}

func requestLoggingMiddlewareWithLimit(next http.Handler, base *slog.Logger, maxBodyBytes int) http.Handler {
	if maxBodyBytes < 0 {
		maxBodyBytes = 0
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := validRequestID(r.Header.Get("X-Request-ID"))
		w.Header().Set("X-Request-ID", requestID)

		requestBody := readRequestBody(r, maxBodyBytes)
		reqBytes := len(requestBody)
		if r.ContentLength > int64(reqBytes) {
			reqBytes = int(r.ContentLength)
		}
		ctx := logger.WithRequest(r.Context(), requestID, base)
		r = r.WithContext(ctx)

		recorder := &loggingResponseWriter{
			ResponseWriter: w,
			maxBodyBytes:   maxBodyBytes,
		}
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
		if reqBytes > 0 {
			attrs = append(attrs, "req_bytes", reqBytes)
		}
		if recorder.bytesWritten > 0 {
			attrs = append(attrs, "resp_bytes", recorder.bytesWritten)
		}
		if maxBodyBytes > 0 {
			if meta := extractHTTPMeta(requestBody, recorder.body.Bytes()); len(meta) > 0 {
				attrs = append(attrs, "meta", meta)
			}
		}
		if logger.DumpEnabled() && !isSensitiveRoute(r.URL.Path) && (len(requestBody) > 0 || recorder.body.Len() > 0) {
			path, err := logger.WriteDump(requestID, "http_"+routeDumpTag(r.URL.Path), requestBody, recorder.body.Bytes())
			if err != nil {
				attrs = append(attrs, "dump_error", logger.TruncateUTF8(err.Error(), 200))
			} else if path != "" {
				attrs = append(attrs, "dump_path", path)
			}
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
	case method == http.MethodPost && path == "/v1/payments/promptpay":
		return "server.(*Server).handleCreatePromptPay"
	case method == http.MethodPost && strings.HasPrefix(path, "/v1/payments/") && strings.HasSuffix(path, "/simulate"):
		return "server.(*Server).handleSimulatePayment"
	case method == http.MethodGet && strings.HasPrefix(path, "/v1/payments/"):
		return "server.(*Server).handleGetPayment"
	case method == http.MethodPost && path == "/v1/webhooks/omise":
		return "server.(*Server).handleOmiseWebhook"
	case method == http.MethodPost && strings.HasSuffix(path, "/generation-runs"):
		return "server.(*Server).handleCreateGenerationRun"
	case method == http.MethodGet && strings.HasSuffix(path, "/generation-runs"):
		return "server.(*Server).handleListProjectRuns"
	case method == http.MethodGet && strings.Contains(path, "/estimate"):
		return "server.(*Server).handleEstimate"
	case method == http.MethodGet && strings.HasPrefix(path, "/v1/generation-runs/"):
		return "server.(*Server).handleGetRun"
	case method == http.MethodPatch && strings.HasPrefix(path, "/v1/generation-runs/"):
		return "server.(*Server).handleUpdateRunNote"
	case method == http.MethodPost && strings.HasSuffix(path, "/sync"):
		return "server.(*Server).handleSyncRun"
	case method == http.MethodPost && strings.Contains(path, "/retry"):
		return "server.(*Server).handleRetryScene"
	case method == http.MethodPost && path == "/v1/uploads/image":
		return "server.(*Server).handleCreateImageUploadURL"
	case method == http.MethodPost && path == "/v1/uploads/video":
		return "server.(*Server).handleCreateVideoUploadURL"
	case method == http.MethodPost && path == "/v1/uploads/audio":
		return "server.(*Server).handleCreateAudioUploadURL"
	case method == http.MethodPost && path == "/v1/editor/export":
		return "server.(*Server).handleExportEditorVideo"
	case method == http.MethodGet && path == "/v1/videos":
		return "server.(*Server).handleListVideos"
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
	case method == http.MethodPost && path == "/v1/payments/promptpay":
		return "Create PromptPay payment"
	case method == http.MethodPost && strings.HasPrefix(path, "/v1/payments/") && strings.HasSuffix(path, "/simulate"):
		return "Simulate mock payment"
	case method == http.MethodGet && strings.HasPrefix(path, "/v1/payments/"):
		return "Get payment status"
	case method == http.MethodPost && path == "/v1/webhooks/omise":
		return "Handle Omise webhook"
	case method == http.MethodGet && path == "/v1/videos":
		return "List videos"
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
	case method == http.MethodPatch && strings.Contains(path, "/generation-runs/"):
		return "Update generation run note"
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
	case method == http.MethodPost && path == "/v1/uploads/video":
		return "Create video upload URL"
	case method == http.MethodPost && path == "/v1/uploads/audio":
		return "Create audio upload URL"
	case method == http.MethodPost && path == "/v1/editor/export":
		return "Export edited video"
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

func readRequestBody(r *http.Request, maxBytes int) []byte {
	if r.Body == nil || maxBytes <= 0 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, int64(maxBytes)+1))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body))
	if len(body) > maxBytes {
		return body[:maxBytes]
	}
	return body
}

func isSensitiveRoute(path string) bool {
	return strings.HasPrefix(path, "/v1/webhooks/") || strings.HasPrefix(path, "/v1/payments/")
}

func routeDumpTag(path string) string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "root"
	}
	return strings.ReplaceAll(trimmed, "/", "_")
}

// extractHTTPMeta pulls only compact, non-sensitive debugging metadata from
// request/response JSON objects without dumping raw plans or prompts.
func extractHTTPMeta(reqBody, respBody []byte) map[string]any {
	meta := map[string]any{}

	var reqMap map[string]any
	if len(reqBody) > 0 && json.Unmarshal(reqBody, &reqMap) == nil {
		for _, key := range []string{
			"presetId", "archetype", "voiceMode", "durationSeconds",
			"format", "revision", "productImageEdits", "contentType",
			"resolution", "aspectRatio",
		} {
			if v, ok := reqMap[key]; ok && v != nil && v != "" {
				meta[key] = v
			}
		}
		if imgs, ok := reqMap["productImages"].([]any); ok {
			meta["product_image_count"] = len(imgs)
		} else if imgs, ok := reqMap["referenceImages"].([]any); ok {
			meta["product_image_count"] = len(imgs)
		}
		if charURL, ok := reqMap["characterImageUrl"].(string); ok && strings.TrimSpace(charURL) != "" {
			meta["has_character_image"] = true
		}
		if vids, ok := reqMap["videoReferences"].([]any); ok && len(vids) > 0 {
			meta["video_count"] = len(vids)
		}
	}

	var respMap map[string]any
	if len(respBody) > 0 && json.Unmarshal(respBody, &respMap) == nil {
		for _, key := range []string{"id", "projectId", "runId", "revision", "stage"} {
			if v, ok := respMap[key]; ok && v != nil && v != "" {
				meta[key] = v
			}
		}
		if st, ok := respMap["status"].(string); ok && st != "" {
			meta["plan_status"] = st
		}
		for _, pair := range []struct {
			src, dst string
		}{
			{"videos", "video_count"},
			{"drafts", "draft_count"},
			{"projects", "project_count"},
			{"characters", "character_count"},
			{"transactions", "transaction_count"},
		} {
			if arr, ok := respMap[pair.src].([]any); ok {
				meta[pair.dst] = len(arr)
			}
		}
		if errObj, ok := respMap["error"].(map[string]any); ok {
			if code, ok := errObj["code"].(string); ok && code != "" {
				meta["error_code"] = code
			}
			if msg, ok := errObj["message"].(string); ok && msg != "" {
				meta["error_message"] = logger.TruncateUTF8(msg, 200)
			}
		}
	}

	return meta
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
