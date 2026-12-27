package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sort"
	"sync"
)

type orderedJSONHandler struct {
	next    slog.Handler
	output  io.Writer
	capture *bytes.Buffer
	mu      *sync.Mutex
}

func newOrderedJSONHandler(output io.Writer, options *slog.HandlerOptions) slog.Handler {
	capture := &bytes.Buffer{}
	return &orderedJSONHandler{
		next:    slog.NewJSONHandler(capture, options),
		output:  output,
		capture: capture,
		mu:      &sync.Mutex{},
	}
}

func (h *orderedJSONHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *orderedJSONHandler) Handle(ctx context.Context, record slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.capture.Reset()
	if err := h.next.Handle(ctx, record); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(h.capture.Bytes(), &fields); err != nil {
		return err
	}

	line := make([]byte, 0, h.capture.Len()+32)
	line = append(line, '{')
	for _, key := range []string{
		slog.TimeKey,
		slog.LevelKey,
		"requestID",
		"source",
		slog.MessageKey,
	} {
		raw, ok := fields[key]
		if !ok {
			continue
		}
		if len(line) > 1 {
			line = append(line, ',')
		}
		line = appendJSONKey(line, key)
		line = append(line, ':')
		line = append(line, raw...)
		delete(fields, key)
	}

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if len(line) > 1 {
			line = append(line, ',')
		}
		line = appendJSONKey(line, key)
		line = append(line, ':')
		line = append(line, fields[key]...)
	}
	line = append(line, '}', '\n')

	n, err := h.output.Write(line)
	if err != nil {
		return err
	}
	if n != len(line) {
		return io.ErrShortWrite
	}
	return nil
}

func (h *orderedJSONHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &orderedJSONHandler{
		next:    h.next.WithAttrs(attrs),
		output:  h.output,
		capture: h.capture,
		mu:      h.mu,
	}
}

func (h *orderedJSONHandler) WithGroup(name string) slog.Handler {
	return &orderedJSONHandler{
		next:    h.next.WithGroup(name),
		output:  h.output,
		capture: h.capture,
		mu:      h.mu,
	}
}

func appendJSONKey(dst []byte, key string) []byte {
	encoded, _ := json.Marshal(key)
	dst = append(dst, encoded...)
	return dst
}
