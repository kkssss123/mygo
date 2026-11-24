package server

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	code        int
	wroteHeader bool
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{
		ResponseWriter: w,
		code:           http.StatusOK,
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
		sr.code = statuscode
		sr.wroteHeader = true
	}
	sr.ResponseWriter.WriteHeader(statuscode)
}

func loggingMiddleware(logWriter io.Writer) func(next http.Handler) http.Handler {
	jsonHandler := slog.NewJSONHandler(logWriter, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(jsonHandler)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sr := newStatusRecorder(w)

			next.ServeHTTP(sr, r)

			rawURI := r.URL.RequestURI()
			displayURI, err := url.PathUnescape(rawURI)
			if err != nil {
				displayURI = rawURI
			}
			duration := time.Since(start)
			fmt.Printf("INFO:     %s - \"%s %s %s\" %d %s (%v)\n",
				r.RemoteAddr,
				r.Method,
				displayURI,
				r.Proto,
				sr.code,
				http.StatusText(sr.code),
				duration.Round(time.Microsecond),
			)
			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.RequestURI(),
				"protocol", r.Proto,
				"status", sr.code,
				"duration", duration,
				"remote", r.RemoteAddr,
			)
		})
	}
}
