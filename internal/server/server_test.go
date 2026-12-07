package server_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kkssss123/mygo/internal/server"
	"github.com/kkssss123/mygo/internal/storage"
	"github.com/kkssss123/mygo/internal/testutil"
)

func TestReadEntries(t *testing.T) {
	baseTime := time.Date(2026, 11, 18, 20, 02, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)
	wantRoot := testutil.WantEntries(fixtures, ".")
	wantDocs := testutil.WantEntries(fixtures, "Docs")

	tests := []struct {
		name           string
		pathQuery      string
		sortQuery      string
		orderQuery     string
		wantCode       int
		wantEntries    []storage.Entry
		wantExactOrder bool
	}{
		{
			name:        "no path parameter (defaults to root)",
			pathQuery:   "",
			wantCode:    http.StatusOK,
			wantEntries: wantRoot,
		},
		{
			name:        "root directory",
			pathQuery:   "/",
			wantCode:    http.StatusOK,
			wantEntries: wantRoot,
		},
		{
			name:        "subdirectory",
			pathQuery:   "/Docs",
			wantCode:    http.StatusOK,
			wantEntries: wantDocs,
		},
		{
			name:      "escape root",
			pathQuery: "../",
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "not a directory",
			pathQuery: "Docs/paper.pdf",
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "not found",
			pathQuery: "not-found",
			wantCode:  http.StatusNotFound,
		},
		{
			name:           "sort by mod_time desc",
			pathQuery:      "/",
			sortQuery:      "mod_time",
			orderQuery:     "desc",
			wantCode:       http.StatusOK,
			wantExactOrder: true,
			wantEntries: testutil.WantSortedEntries(
				fixtures,
				".",
				"never-open-this", // baseTime + 1h
				"README.md",       // baseTime
				"images",          // baseTime
				"Docs",            // baseTime
			),
		},
		{
			name:      "reject invalid query param at sort",
			pathQuery: "/",
			sortQuery: "invalid",
			wantCode:  http.StatusBadRequest,
		},
		{
			name:       "reject invalid query param at order",
			pathQuery:  "/",
			sortQuery:  "mod_time",
			orderQuery: "invalid",
			wantCode:   http.StatusBadRequest,
		},
	}

	srv := server.New(st, nil, false)
	handler := srv.Handler()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := url.Values{}
			if tt.pathQuery != "" {
				q.Set("path", tt.pathQuery)
			}
			if tt.sortQuery != "" {
				q.Set("sort", tt.sortQuery)
			}
			if tt.orderQuery != "" {
				q.Set("order", tt.orderQuery)
			}

			target := "/api/entries"
			if encoded := q.Encode(); encoded != "" {
				target += "?" + encoded
			}

			r := httptest.NewRequest(http.MethodGet, target, nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, r)

			if w.Code != tt.wantCode {
				t.Errorf("ReadEntries(%q) code = %v, want %v", tt.pathQuery, w.Code, tt.wantCode)
			}
			if w.Code != http.StatusOK {
				return
			}

			got := []storage.Entry{}
			if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
				t.Fatalf("failed to decode response body: %v", err)
			}
			if tt.wantExactOrder {
				if !slices.Equal(got, tt.wantEntries) {
					t.Errorf("ReadEntries(%q) order mismatch\n[got]  %+v\n[want] %+v", target, got, tt.wantEntries)
				}
			} else if !testutil.SameEntrySet(got, tt.wantEntries) {
				t.Errorf("ReadEntries(%q) \n[got]\n%+v \n[want]\n%+v", tt.pathQuery, got, tt.wantEntries)
			}
		})
	}

	t.Run("searches recursively when q query parameter is provided", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/entries?q=note", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
		}

		var got []storage.Entry
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}

		want := []storage.Entry{fixtures["Docs/archive/2026/note.txt"].ToEntry()}
		if !testutil.SameEntrySet(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})

	t.Run("scopes search to path parameter", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/entries?path=images&q=note", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		var got []storage.Entry
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		if len(got) != 0 {
			t.Errorf("expected empty entries, got %+v", got)
		}
	})

	t.Run("returns 400 when search target path escapes root", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/entries?path=Docs/../../&q=note", nil)
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestServeFile(t *testing.T) {
	baseTime := time.Date(2026, 11, 20, 18, 04, 30, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)

	tests := []struct {
		name         string
		pathQuery    string
		wantRange    int // [0, WantRange)
		wantCode     int
		wantFilename string
		wantContent  string
	}{
		{
			name:         "download file",
			pathQuery:    "README.md",
			wantCode:     http.StatusOK,
			wantFilename: "README.md",
			wantContent:  fixtures["README.md"].Content,
		},
		{
			name:         "download partial content",
			pathQuery:    "/Docs/paper.pdf/",
			wantRange:    4,
			wantCode:     http.StatusPartialContent,
			wantFilename: "paper.pdf",
			wantContent:  fixtures["Docs/paper.pdf"].Content[0:4],
		},
		{
			name:      "reject directory",
			pathQuery: "Docs",
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "escape root",
			pathQuery: "Docs/../../secret.txt",
			wantCode:  http.StatusBadRequest,
		},
		{
			name:      "not found",
			pathQuery: "Docs/missing.txt",
			wantCode:  http.StatusNotFound,
		},
	}

	srv := server.New(st, nil, false)
	handler := srv.Handler()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/files?path="+url.QueryEscape(tt.pathQuery), nil)
			if tt.wantRange > 0 {
				r.Header.Set("Range", fmt.Sprintf("bytes=0-%v", tt.wantRange-1))
			}
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, r)

			if w.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d", w.Code, tt.wantCode)
			}
			if tt.wantCode != http.StatusOK && tt.wantCode != http.StatusPartialContent {
				return
			}

			mediatype, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
			if err != nil {
				t.Fatalf("invalid Content-Disposition header: %v", err)
			}
			if mediatype != "attachment" || params["filename"] != tt.wantFilename {
				t.Errorf("Content-Disposition = %q, want attachment with filename %q", w.Header().Get("Content-Disposition"), tt.wantFilename)
			}
			if w.Body.String() != tt.wantContent {
				t.Errorf("body = %q, want %q", w.Body.String(), tt.wantContent)
			}
		})
	}

	t.Run("inline mode", func(t *testing.T) {
		t.Run("allow subresource request", func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/files?path=README.md&inline=true", nil)
			r.Header.Set("Sec-Fetch-Dest", "empty")
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, r)

			if w.Code != http.StatusOK {
				t.Fatalf("code = %d, want %d", w.Code, http.StatusOK)
			}

			mediatype, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
			if err != nil {
				t.Fatalf("invalid Content-Disposition header: %v", err)
			}
			if mediatype != "inline" || params["filename"] != "README.md" {
				t.Errorf("Content-Disposition = %q, want inline with filename %q", w.Header().Get("Content-Disposition"), "README.md")
			}
			if got := w.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want %q", got, "nosniff")
			}
			if got := w.Header().Get("Content-Security-Policy"); got != "script-src 'none'; object-src 'none'" {
				t.Errorf("Content-Security-Policy = %q, want %q", got, "script-src 'none'; object-src 'none'")
			}
			if w.Body.String() != fixtures["README.md"].Content {
				t.Errorf("body = %q, want %q", w.Body.String(), fixtures["README.md"].Content)
			}
		})

		t.Run("reject direct document navigation", func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/files?path=README.md&inline=true", nil)
			r.Header.Set("Sec-Fetch-Dest", "document")
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, r)

			if w.Code != http.StatusForbidden {
				t.Fatalf("code = %d, want %d", w.Code, http.StatusForbidden)
			}
		})
	})
}

func TestStorageErrorMapping(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		endpoint string
		wantCode int
	}{
		{
			name:     "entries permission denied returns 403",
			err:      fs.ErrPermission,
			endpoint: "/api/entries?path=secret",
			wantCode: http.StatusForbidden,
		},
		{
			name:     "file permission denied returns 403",
			err:      fs.ErrPermission,
			endpoint: "/api/files?path=secret.txt",
			wantCode: http.StatusForbidden,
		},
		{
			name:     "symlink escape error returns 400",
			err:      errors.New("path escapes from parent"),
			endpoint: "/api/files?path=link",
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "unexpected storage error returns 500",
			err:      errors.New("unexpected disk failure"),
			endpoint: "/api/files?path=any.txt",
			wantCode: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := storage.New(testutil.ErrFS{Err: tt.err})
			handler := server.New(st, nil, false).Handler()

			r := httptest.NewRequest(http.MethodGet, tt.endpoint, nil)
			w := httptest.NewRecorder()

			handler.ServeHTTP(w, r)

			if w.Code != tt.wantCode {
				t.Errorf("GET %s code = %d, want %d", tt.endpoint, w.Code, tt.wantCode)
			}
		})
	}
}

func TestStaticServing(t *testing.T) {
	baseTime := time.Date(2026, 11, 27, 15, 32, 0, 0, time.Local)
	st, _ := testutil.SetupTestStorage(t, baseTime)

	tmpDir := t.TempDir()
	staticDir := filepath.Join(tmpDir, "internal", "server", "static")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Fatalf("failed to create temp static dir: %v", err)
	}

	const devHTML = "<h1>Hello, World!</h1>"
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte(devHTML), 0644); err != nil {
		t.Fatalf("failed to write temp index.html: %v", err)
	}

	t.Chdir(tmpDir)

	t.Run("dev mode serves files directly from disk", func(t *testing.T) {
		handler := server.New(st, nil, true).Handler()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, want %d", w.Code, http.StatusOK)
		}
		if w.Body.String() != devHTML {
			t.Errorf("body = %q, want %q", w.Body.String(), devHTML)
		}
	})

	t.Run("production mode serves embedded assets instead of disk", func(t *testing.T) {
		handler := server.New(st, nil, false).Handler()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		w := httptest.NewRecorder()

		handler.ServeHTTP(w, r)

		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, want %d", w.Code, http.StatusOK)
		}
		if w.Body.String() == devHTML {
			t.Errorf("expected embedded asset, but got disk dev content")
		}
	})
}
