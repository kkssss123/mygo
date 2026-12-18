package server

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"os"
	"strings"

	"github.com/kkssss123/mygo/internal/auth"
	"github.com/kkssss123/mygo/internal/storage"
)

//go:embed static/*
var assets embed.FS

type Server struct {
	storage        *storage.Storage
	auth           *auth.Manager
	logger         *slog.Logger
	trustedProxies []netip.Prefix
	dev            bool
}

func New(storage *storage.Storage, authMgr *auth.Manager, logger *slog.Logger, dev bool, trusted []netip.Prefix) *Server {
	if logger == nil {
		logger = NewLogger(io.Discard, io.Discard)
	}
	return &Server{
		storage:        storage,
		auth:           authMgr,
		logger:         logger,
		trustedProxies: trusted,
		dev:            dev,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	var staticFS fs.FS
	if s.dev {
		staticFS = os.DirFS("internal/server/static")
	} else {
		subFS, err := fs.Sub(assets, "static")
		if err != nil {
			panic(err)
		}
		staticFS = subFS
	}

	mux.Handle("GET /", http.FileServerFS(staticFS))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /api/auth/status", s.authStatus)
	mux.HandleFunc("POST /api/setup", s.setupAuth)
	mux.HandleFunc("POST /api/login", s.login)

	mux.HandleFunc("POST /api/logout", s.authMiddleware(s.logout))
	mux.HandleFunc("POST /api/change-password", s.authMiddleware(s.changePassword))
	mux.HandleFunc("GET /api/entries", s.authMiddleware(s.readEntries))
	mux.HandleFunc("GET /api/files", s.authMiddleware(s.serveFile))
	mux.HandleFunc("POST /api/download-zip", s.authMiddleware(s.downloadZip))
	return s.loggingMiddleware(s.recoveryMiddleware(mux))
}

func translateError(w http.ResponseWriter, r *http.Request, err error) {
	setRequestError(r, err)
	switch {
	case errors.Is(err, fs.ErrInvalid), strings.Contains(err.Error(), "path escapes from parent"):
		http.Error(w, "Bad Request", http.StatusBadRequest)
	case errors.Is(err, fs.ErrPermission):
		http.Error(w, "Forbidden", http.StatusForbidden)
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, "Not Found", http.StatusNotFound)
	default:
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (s *Server) readEntries(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("path")
	query := r.URL.Query().Get("q")
	opts := storage.SortOptions{
		Field: r.URL.Query().Get("sort"),
		Order: r.URL.Query().Get("order"),
	}

	switch opts.Field {
	case "", "name", "mod_time":
	default:
		http.Error(w, "invalid sort parameter", http.StatusBadRequest)
		return
	}

	switch opts.Order {
	case "", "asc", "desc":
	default:
		http.Error(w, "invalid order parameter", http.StatusBadRequest)
		return
	}

	var (
		entries []storage.Entry
		err     error
	)
	if query != "" {
		entries, err = s.storage.SearchEntries(r.Context(), target, query, opts)
	} else {
		entries, err = s.storage.GetAllEntries(target, opts)
	}
	if err != nil {
		translateError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(entries); err != nil {
		setRequestError(r, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) serveFile(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("path")
	stream, info, err := s.storage.OpenFile(target)
	if err != nil {
		translateError(w, r, err)
		return
	}
	defer stream.Close()

	dispType := "attachment"
	if r.URL.Query().Get("inline") == "true" {
		if r.Header.Get("Sec-Fetch-Dest") == "document" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		dispType = "inline"
		w.Header().Set("Content-Security-Policy", "script-src 'none'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
	}

	disposition := mime.FormatMediaType(
		dispType,
		map[string]string{"filename": info.Name()},
	)
	if disposition == "" {
		disposition = dispType
	}
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, info.Name(), info.ModTime(), stream)
}

type zipResponseWriter struct {
	w           http.ResponseWriter
	filename    string
	wroteHeader bool
}

func (z *zipResponseWriter) Write(p []byte) (int, error) {
	if !z.wroteHeader {
		z.w.Header().Set("Content-Type", "application/zip")
		disposition := mime.FormatMediaType("attachment", map[string]string{"filename": z.filename})
		if disposition == "" {
			disposition = "attachment"
		}
		z.w.Header().Set("Content-Disposition", disposition)
		z.wroteHeader = true
	}
	return z.w.Write(p)
}

func (s *Server) downloadZip(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	if err := r.ParseForm(); err != nil {
		setRequestError(r, err)
		http.Error(w, "invalid form body", http.StatusBadRequest)
		return
	}

	paths := r.PostForm["paths"]
	setRequestPaths(r, paths)

	zw := &zipResponseWriter{w: w}
	onReady := func(filename string) {
		zw.filename = filename
	}

	if err := s.storage.WriteZip(r.Context(), paths, zw, onReady); err != nil {
		if !zw.wroteHeader {
			translateError(w, r, err)
			return
		}
		setRequestError(r, err)
	}
}
