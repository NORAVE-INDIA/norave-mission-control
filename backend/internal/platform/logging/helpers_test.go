package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) raw() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (s *syncBuf) lines(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(s.raw()), "\n") {
		if l == "" {
			continue
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("bad json line %q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func prettySetup(t *testing.T, color bool) *syncBuf {
	t.Helper()
	buf := &syncBuf{}
	InitWriter(buf, Options{Service: "MC", Colour: "35", Level: slog.LevelDebug, Pretty: true, Color: color})
	t.Cleanup(func() { InitWriter(&syncBuf{}, Options{Level: slog.LevelInfo, JSON: true}) })
	return buf
}

func jsonSetup(t *testing.T) *syncBuf {
	t.Helper()
	buf := &syncBuf{}
	InitWriter(buf, Options{Service: "MC", Level: slog.LevelDebug, JSON: true})
	t.Cleanup(func() { InitWriter(&syncBuf{}, Options{Level: slog.LevelInfo, JSON: true}) })
	return buf
}
