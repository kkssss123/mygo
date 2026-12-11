package server

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{
		ResponseWriter: w,
		status:         http.StatusOK,
	}
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if !sr.wroteHeader {
		sr.wroteHeader = true
	}
	return sr.ResponseWriter.Write(b)
}

func (sr *statusRecorder) WriteHeader(statuscode int) {
	if !sr.wroteHeader {
		sr.status = statuscode
		sr.wroteHeader = true
	}
	sr.ResponseWriter.WriteHeader(statuscode)
}

type ctxKeyErr struct{}
type ctxKeyPaths struct{}

const maxLoggedPaths = 20

func setRequestError(r *http.Request, err error) {
	if errPtr, ok := r.Context().Value(ctxKeyErr{}).(*error); ok && errPtr != nil {
		*errPtr = err
	}
}

func setRequestPaths(r *http.Request, paths []string) {
	if len(paths) == 0 {
		return
	}
	if pathsPtr, ok := r.Context().Value(ctxKeyPaths{}).(*[]string); ok && pathsPtr != nil {
		copied := slices.Clone(paths)
		if len(copied) > maxLoggedPaths {
			copied = append(copied[:maxLoggedPaths], fmt.Sprintf("...(+%d more)", len(paths)-maxLoggedPaths))
		}
		*pathsPtr = copied
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if candidate := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(candidate) != nil {
				return candidate
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(xri) != nil {
			return xri
		}
	}

	return host
}

func loggingMiddleware(logger *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sr := newStatusRecorder(w)
			errPtr := new(error)
			pathsPtr := new([]string)
			ctx := context.WithValue(r.Context(), ctxKeyErr{}, errPtr)
			ctx = context.WithValue(ctx, ctxKeyPaths{}, pathsPtr)
			r = r.WithContext(ctx)

			next.ServeHTTP(sr, r)

			level := slog.LevelInfo
			switch {
			case sr.status >= 500:
				level = slog.LevelError
			case sr.status >= 400:
				level = slog.LevelWarn
			}

			attrs := []any{
				"method", r.Method,
				"path", r.URL.RequestURI(),
				"protocol", r.Proto,
				"status", sr.status,
				"duration_ms", float64(time.Since(start)) / float64(time.Millisecond),
				"remote", clientIP(r),
			}
			if len(*pathsPtr) != 0 {
				attrs = append(attrs, "paths", *pathsPtr)
			}
			if *errPtr != nil {
				if level < slog.LevelWarn {
					level = slog.LevelWarn
				}
				attrs = append(attrs, "error", (*errPtr).Error())
			}

			logger.Log(r.Context(), level, "http request", attrs...)
		})
	}
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					if err == http.ErrAbortHandler {
						panic(err)
					}
					logger.Error("panic recovered",
						"error", err,
						"method", r.Method,
						"path", r.URL.RequestURI(),
						"remote", clientIP(r),
						"stack", string(debug.Stack()),
					)
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
