package storage_test

import (
	"io"
	"slices"
	"testing"
	"time"

	"mygo/internal/storage"
	"mygo/internal/testutil"
)

func TestGetAllEntries(t *testing.T) {
	baseTime := time.Date(2026, 11, 17, 13, 37, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)
	wantRoot := testutil.WantEntries(fixtures, "Docs", "images", "never-open-this", "README.md")
	wantDocs := testutil.WantEntries(fixtures, "Docs/paper.pdf", "Docs/presentation.ppt")

	tests := []struct {
		name    string
		path    string
		want    []storage.Entry
		wantErr bool
	}{
		{
			name: "root with empty string",
			path: "",
			want: wantRoot,
		},
		{
			name: "root with slash",
			path: "/",
			want: wantRoot,
		},
		{
			name: "root with dot",
			path: ".",
			want: wantRoot,
		},
		{
			name: "subdirectory",
			path: "Docs",
			want: wantDocs,
		},
		{
			name:    "does not exist",
			path:    "not-a-path",
			wantErr: true,
		},
		{
			name:    "not a directory",
			path:    "docs/paper.pdf",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "docs/../../",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := st.GetAllEntries(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetAllEntries(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if !tt.wantErr && !slices.Equal(got, tt.want) {
				t.Errorf("GetAllEntries(%q) = %+v, want %+v", tt.path, got, tt.want)
			}
		})
	}
}

func TestOpenFile(t *testing.T) {
	baseTime := time.Date(2026, 11, 17, 21, 11, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)

	tests := []struct {
		name        string
		path        string
		wantFixture testutil.Fixture
		wantErr     bool
	}{
		{
			name:        "open regular file",
			path:        "Docs/paper.pdf",
			wantFixture: fixtures["Docs/paper.pdf"],
		},
		{
			name:        "trimmed leading and trailing slashes",
			path:        "/README.md/",
			wantFixture: fixtures["README.md"],
		},
		{
			name:    "reject directory",
			path:    "docs",
			wantErr: true,
		},
		{
			name:    "cannot open root",
			path:    "/",
			wantErr: true,
		},
		{
			name:    "missing file",
			path:    "docs/missing-file.txt",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "docs/../../no.txt",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stream, info, err := st.OpenFile(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("OpenFile(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			defer stream.Close()

			if info.Name() != tt.wantFixture.Name {
				t.Errorf("info.Name() = %q, want %q", info.Name(), tt.wantFixture.Name)
			}
			if info.Size() != tt.wantFixture.Size {
				t.Errorf("info.Size() = %v, want %v", info.Size(), tt.wantFixture.Size)
			}
			if !info.ModTime().Equal(tt.wantFixture.ModTime) {
				t.Errorf("info.ModTime() = %v, want %v", info.ModTime(), tt.wantFixture.ModTime)
			}

			gotBytes, err := io.ReadAll(stream)
			if err != nil {
				t.Fatalf("Failed to read stream: %v", err)
			}
			if string(gotBytes) != tt.wantFixture.Content {
				t.Errorf("content = %q, want %q", string(gotBytes), tt.wantFixture.Content)
			}
		})
	}
}
