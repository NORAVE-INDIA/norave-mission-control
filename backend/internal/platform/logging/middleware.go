package logging

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

const (
	maxErrBody = 300
	maxPathLen = 200
)

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// responseRecorder tracks status, size and the start of an error body while
// passing everything through to the real writer.
type responseRecorder struct {
	http.ResponseWriter
	status  int
	bytes   int
	wrote   bool
	errBody []byte
}

func (rw *responseRecorder) WriteHeader(code int) {
	if rw.wrote {
		return
	}
	rw.wrote = true
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseRecorder) Write(p []byte) (int, error) {
	if !rw.wrote {
		rw.wrote = true
		rw.status = http.StatusOK
	}
	if rw.status >= 400 && len(rw.errBody) < maxErrBody &&
		!isEventStream(rw.Header().Get("Content-Type")) {
		n := min(maxErrBody-len(rw.errBody), len(p))
		rw.errBody = append(rw.errBody, p[:n]...)
	}
	n, err := rw.ResponseWriter.Write(p)
	rw.bytes += n
	return n, err
}

func (rw *responseRecorder) Flush() {
	if !rw.wrote {
		rw.wrote = true
		rw.status = http.StatusOK
	}
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := rw.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijack not supported")
}

func (rw *responseRecorder) Unwrap() http.ResponseWriter { return rw.ResponseWriter }

func isEventStream(ct string) bool { return strings.HasPrefix(ct, "text/event-stream") }

// PanicBody writes the JSON body sent when a handler crashes. The API sets it
// to its error envelope so a crash looks like any other 500.
var PanicBody = func(w http.ResponseWriter, requestID string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"Something went wrong on our side. Please try again.","request_id":"` + requestID + `"}}`))
}

// Middleware is the first handler on the router: request ID, panic recovery
// and the access line. It never logs headers, request bodies or query strings.
// Register it with chi's Use so the matched route pattern is known.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if !requestIDPattern.MatchString(id) {
			id = newRequestID()
		}
		in := &info{id: id}
		ctx := context.WithValue(r.Context(), infoKey, in)
		r = r.WithContext(ctx)
		w.Header().Set("X-Request-ID", id)
		rw := &responseRecorder{ResponseWriter: w}
		panicked := false

		func() {
			defer func() {
				v := recover()
				if v == nil {
					return
				}
				if v == http.ErrAbortHandler { //nolint:errorlint // sentinel compared as net/http does
					panic(v)
				}
				panicked = true
				slog.ErrorContext(ctx, "panic recovered", "panic", fmt.Sprint(v),
					"stack", string(debug.Stack()), "method", r.Method, "path", safePath(r.URL.Path))
				if !rw.wrote {
					PanicBody(rw, id)
				}
			}()
			next.ServeHTTP(rw, r)
		}()

		if rc := chi.RouteContext(ctx); rc != nil {
			if p := rc.RoutePattern(); p != "" && !strings.HasSuffix(p, "/*") {
				SetRoute(ctx, p)
			}
		}
		logAccess(ctx, r, rw, in, time.Since(start), panicked)
	})
}

func logAccess(ctx context.Context, r *http.Request, rw *responseRecorder, in *info, d time.Duration, panicked bool) {
	status := rw.status
	if panicked && !rw.wrote {
		status = http.StatusInternalServerError
	} else if !rw.wrote {
		status = http.StatusOK
	}
	s := in.snapshot()
	path := truncate(safePath(r.URL.Path), maxPathLen)
	if s.route != "" {
		// The route pattern (/v1/auth/invites/{token}) never holds the value.
		path = truncate(s.route, maxPathLen)
	}
	attrs := []any{
		"method", r.Method, "path", path, "route", s.route, "status", status,
		"duration_ms", d.Milliseconds(), "bytes", rw.bytes, "ip", ClientIP(r),
	}
	if s.userID != "" {
		attrs = append(attrs, "user_id", s.userID)
	}
	for _, k := range s.fieldKeys {
		attrs = append(attrs, k, s.fields[k])
	}
	if s.outCount > 0 {
		attrs = append(attrs, "outbound_calls", s.outCount, "outbound_ms", s.outDur.Milliseconds())
	}
	if s.dbCount > 0 {
		attrs = append(attrs, "db_queries", s.dbCount, "db_ms", s.dbDur.Milliseconds())
	}
	if status >= 400 && len(rw.errBody) > 0 {
		attrs = append(attrs, "error", collapseSpace(string(rw.errBody)))
	}
	if panicked {
		attrs = append(attrs, "panic", true)
	}

	level := slog.LevelInfo
	switch {
	case status == 499: // the browser cancelled it; nothing went wrong here
		level = slog.LevelInfo
	case status >= 500:
		level = slog.LevelError
	case status >= 400:
		level = slog.LevelWarn
	default:
		if d.Milliseconds() > slowRequestMS.Load() && !isEventStream(rw.Header().Get("Content-Type")) {
			level = slog.LevelWarn
			attrs = append(attrs, "slow", true)
		}
		if quietPath(r.Method, r.URL.Path) {
			level = slog.LevelDebug
		}
	}
	slog.Log(ctx, level, "request", attrs...)
}

// quietPath keeps health checks and preflights out of the normal view: the
// keep warm ping hits them every few minutes.
func quietPath(method, path string) bool {
	return method == http.MethodOptions || path == "/health" || path == "/ready"
}

// EdgeClientIPHeader carries the shopper's address, set by our Cloudflare
// Worker. It is only trustworthy because the origin lock refuses every
// request that did not come through that Worker.
const EdgeClientIPHeader = "X-Norave-Client-IP"

// ClientIP returns the caller's address: the edge header first, then
// CF-Connecting-IP, then the first X-Forwarded-For hop, then the socket's
// host. Each source is parsed as an IP address (net/netip) and one that is not
// an address is ignored, so a forged header can never put text where an
// address belongs. It returns "" when no source holds a valid address.
func ClientIP(r *http.Request) string {
	sources := []string{
		r.Header.Get(EdgeClientIPHeader),
		r.Header.Get("CF-Connecting-IP"),
		firstHop(r.Header.Get("X-Forwarded-For")),
		remoteHost(r.RemoteAddr),
	}
	for _, raw := range sources {
		if ip, ok := parseIP(raw); ok {
			return ip
		}
	}
	return ""
}

// ClientKey is ClientIP for rate limit buckets: addresses that cannot be
// read share one bucket instead of getting an unlimited one each.
func ClientKey(r *http.Request) string {
	if ip := ClientIP(r); ip != "" {
		return ip
	}
	return "unknown"
}

func firstHop(xff string) string {
	first, _, _ := strings.Cut(xff, ",")
	return first
}

func remoteHost(addr string) string {
	if ap, err := netip.ParseAddrPort(addr); err == nil {
		return ap.Addr().String()
	}
	return addr
}

// parseIP returns the canonical text of raw when it is an IP address. IPv4
// mapped IPv6 is shown as IPv4 and a zone (fe80::1%eth0) is dropped.
func parseIP(raw string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return addr.WithZone("").Unmap().String(), true
}

var invitePathPattern = regexp.MustCompile(`(/(?:invites?|reset|v1/calendar)/)[^/?#\s]*`)

// safePath is the request path as it may be logged. An invite or password
// reset token, or a private calendar link, in the path is a credential for as
// long as the link lives, so everything after /invites/ (or /invite/, /reset/
// or /v1/calendar/) is hidden.
func safePath(p string) string {
	if !strings.Contains(p, "/invite") && !strings.Contains(p, "/reset/") && !strings.Contains(p, "/v1/calendar/") {
		return p
	}
	return invitePathPattern.ReplaceAllString(p, "${1}[redacted]")
}
