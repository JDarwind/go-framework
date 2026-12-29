package httpkit

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

const requestIDHeader = "X-Request-ID"

type requestState struct {
	id          string
	userID      int
	workspaceID int
	errorCode   string
	exception   string
}

type stateKey struct{}

func withState(ctx context.Context, s *requestState) context.Context {
	return context.WithValue(ctx, stateKey{}, s)
}

func stateOf(ctx context.Context) *requestState {
	s, _ := ctx.Value(stateKey{}).(*requestState)
	return s
}

// RequestID returns the identifier of the request ctx belongs to, or "".
// Background work keeps it with context.WithoutCancel(r.Context()).
func RequestID(ctx context.Context) string {
	if s := stateOf(ctx); s != nil {
		return s.id
	}
	return ""
}

// SetIdentity records who made the request, for its log line. Zero means unknown.
func SetIdentity(ctx context.Context, userID, workspaceID int) {
	if s := stateOf(ctx); s != nil {
		s.userID, s.workspaceID = userID, workspaceID
	}
}

func setErrorCode(ctx context.Context, code string) {
	if s := stateOf(ctx); s != nil {
		s.errorCode = code
	}
}

func setException(ctx context.Context, message string) {
	if s := stateOf(ctx); s != nil {
		s.exception = sanitize(message)
	}
}

var (
	quoted    = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	keyValues = regexp.MustCompile(`=\([^)]*\)`)
)

// shortcut: hides quoted values and database "Key (x)=(y)" only; review what your errors contain.
func sanitize(message string) string {
	return keyValues.ReplaceAllString(quoted.ReplaceAllString(message, "?"), "=(?)")
}

// newRequestID returns a UUIDv7: milliseconds since the epoch followed by random bits.
func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[6:]) // never fails since Go 1.24
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(time.Now().UnixMilli()))
	copy(b[:6], ms[2:])
	b[6] = 0x70 | b[6]&0x0f
	b[8] = 0x80 | b[8]&0x3f
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Instrument gives every request an ID, writes one log line when it completes, turns
// panics into internal_error and puts the router's 404 and 405 in the envelope.
// server.InitMuxWithRoutes already applies it.
func Instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if stateOf(r.Context()) != nil {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		state := &requestState{id: newRequestID()} // an ID sent by the client is ignored
		r = r.WithContext(withState(r.Context(), state))
		w.Header().Set(requestIDHeader, state.id)
		sw := &statusWriter{ResponseWriter: w, r: r}

		defer func() {
			p := recover()
			if p != nil && p != http.ErrAbortHandler {
				state.exception = sanitize(fmt.Sprint(p)) + "\n" + string(debug.Stack())
				state.errorCode = ErrInternal.Code
				if !sw.written {
					sw.pending = 0
					NewResponse(sw, r).Error(ErrInternal)
				} else {
					sw.status = http.StatusInternalServerError
					p = http.ErrAbortHandler // the response is cut, not completed
				}
			}
			sw.flushPending()
			logRequest(r, sw, state, time.Since(start))
			if p == http.ErrAbortHandler {
				panic(p)
			}
		}()

		next.ServeHTTP(sw, r)
	})
}

func logRequest(r *http.Request, sw *statusWriter, state *requestState, duration time.Duration) {
	status := sw.status
	if status == 0 {
		status = http.StatusOK
	}
	level := slog.LevelInfo
	switch {
	case status >= http.StatusInternalServerError:
		level = slog.LevelError
	case status >= http.StatusBadRequest:
		level = slog.LevelWarn
	}
	orNull := func(key string, value any, empty bool) slog.Attr {
		if empty {
			value = nil
		}
		return slog.Any(key, value)
	}
	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", status),
		slog.Int64("duration_ms", duration.Milliseconds()),
		orNull("user_id", state.userID, state.userID == 0),
		orNull("workspace_id", state.workspaceID, state.workspaceID == 0),
		orNull("error_code", state.errorCode, state.errorCode == ""),
	}
	if status >= http.StatusInternalServerError && state.exception != "" {
		attrs = append(attrs, slog.String("exception", state.exception))
	}
	slog.LogAttrs(r.Context(), level, "request", attrs...)
}

// NewLogger writes one JSON object per line and adds request_id to every record
// logged with a request context (slog.InfoContext and friends).
func NewLogger(w io.Writer) *slog.Logger {
	return slog.New(requestHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) > 0 {
				return a
			}
			switch a.Key {
			case slog.TimeKey:
				return slog.String("timestamp", a.Value.Time().UTC().Format(time.RFC3339Nano))
			case slog.LevelKey:
				level := strings.ToLower(a.Value.String())
				if level == "warn" {
					level = "warning"
				}
				return slog.String(a.Key, level)
			}
			return a
		},
	})})
}

type requestHandler struct{ slog.Handler }

func (h requestHandler) Handle(ctx context.Context, record slog.Record) error {
	if id := RequestID(ctx); id != "" {
		record.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, record)
}

func (h requestHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return requestHandler{h.Handler.WithAttrs(attrs)}
}

func (h requestHandler) WithGroup(name string) slog.Handler {
	return requestHandler{h.Handler.WithGroup(name)}
}

// statusWriter records the status. It holds back a plain text 404 or 405 until the body
// shows whether it is the one of net/http, to be replaced with the envelope.
type statusWriter struct {
	http.ResponseWriter
	r       *http.Request
	status  int
	pending int
	written bool
}

func (w *statusWriter) WriteHeader(code int) {
	if w.written || w.pending != 0 || code < http.StatusOK {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.status = code
	if (code == http.StatusNotFound || code == http.StatusMethodNotAllowed) &&
		strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		w.pending = code
		return
	}
	w.written = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	var replacement *Error
	switch {
	case w.pending == http.StatusNotFound && string(b) == "404 page not found\n":
		replacement = ErrRouteNotFound
	case w.pending == http.StatusMethodNotAllowed && string(b) == "Method Not Allowed\n":
		replacement = ErrMethodNotAllowed
	}
	if replacement != nil {
		w.pending = 0
		NewResponse(w, w.r).Error(replacement)
		return len(b), nil
	}
	w.flushPending()
	if !w.written {
		w.written, w.status = true, http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) flushPending() {
	if w.pending != 0 {
		w.ResponseWriter.WriteHeader(w.pending)
		w.pending, w.written = 0, true
	}
}

func (w *statusWriter) Flush() {
	w.flushPending()
	w.written = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
