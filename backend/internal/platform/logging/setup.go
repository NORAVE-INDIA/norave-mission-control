// Package logging is the one place the backend sets up structured logging:
// the root slog handler, the pretty terminal view, request middleware, job
// helpers and outbound HTTP and database tracing. It imports no internal
// package, so every other package can use it.
package logging

import (
	"context"
	"io"
	"log"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
)

var (
	slowRequestMS atomic.Int64
	slowQueryMS   atomic.Int64
)

func init() {
	slowRequestMS.Store(1500)
	slowQueryMS.Store(300)
}

// Options decide how logs are written. Build them with OptionsFromEnv.
type Options struct {
	Service string     // short name shown on every pretty line, for example "STORE"
	Colour  string     // ANSI colour code for the service badge, for example "36"
	Level   slog.Level // lowest level written
	JSON    bool       // one JSON object per line, for Cloud Logging
	Pretty  bool       // easy to read lines with emojis, for the terminal
	Color   bool       // ANSI colours in pretty mode
	SlowRq  int64      // a request slower than this many ms is flagged
	SlowQ   int64      // a query slower than this many ms is flagged
}

func envInt(getenv func(string) string, key string, def int64) int64 {
	if v, err := strconv.ParseInt(strings.TrimSpace(getenv(key)), 10, 64); err == nil && v > 0 {
		return v
	}
	return def
}

// ParseLevel turns debug, info, warn or error into a slog level (info if unknown).
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// OptionsFromEnv reads LOG_FORMAT (pretty or json), LOG_LEVEL, LOG_COLOR,
// NO_COLOR, LOG_SLOW_REQUEST_MS and LOG_SLOW_QUERY_MS.
func OptionsFromEnv(service, colour string, getenv func(string) string) Options {
	format := strings.ToLower(strings.TrimSpace(getenv("LOG_FORMAT")))
	return Options{
		Service: service,
		Colour:  colour,
		Level:   ParseLevel(getenv("LOG_LEVEL")),
		JSON:    format == "json",
		Pretty:  format == "" || format == "pretty",
		Color:   colorEnabled(getenv),
		SlowRq:  envInt(getenv, "LOG_SLOW_REQUEST_MS", 1500),
		SlowQ:   envInt(getenv, "LOG_SLOW_QUERY_MS", 300),
	}
}

// colorEnabled: LOG_COLOR wins, then NO_COLOR, then colours only on a terminal.
func colorEnabled(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv("LOG_COLOR"))) {
	case "on", "true", "1", "always":
		return true
	case "off", "false", "0", "never":
		return false
	}
	if getenv("NO_COLOR") != "" {
		return false
	}
	return isTerminal(os.Stdout)
}

// Init installs logging as the slog default and as the output of the standard
// log package, writing to stdout. Safe to call again.
func Init(o Options) { InitWriter(os.Stdout, o) }

// InitWriter is Init with a chosen writer (used by tests).
func InitWriter(w io.Writer, o Options) {
	if o.SlowRq > 0 {
		slowRequestMS.Store(o.SlowRq)
	}
	if o.SlowQ > 0 {
		slowQueryMS.Store(o.SlowQ)
	}
	hopts := &slog.HandlerOptions{Level: o.Level}
	var base slog.Handler
	switch {
	case o.JSON:
		base = slog.NewJSONHandler(w, hopts).WithAttrs([]slog.Attr{slog.String("service", strings.ToLower(o.Service))})
	case o.Pretty:
		base = newPrettyHandler(w, o.Level, o.Color, o.Service, o.Colour)
	default:
		base = slog.NewTextHandler(w, hopts)
	}
	logger := slog.New(&rootHandler{base: base})
	slog.SetDefault(logger)
	// slog.SetDefault rewires the log package, so the bridge goes on after it.
	log.SetFlags(0)
	log.SetOutput(legacyWriter{logger: logger})
}

// legacyWriter sends any stray standard log line through slog (libraries only;
// our own code never uses the log package).
type legacyWriter struct{ logger *slog.Logger }

func (l legacyWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\r\n")
	l.logger.Log(context.Background(), slog.LevelInfo, msg, "source", "library")
	return len(p), nil
}

// rootHandler scrubs secrets and adds request and job details from the context.
type rootHandler struct {
	base slog.Handler
}

func (h *rootHandler) Enabled(ctx context.Context, l slog.Level) bool { return h.base.Enabled(ctx, l) }

func (h *rootHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx == nil {
		ctx = context.Background()
	}
	r = scrubRecord(r)
	present := map[string]bool{}
	r.Attrs(func(a slog.Attr) bool { present[a.Key] = true; return true })
	add := func(k, v string) {
		if v != "" && !present[k] {
			present[k] = true
			r.AddAttrs(slog.String(k, v))
		}
	}
	if in := getInfo(ctx); in != nil {
		s := in.snapshot()
		add("request_id", s.id)
		add("user_id", s.userID)
	}
	if j := getJob(ctx); j != nil {
		add("job", j.name)
		add("run_id", j.runID)
	}
	return h.base.Handle(ctx, r)
}

func (h *rootHandler) WithAttrs(as []slog.Attr) slog.Handler {
	if len(as) == 0 {
		return h
	}
	return &rootHandler{base: h.base.WithAttrs(scrubAttrs(as))}
}

func (h *rootHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &rootHandler{base: h.base.WithGroup(name)}
}

func prefixAttrs(groups []string, as []slog.Attr) []slog.Attr {
	if len(groups) == 0 {
		return as
	}
	p := strings.Join(groups, ".") + "."
	out := make([]slog.Attr, len(as))
	for i, a := range as {
		a.Key = p + a.Key
		out[i] = a
	}
	return out
}
