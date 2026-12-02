package server

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewLogger(t *testing.T) {
	t.Run("http request logs are recorded on console with decoded URL and file with JSON", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		logger.Info("http request",
			"remote", "127.0.0.1:54321",
			"method", "GET",
			"path", "/api/files?path=%EA%B0%80%E3%81%82",
			"protocol", "HTTP/1.1",
			"status", 200,
			"duration_ms", float64(0.12),
		)

		got := consoleBuf.String()
		want := `INFO:     127.0.0.1:54321 - "GET /api/files?path=가あ HTTP/1.1" 200 OK (0.12ms)` + "\n"
		if got != want {
			t.Errorf("console output = %q, want %q", got, want)
		}

		var entry map[string]any
		if err := json.Unmarshal(fileBuf.Bytes(), &entry); err != nil {
			t.Fatalf("failed to unmarshal JSON log: %v\n%v", err, fileBuf.String())
		}
		if entry["level"] != "INFO" || entry["msg"] != "http request" {
			t.Errorf("unexpected JSON fields: %+v", entry)
		}
		if entry["path"] != "/api/files?path=%EA%B0%80%E3%81%82" {
			t.Errorf("invalid URI: %v", entry["path"])
		}
	})

	t.Run("general and error logs include error attribute when present", func(t *testing.T) {
		var consoleBuf, fileBuf bytes.Buffer
		logger := NewLogger(&consoleBuf, &fileBuf)

		logger.Error("panic recovered", "error", "some error", "stack", "trace-data")
		logger.Warn("warning")

		lines := strings.Split(strings.Trim(consoleBuf.String(), "\n"), "\n")
		if len(lines) != 2 {
			t.Fatalf("expected 2 lines, got %d: %q", len(lines), consoleBuf.String())
		}
		if lines[0] != "ERROR:    panic recovered: some error" {
			t.Errorf("line[0] = %q, want %q", lines[0], "ERROR:    panic recovered: some error")
		}
		if lines[1] != "WARN:     warning" {
			t.Errorf("line[1] = %q, want %q", lines[1], "WARN:     warning")
		}
	})
}
