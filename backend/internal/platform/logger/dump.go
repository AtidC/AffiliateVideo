package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	dumpMu  sync.RWMutex
	dumpDir string
	dumpSeq atomic.Uint64
)

// SetDumpDir enables optional raw payload dumps into dir when non-empty.
// Passing an empty string disables payload dumps (the default).
func SetDumpDir(dir string) {
	dumpMu.Lock()
	defer dumpMu.Unlock()
	dumpDir = strings.TrimSpace(dir)
}

// DumpEnabled reports whether opt-in raw payload dumping is enabled.
func DumpEnabled() bool {
	dumpMu.RLock()
	defer dumpMu.RUnlock()
	return dumpDir != ""
}

func currentDumpDir() string {
	dumpMu.RLock()
	defer dumpMu.RUnlock()
	return dumpDir
}

// sanitizeSegment restricts filename segments to ASCII [a-zA-Z0-9_-] capped
// at 64 characters to eliminate path traversal or special characters.
func sanitizeSegment(raw, fallback string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw) && b.Len() < 64; i++ {
		ch := raw[i]
		isAlpha := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isDigit := ch >= '0' && ch <= '9'
		if isAlpha || isDigit || ch == '-' || ch == '_' {
			b.WriteByte(ch)
		}
	}
	if b.Len() == 0 {
		return fallback
	}
	return b.String()
}

// WriteDump writes optional request/response payload files into the configured
// LOG_DUMP_DIR with 0700 directory and 0600 file permissions. Returns the
// common file path prefix (without -req.bin / -resp.bin) on success.
func WriteDump(requestID, target string, reqBody, respBody []byte) (string, error) {
	dir := currentDumpDir()
	if dir == "" || (len(reqBody) == 0 && len(respBody) == 0) {
		return "", nil
	}
	cleanDir := filepath.Clean(dir)
	if err := os.MkdirAll(cleanDir, 0o700); err != nil {
		return "", err
	}
	prefix := fmt.Sprintf(
		"%s-%04d-%s-%s",
		time.Now().Format("20060102T150405.000"),
		dumpSeq.Add(1),
		sanitizeSegment(requestID, "no-req"),
		sanitizeSegment(target, "io"),
	)
	basePath := filepath.Join(cleanDir, prefix)
	rel, err := filepath.Rel(cleanDir, basePath)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid dump path")
	}

	writePart := func(suffix string, data []byte) error {
		if len(data) == 0 {
			return nil
		}
		targetPath := basePath + suffix
		partRel, relErr := filepath.Rel(cleanDir, targetPath)
		if relErr != nil || strings.HasPrefix(partRel, "..") || filepath.IsAbs(partRel) {
			return fmt.Errorf("invalid dump file path")
		}
		return os.WriteFile(targetPath, data, 0o600)
	}

	if err := writePart("-req.bin", reqBody); err != nil {
		return "", err
	}
	if err := writePart("-resp.bin", respBody); err != nil {
		return "", err
	}
	return basePath, nil
}
