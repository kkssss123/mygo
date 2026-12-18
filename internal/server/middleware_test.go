package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func newTestServer(logger *slog.Logger, trusted ...string) *Server {
	var prefixes []netip.Prefix
	for _, raw := range trusted {
		prefixes = append(prefixes, netip.MustParsePrefix(raw))
	}
	return &Server{
		logger:         logger,
		trustedProxies: prefixes,
	}
}

func TestLoggingMiddleware(t *testing.T) {
	t.Run("captures explicit status code and writes to both outputs", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("created"))
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/items", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		handler.ServeHTTP(w, r)

		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusCreated)
		}

		consoleOut := consoleBuf.String()
		if !strings.Contains(consoleOut, `INFO:     127.0.0.1 - "POST /api/items HTTP/1.1" 201 Created`) || !strings.Contains(consoleOut, "ms)") {
			t.Errorf("unexpected console output: %q", consoleOut)
		}

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v\n%v", err, fileBuf.String())
		}
		if entry["status"] != float64(http.StatusCreated) || entry["method"] != "POST" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
		if _, ok := entry["duration_ms"].(float64); !ok {
			t.Errorf("expected float64 duration_ms, got %T (%v)", entry["duration_ms"], entry["duration_ms"])
		}
		if _, exists := entry["error"]; exists {
			t.Errorf("expected no error field on 2xx response, got %v", entry["error"])
		}
	})

	t.Run("defaults to 200 OK when WriteHeader is not explicitly called", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/health", nil)
		handler.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if !strings.Contains(consoleBuf.String(), "200 OK") {
			t.Errorf("expected 200 OK in console output, got %q", consoleBuf.String())
		}
	})

	t.Run("logs 4xx responses at WARN level and includes request error in JSON only", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			setRequestError(r, errors.New("permission denied"))
			http.Error(w, "Forbidden", http.StatusForbidden)
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/secret", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		handler.ServeHTTP(w, r)

		consoleOut := consoleBuf.String()
		if !strings.HasPrefix(consoleOut, `WARN:     127.0.0.1 - "GET /secret HTTP/1.1" 403 Forbidden`) {
			t.Errorf("unexpected console output: %q", consoleOut)
		}
		if strings.Contains(consoleOut, "permission denied") {
			t.Errorf("expected console output not to leak raw error detail, got %q", consoleOut)
		}

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v", err)
		}
		if entry["level"] != "WARN" || entry["error"] != "permission denied" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
	})

	t.Run("logs 5xx responses at ERROR level with request error", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			setRequestError(r, errors.New("unexpected io error"))
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/broken", nil)
		handler.ServeHTTP(w, r)

		if !strings.HasPrefix(consoleBuf.String(), "ERROR:") {
			t.Errorf("expected ERROR prefix in console output, got %q", consoleBuf.String())
		}

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v", err)
		}
		if entry["level"] != "ERROR" || entry["error"] != "unexpected io error" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
	})

	t.Run("logs requested paths in JSON and truncates beyond maxLoggedPaths", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		paths := make([]string, maxLoggedPaths+3)
		for i := range paths {
			paths[i] = "file.txt"
		}

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			setRequestPaths(r, paths)
			w.WriteHeader(http.StatusOK)
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/download-zip", nil)
		handler.ServeHTTP(w, r)

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v", err)
		}

		gotPaths, ok := entry["paths"].([]any)
		if !ok {
			t.Fatalf("expected paths array in JSON log, got %T (%v)", entry["paths"], entry["paths"])
		}
		if len(gotPaths) != maxLoggedPaths+1 {
			t.Fatalf("len(paths) = %d, want %d", len(gotPaths), maxLoggedPaths+1)
		}
		if gotPaths[maxLoggedPaths] != "...(+3 more)" {
			t.Errorf("last path entry = %v, want %q", gotPaths[maxLoggedPaths], "...(+3 more)")
		}
	})

	t.Run("logs at WARN level with error field when error occurs after 200 OK", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			setRequestError(r, errors.New("write tcp: i/o timeout"))
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/download-zip", nil)
		handler.ServeHTTP(w, r)

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v", err)
		}
		if entry["status"] != float64(http.StatusOK) {
			t.Errorf("status = %v, want 200", entry["status"])
		}
		if entry["level"] != "WARN" || entry["error"] != "write tcp: i/o timeout" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
	})

	t.Run("extracts real client IP from proxy headers only for loopback remotes", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		s := newTestServer(logger)
		handler := s.loggingMiddleware(next)

		w1 := httptest.NewRecorder()
		r1 := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
		r1.RemoteAddr = "127.0.0.1:54321"
		r1.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5")
		handler.ServeHTTP(w1, r1)

		w2 := httptest.NewRecorder()
		r2 := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
		r2.RemoteAddr = "198.51.100.10:43210"
		r2.Header.Set("X-Forwarded-For", "1.1.1.1")
		handler.ServeHTTP(w2, r2)

		lines := strings.Split(strings.TrimSpace(fileBuf.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 JSON lines, got %d", len(lines))
		}

		var entry1, entry2 map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &entry1); err != nil {
			t.Fatalf("unmarshal line 0: %v", err)
		}
		if err := json.Unmarshal([]byte(lines[1]), &entry2); err != nil {
			t.Fatalf("unmarshal line 1: %v", err)
		}

		if entry1["remote"] != "203.0.113.5" {
			t.Errorf("loopback proxy remote = %v, want %q", entry1["remote"], "203.0.113.5")
		}
		if entry2["remote"] != "198.51.100.10" {
			t.Errorf("direct non-loopback remote = %v, want %q", entry2["remote"], "198.51.100.10")
		}
	})

	t.Run("extracts real client IP from proxy headers for trusted proxy CIDRs", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)
		s := newTestServer(logger, "172.17.0.1/32")

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		handler := s.loggingMiddleware(next)

		w1 := httptest.NewRecorder()
		r1 := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
		r1.RemoteAddr = "172.17.0.1:54321"
		r1.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5")
		handler.ServeHTTP(w1, r1)

		w2 := httptest.NewRecorder()
		r2 := httptest.NewRequest(http.MethodGet, "/api/entries", nil)
		r2.RemoteAddr = "172.17.0.2:54321"
		r2.Header.Set("X-Forwarded-For", "1.1.1.1")
		handler.ServeHTTP(w2, r2)

		lines := strings.Split(strings.TrimSpace(fileBuf.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 JSON lines, got %d", len(lines))
		}

		var entry1, entry2 map[string]any
		if err := json.Unmarshal([]byte(lines[0]), &entry1); err != nil {
			t.Fatalf("unmarshal line 0: %v", err)
		}
		if err := json.Unmarshal([]byte(lines[1]), &entry2); err != nil {
			t.Fatalf("unmarshal line 1: %v", err)
		}

		if entry1["remote"] != "203.0.113.5" {
			t.Errorf("trusted proxy remote = %v, want %q", entry1["remote"], "203.0.113.5")
		}
		if entry2["remote"] != "172.17.0.2" {
			t.Errorf("untrusted remote = %v, want %q", entry2["remote"], "172.17.0.2")
		}
	})
}

func TestRecoveryMiddleware(t *testing.T) {
	t.Run("recovers from panic, returns 500, and logs error and access records", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("some panic")
		})

		s := newTestServer(logger)
		handler := s.loggingMiddleware(s.recoveryMiddleware(next))

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/entries?path=test", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		handler.ServeHTTP(w, r)

		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
		}

		consoleLines := strings.Split(strings.Trim(consoleBuf.String(), "\n"), "\n")
		if len(consoleLines) != 2 {
			t.Fatalf("expected 2 console lines, got %d: %q", len(consoleLines), consoleBuf.String())
		}
		if consoleLines[0] != "ERROR:    panic recovered: some panic" {
			t.Errorf("consoleLines[0] = %q, want %q", consoleLines[0], "ERROR:    panic recovered: some panic")
		}
		if !strings.Contains(consoleLines[1], `ERROR:    127.0.0.1 - "GET /api/entries?path=test HTTP/1.1" 500 Internal Server Error`) {
			t.Errorf("consoleLines[1] = %q, unexpected log format", consoleLines[1])
		}

		fileLines := strings.Split(strings.Trim(fileBuf.String(), "\n"), "\n")
		if len(fileLines) != 2 {
			t.Fatalf("expected 2 JSON lines, got %d: %q", len(fileLines), fileBuf.String())
		}

		var errEntry map[string]any
		if err := json.Unmarshal([]byte(fileLines[0]), &errEntry); err != nil {
			t.Fatalf("failed to unmarshal error JSON: %v", err)
		}
		if errEntry["level"] != "ERROR" || errEntry["msg"] != "panic recovered" || errEntry["error"] != "some panic" {
			t.Errorf("unexpected error JSON fields: %+v", errEntry)
		}
		if errEntry["remote"] != "127.0.0.1" {
			t.Errorf("error JSON remote = %v, want %q", errEntry["remote"], "127.0.0.1")
		}
		if stack, ok := errEntry["stack"].(string); !ok || !strings.Contains(stack, "goroutine") {
			t.Errorf("expected stack trace in error JSON, got %v", errEntry["stack"])
		}

		var accessEntry map[string]any
		if err := json.Unmarshal([]byte(fileLines[1]), &accessEntry); err != nil {
			t.Fatalf("failed to unmarshal access JSON: %v", err)
		}
		if accessEntry["status"] != float64(http.StatusInternalServerError) {
			t.Errorf("access JSON status = %v, want 500", accessEntry["status"])
		}
	})

	t.Run("re-panics when panic value is http.ErrAbortHandler", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic(http.ErrAbortHandler)
		})

		s := newTestServer(logger)
		handler := s.recoveryMiddleware(next)

		defer func() {
			r := recover()
			if r != http.ErrAbortHandler {
				t.Fatalf("expected panic(http.ErrAbortHandler), got %v", r)
			}
			if consoleBuf.Len() != 0 || fileBuf.Len() != 0 {
				t.Errorf("expected no logs on ErrAbortHandler, got console=%q file=%q", consoleBuf.String(), fileBuf.String())
			}
		}()

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/stream", nil)
		handler.ServeHTTP(w, r)
	})
}
