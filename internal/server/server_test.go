package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"mygo/internal/server"
	"mygo/internal/storage"
	"mygo/internal/testutil"
)

func TestReadEntries(t *testing.T) {
	baseTime := time.Date(2026, 11, 18, 20, 02, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)
	wantRoot := testutil.WantEntries(fixtures, "Docs", "images", "never-open-this", "README.md")
	wantDocs := testutil.WantEntries(fixtures, "Docs/paper.pdf", "Docs/presentation.ppt")

	tests := []struct {
		name        string
		pathQuery   string
		wantCode    int
		wantEntries []storage.Entry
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
			name:      "does not exist",
			pathQuery: "does-not-exist",
			wantCode:  http.StatusNotFound,
		},
	}

	srv := server.New(st)
	base := "http://localhost:8080/api/entries?path="
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := url.Parse(base + tt.pathQuery)
			if err != nil {
				t.Fatal(err)
			}
			u.RawQuery = u.Query().Encode()
			r := httptest.NewRequest(http.MethodGet, u.String(), nil)
			w := httptest.NewRecorder()

			srv.ReadEntries(w, r)

			if w.Code != tt.wantCode {
				t.Errorf("ReadEntries(%q) code = %v, want %v", tt.pathQuery, w.Code, tt.wantCode)
			}
			if w.Code != http.StatusOK {
				return
			}

			got := []storage.Entry{}
			json.NewDecoder(w.Body).Decode(&got)
			if !reflect.DeepEqual(got, tt.wantEntries) {
				t.Errorf("ReadEntries(%q) got %+v, want %+v", tt.pathQuery, got, tt.wantEntries)
			}
		})
	}
}
