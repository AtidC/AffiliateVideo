package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/editor"
)

const maxExportBodyBytes = 100 << 20 // 100 MB multipart cap

func (s *Server) handleExportEditorVideo(w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("X-User-ID")
	if strings.TrimSpace(userID) == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxExportBodyBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid multipart upload")
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()

	specRaw := r.FormValue("spec")
	if strings.TrimSpace(specRaw) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "missing spec JSON field")
		return
	}
	var spec editor.ExportSpec
	if err := json.Unmarshal([]byte(specRaw), &spec); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid spec JSON")
		return
	}

	uploadDir, err := os.MkdirTemp("", "affiliatevideo-upload-*")
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "failed to prepare export")
		return
	}
	defer os.RemoveAll(uploadDir)

	uploadedFiles := map[string]string{}
	if r.MultipartForm != nil {
		for key, headers := range r.MultipartForm.File {
			if len(headers) == 0 || !strings.HasPrefix(key, "file_") {
				continue
			}
			src, err := headers[0].Open()
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_request", "failed to read uploaded file")
				return
			}
			ext := filepath.Ext(headers[0].Filename)
			if len(ext) > 8 {
				ext = ""
			}
			dest := filepath.Join(uploadDir, key+ext)
			dst, err := os.Create(dest)
			if err != nil {
				_ = src.Close()
				logger.RecordError(r.Context(), err)
				writeError(w, http.StatusInternalServerError, "internal_error", "failed to store uploaded file")
				return
			}
			_, copyErr := io.Copy(dst, src)
			_ = src.Close()
			_ = dst.Close()
			if copyErr != nil {
				logger.RecordError(r.Context(), copyErr)
				writeError(w, http.StatusInternalServerError, "internal_error", "failed to save uploaded file")
				return
			}
			uploadedFiles[key] = dest
		}
	}

	outPath, cleanup, err := editor.NewExporter().Render(r.Context(), spec, uploadedFiles)
	if err != nil {
		logger.RecordError(r.Context(), err)
		switch {
		case errors.Is(err, editor.ErrNoFFmpeg):
			writeError(w, http.StatusServiceUnavailable, "ffmpeg_missing", "เซิร์ฟเวอร์ยังไม่ได้ติดตั้ง ffmpeg สำหรับ Export")
		case errors.Is(err, editor.ErrInvalidSpec), errors.Is(err, editor.ErrSSRFBlocked):
			writeError(w, http.StatusBadRequest, "invalid_export_spec", err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "export_failed", "Export วิดีโอไม่สำเร็จ กรุณาลองอีกครั้ง")
		}
		return
	}
	defer cleanup()

	f, err := os.Open(outPath)
	if err != nil {
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusInternalServerError, "export_failed", "failed to read exported video")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", `attachment; filename="affiliatevideo-export.mp4"`)
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
