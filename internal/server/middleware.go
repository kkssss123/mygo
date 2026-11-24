package server

import (
	"io"
	"net/http"
	"os"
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
	logger := newLogger(os.Stdout, logWriter)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sr := newStatusRecorder(w)

			next.ServeHTTP(sr, r)

			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.RequestURI(),
				"protocol", r.Proto,
				"status", sr.code,
				"duration", time.Since(start),
				"remote", r.RemoteAddr,
			)
		})
	}
}
