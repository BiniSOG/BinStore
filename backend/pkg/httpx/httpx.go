// Package httpx contains HTTP helpers shared by all services.
package httpx

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// APIError is an error with an HTTP status and machine readable code.
type APIError struct {
	Status  int            `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

// Err creates an APIError.
func Err(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

// Common errors.
func BadRequest(msg string) *APIError   { return Err(http.StatusBadRequest, "bad_request", msg) }
func Unauthorized(msg string) *APIError { return Err(http.StatusUnauthorized, "unauthorized", msg) }
func Forbidden(msg string) *APIError    { return Err(http.StatusForbidden, "forbidden", msg) }
func NotFound(msg string) *APIError     { return Err(http.StatusNotFound, "not_found", msg) }
func Conflict(msg string) *APIError     { return Err(http.StatusConflict, "conflict", msg) }
func Unprocessable(code, msg string) *APIError {
	return Err(http.StatusUnprocessableEntity, code, msg)
}

// Validation builds a 422 error with per-field messages.
func Validation(fields map[string]string) *APIError {
	d := map[string]any{}
	for k, v := range fields {
		d[k] = v
	}
	e := Err(http.StatusUnprocessableEntity, "validation_failed", "Some fields are invalid")
	e.Details = d
	return e
}

// HandlerFunc is an http handler that can return an error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// H adapts a HandlerFunc into an http.HandlerFunc and renders errors.
func H(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// WriteError renders err as JSON.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		JSON(w, apiErr.Status, map[string]any{"error": apiErr})
		return
	}
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("internal error", "path", r.URL.Path, "err", err, "request_id", r.Header.Get("X-Request-ID"))
	JSON(w, http.StatusInternalServerError, map[string]any{"error": Err(500, "internal", "Something went wrong")})
}

// JSON writes v as a JSON response.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// OK writes a 200 JSON response.
func OK(w http.ResponseWriter, v any) error { JSON(w, http.StatusOK, v); return nil }

// Created writes a 201 JSON response.
func Created(w http.ResponseWriter, v any) error { JSON(w, http.StatusCreated, v); return nil }

// NoContent writes a 204 response.
func NoContent(w http.ResponseWriter) error { w.WriteHeader(http.StatusNoContent); return nil }

// Decode parses a JSON request body (max 1 MiB) into v.
func Decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return BadRequest("invalid JSON body: " + err.Error())
	}
	return nil
}

// Page holds pagination parameters.
type Page struct {
	Page   int
	Limit  int
	Offset int
}

// Paginate reads ?page=&limit= query params.
func Paginate(r *http.Request, defLimit int) Page {
	page := QueryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	limit := QueryInt(r, "limit", defLimit)
	if limit < 1 || limit > 200 {
		limit = defLimit
	}
	return Page{Page: page, Limit: limit, Offset: (page - 1) * limit}
}

// Paged is a standard paginated response.
type Paged[T any] struct {
	Items []T `json:"items"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// QueryInt reads an integer query parameter.
func QueryInt(r *http.Request, key string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return v
	}
	return def
}

// QueryFloat reads a float query parameter; ok is false when absent.
func QueryFloat(r *http.Request, key string) (float64, bool) {
	v, err := strconv.ParseFloat(r.URL.Query().Get(key), 64)
	return v, err == nil
}

// QueryBool reads a boolean query parameter.
func QueryBool(r *http.Request, key string) bool {
	v, _ := strconv.ParseBool(r.URL.Query().Get(key))
	return v
}

// QueryDate parses ?key=YYYY-MM-DD (or RFC3339); returns def when absent.
func QueryDate(r *http.Request, key string, def time.Time) time.Time {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t
	}
	if t, err := time.ParseInLocation("2006-01-02", v, Location()); err == nil {
		return t
	}
	return def
}

var addis = func() *time.Location {
	loc, err := time.LoadLocation("Africa/Addis_Ababa")
	if err != nil {
		return time.FixedZone("EAT", 3*3600)
	}
	return loc
}()

// Location returns the business time zone (Africa/Addis_Ababa).
func Location() *time.Location { return addis }

// --- middleware ---

// Middleware wraps a handler.
type Middleware func(http.Handler) http.Handler

// Chain applies middlewares in order (first is outermost).
func Chain(h http.Handler, m ...Middleware) http.Handler {
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	return h
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) { s.status = code; s.ResponseWriter.WriteHeader(code) }

// Unwrap lets http.ResponseController reach the underlying writer (hijack/flush).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// Hijack supports WebSocket upgrades through the middleware chain.
func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(s.ResponseWriter).Hijack()
}

// RequestID ensures each request carries an X-Request-ID.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
			r.Header.Set("X-Request-ID", id)
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r)
	})
}

// Logger logs every request with its latency.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			return
		}
		slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"ms", time.Since(start).Milliseconds(), "request_id", r.Header.Get("X-Request-ID"))
	})
}

// Recover turns panics into 500 responses.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "err", v, "stack", string(debug.Stack()))
				JSON(w, 500, map[string]any{"error": Err(500, "internal", "Something went wrong")})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// CORS allows browser clients from the configured origins.
func CORS(origins []string) Middleware {
	allowAll := len(origins) == 0 || (len(origins) == 1 && origins[0] == "*")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				allowed := allowAll
				for _, o := range origins {
					if strings.EqualFold(o, origin) {
						allowed = true
					}
				}
				if allowed {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Credentials", "true")
					w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					w.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, X-Request-ID")
				}
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Round2 rounds money values to 2 decimals.
func Round2(v float64) float64 {
	if v < 0 {
		return -Round2(-v)
	}
	return float64(int64(v*100+0.5)) / 100
}
