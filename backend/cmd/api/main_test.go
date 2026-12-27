package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestNewLoggerUsesTimestampFormat(t *testing.T) {
	t.Setenv("LOG_FILE", "")

	var output bytes.Buffer
	logger := slog.New(newOrderedJSONHandler(&output, &slog.HandlerOptions{
		ReplaceAttr: replaceLogTime,
	}))
	logger.Info("test")

	var entry map[string]any
	if err := json.Unmarshal(output.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}

	timestamp, ok := entry["time"].(string)
	if !ok {
		t.Fatalf("time = %+v", entry["time"])
	}
	// Format: YYYY-MM-DDTHH:MM:SS.mmm (3-digit milliseconds).
	if len(timestamp) != len("YYYY-MM-DDTHH:MM:SS.mmm") ||
		timestamp[4] != '-' ||
		timestamp[7] != '-' ||
		timestamp[10] != 'T' ||
		timestamp[13] != ':' ||
		timestamp[16] != ':' ||
		timestamp[19] != '.' ||
		!allDigits(timestamp[20:]) {
		t.Fatalf("time = %q", timestamp)
	}
}

func allDigits(s string) bool {
	if len(s) != 3 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func TestOrderedJSONHandlerPlacesUUIDBeforeMessage(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(newOrderedJSONHandler(&output, nil))
	logger.Info("test message", "requestID", "123e4567-e89b-42d3-a456-426614174000")

	line := output.String()
	requestIDIndex := strings.Index(line, `"requestID"`)
	messageIndex := strings.Index(line, `"msg"`)
	if requestIDIndex < 0 || messageIndex < 0 {
		t.Fatalf("line = %q", line)
	}
	if requestIDIndex > messageIndex {
		t.Fatalf("requestID must precede msg: %q", line)
	}
}
