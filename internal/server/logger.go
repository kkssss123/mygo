package server

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"
)

type consoleHandler struct {
	mu sync.Mutex
	w  io.Writer
}

func newLogger(consoleOut, fileOut io.Writer) *slog.Logger {
	console := &consoleHandler{w: consoleOut}
	file := slog.NewJSONHandler(fileOut, &slog.HandlerOptions{Level: slog.LevelDebug})
	return slog.New(slog.NewMultiHandler(console, file))
}

func (c *consoleHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (c *consoleHandler) WithAttrs(_ []slog.Attr) slog.Handler         { return c }
func (c *consoleHandler) WithGroup(_ string) slog.Handler              { return c }

func (c *consoleHandler) Handle(_ context.Context, r slog.Record) error {
	var (
		remote   string
		method   string
		rawURI   string
		proto    string
		status   int
		duration time.Duration
	)

	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "remote":
			remote = a.Value.String()
		case "method":
			method = a.Value.String()
		case "path":
			rawURI = a.Value.String()
		case "protocol":
			proto = a.Value.String()
		case "status":
			status = int(a.Value.Int64())
		case "duration":
			duration = a.Value.Duration()
		}
		return true
	})

	displayURI, err := url.PathUnescape(rawURI)
	if err != nil {
		displayURI = rawURI
	}

	msg := fmt.Sprintf("INFO:     %s - \"%s %s %s\" %d %s (%v)\n",
		remote,
		method,
		displayURI,
		proto,
		status,
		http.StatusText(status),
		duration.Round(time.Microsecond),
	)
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err = io.WriteString(c.w, msg)
	return err
}
