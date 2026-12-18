// Package response separates public business codes from HTTP transport status.
package response

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

const (
	CodeSuccess            = 0
	CodeInvalidParams      = 10001
	CodeUnauthorized       = 10002
	CodeForbidden          = 10003
	CodeRateLimited        = 10004
	CodeNotFound           = 10005
	CodeAlreadyExists      = 10006
	CodeMethodNotAllowed   = 10008
	CodeInternalError      = 20001
	CodeServiceUnavailable = 20002
	CodeNotImplemented     = 20003
)

type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	TraceID string `json:"trace_id"`
}

// Compatible with go-common/errorx.StatusError without importing the library.
type statusError interface {
	error
	Code() int32
	Msg() string
	IsAffectStability() bool
}

// Explicit exceptions only. A large business code is not an HTTP status.
func classify(code int) (int, int) {
	switch code {
	case 400:
		return 200, CodeInvalidParams
	case 401, CodeUnauthorized:
		return 401, CodeUnauthorized
	case 403, CodeForbidden:
		return 403, CodeForbidden
	case 429, CodeRateLimited:
		return 429, CodeRateLimited
	case 500, CodeInternalError:
		return 500, CodeInternalError
	case 503, CodeServiceUnavailable:
		return 503, CodeServiceUnavailable
	case 501, CodeNotImplemented:
		return 501, CodeNotImplemented
	case 405, CodeMethodNotAllowed:
		return 405, CodeMethodNotAllowed
	default:
		return http.StatusOK, code
	}
}

// Resolve unwraps typed errors. Never expose a raw cause, stack or metadata.
func Resolve(err error) (status int, body Response) {
	if err == nil {
		return 200, Response{Message: "success"}
	}
	var typed statusError
	if errors.As(err, &typed) && typed.Code() > 0 {
		status, code := classify(int(typed.Code()))
		if status != 200 || !typed.IsAffectStability() {
			return status, Response{Code: code, Message: publicMessage(status, typed.Msg())}
		}
	}
	return 500, Response{Code: CodeInternalError, Message: "服务内部错误"}
}

func publicMessage(status int, msg string) string {
	switch status {
	case 503:
		return "服务暂不可用"
	case 501:
		return "接口尚未实现"
	case 500:
		return "服务内部错误"
	}
	return msg
}

// Trust a trace ID supplied by server middleware. Otherwise issue a request
// correlation ID without trusting arbitrary client-provided header values.
func traceID(w http.ResponseWriter) string {
	if id := w.Header().Get("X-Trace-ID"); id != "" {
		return id
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(id[:])
}

// Outcome is deliberately free of payloads and private error messages.
type Outcome struct {
	Status, Code     int
	TraceID          string
	AffectsStability bool
}

type observerKey struct{}

// WithObserver allows request middleware to collect metrics without a global
// registry or a mandatory telemetry dependency.
func WithObserver(ctx context.Context, observe func(Outcome)) context.Context {
	return context.WithValue(ctx, observerKey{}, observe)
}

func send(w http.ResponseWriter, r *http.Request, status int, body Response) {
	if r == nil {
		r = &http.Request{}
	}
	body.TraceID = traceID(w)
	b, err := json.Marshal(body)
	if err != nil {
		status = http.StatusInternalServerError
		body = Response{Code: CodeInternalError, Message: "服务内部错误", TraceID: body.TraceID}
		b, _ = json.Marshal(body)
	}
	if observe, _ := r.Context().Value(observerKey{}).(func(Outcome)); observe != nil {
		observe(Outcome{Status: status, Code: body.Code, TraceID: body.TraceID, AffectsStability: status >= 500})
	}
	if status >= 500 {
		slog.ErrorContext(r.Context(), "HTTP request failed", "trace_id", body.TraceID, "method", r.Method, "status", status, "code", body.Code)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Trace-ID", body.TraceID)
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

// Write is the single boundary for a use case returning (data, error).
func Write(w http.ResponseWriter, r *http.Request, data any, err error) {
	status, body := Resolve(err)
	if err == nil {
		body.Data = data
	}
	send(w, r, status, body)
}

// WriteCode takes a public message. For arbitrary errors, use Write.
func WriteCode(w http.ResponseWriter, r *http.Request, code int, msg string, data any) {
	// Legacy callers may pass an explicit HTTP status. Never wrap a 404.
	if code == http.StatusNotFound {
		http.NotFound(w, r)
		return
	}
	status, code := classify(code)
	if status >= 500 {
		data = nil
	}
	send(w, r, status, Response{Code: code, Message: publicMessage(status, msg), Data: data})
}

// Routes keeps native ServeMux responses, including 404s and redirects.
// Only the mux's automatic 405 is converted to JSON, preserving Allow.
func Routes(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		h.ServeHTTP(&methodWriter{ResponseWriter: w, request: r}, r)
	})
}

type methodWriter struct {
	http.ResponseWriter
	request *http.Request
	handled bool
}

func (w *methodWriter) WriteHeader(status int) {
	if status != http.StatusMethodNotAllowed {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.handled = true
	WriteCode(w.ResponseWriter, w.request, CodeMethodNotAllowed, "请求方法不支持", nil)
}

func (w *methodWriter) Write(b []byte) (int, error) {
	if w.handled {
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}
