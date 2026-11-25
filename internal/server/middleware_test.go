package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggingMiddleware(t *testing.T) {
	t.Run("captures explicit status code and writes to both outputs", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("created"))
		})

		handler := loggingMiddleware(logger)(next)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/items", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		handler.ServeHTTP(w, r)

		if w.Code != http.StatusCreated {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusCreated)
		}

		consoleOut := consoleBuf.String()
		if !strings.Contains(consoleOut, `INFO:     127.0.0.1:54321 - "POST /api/items HTTP/1.1" 201 Created`) {
			t.Errorf("unexpected console output: %q", consoleOut)
		}

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v\n%v", err, fileBuf.String())
		}
		if entry["status"] != float64(http.StatusCreated) || entry["method"] != "POST" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
	})

	t.Run("defaults to 200 OK when WriteHeader is not explicitly called", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		})

		handler := loggingMiddleware(logger)(next)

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
}

func TestRecoveryMiddleware(t *testing.T) {
	t.Run("recovers from panic, returns 500, and logs error and access records", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("some panic")
		})

		handler := loggingMiddleware(logger)(recoveryMiddleware(logger)(next))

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
		if !strings.Contains(consoleLines[1], `INFO:     127.0.0.1:54321 - "GET /api/entries?path=test HTTP/1.1" 500 Internal Server Error`) {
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

		handler := recoveryMiddleware(logger)(next)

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
