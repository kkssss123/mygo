package server

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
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

func setRequestError(r *http.Request, err error) {
	if errPtr, ok := r.Context().Value(ctxKeyErr{}).(*error); ok && errPtr != nil {
		*errPtr = err
	}
}

func loggingMiddleware(logger *slog.Logger) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sr := newStatusRecorder(w)
			errPtr := new(error)
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyErr{}, errPtr))

			next.ServeHTTP(sr, r)

			level := slog.LevelInfo
			switch {
			case sr.status >= 500:
				level = slog.LevelError
			case sr.status >= 400:
				level = slog.LevelWarn
			}

			attrs := []any {
				"method", r.Method,
				"path", r.URL.RequestURI(),
				"protocol", r.Proto,
				"status", sr.status,
				"duration_ms", float64(time.Since(start))/float64(time.Millisecond),
				"remote", r.RemoteAddr,
			}
			if level >= slog.LevelWarn && *errPtr != nil {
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
						"remote", r.RemoteAddr,
						"stack", string(debug.Stack()),
					)
					http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
