package storage_test

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"mygo/internal/storage"
)

type TestFile struct {
	path    string
	content string
	mtime   time.Time
}

func (tf *TestFile) writeTestFile(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(tf.path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tf.path, []byte(tf.content), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tf.path, tf.mtime, tf.mtime); err != nil {
		t.Fatal(err)
	}
}

func TestGetAllEntries(t *testing.T) {
	rootDir := t.TempDir()
	mtime := time.Date(2026, 11, 17, 13, 37, 0, 0, time.Local)
	wantTime := mtime.UTC().Format(time.RFC3339)
	testFiles := []TestFile{
		{
			path:    filepath.Join(rootDir, "README.md"),
			content: "Temp Root",
			mtime:   mtime,
		},
		{
			path:    filepath.Join(rootDir, "never-open-this"),
			content: "Nothing",
			mtime:   mtime,
		},
		{
			path:    filepath.Join(rootDir, "Docs", "paper.pdf"),
			content: "My Paper",
			mtime:   mtime,
		},
		{
			path:    filepath.Join(rootDir, "Docs", "presentation.ppt"),
			content: "Noooo",
			mtime:   mtime,
		},
		{
			path:    filepath.Join(rootDir, "images", "image.png"),
			content: "Simple image",
			mtime:   mtime,
		},
	}

	for _, tf := range testFiles {
		tf.writeTestFile(t)
	}
	if err := os.Chtimes(filepath.Join(rootDir, "Docs"), mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(rootDir, "images"), mtime, mtime); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	s := storage.New(root.FS())
	t.Cleanup(func() {
		root.Close()
	})

	wantRoot := []storage.Entry{
		{IsDir: true, Name: "Docs", NormalizedName: "docs", Size: 0, ModTime: wantTime},
		{IsDir: true, Name: "images", NormalizedName: "images", Size: 0, ModTime: wantTime},
		{IsDir: false, Name: "never-open-this", NormalizedName: "never-open-this", Size: 7, ModTime: wantTime},
		{IsDir: false, Name: "README.md", NormalizedName: "readme.md", Size: 9, ModTime: wantTime},
	}
	wantDocs := []storage.Entry{
		{IsDir: false, Name: "paper.pdf", NormalizedName: "paper.pdf", Size: 8, ModTime: wantTime},
		{IsDir: false, Name: "presentation.ppt", NormalizedName: "presentation.ppt", Size: 5, ModTime: wantTime},
	}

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
			got, err := s.GetAllEntries(tt.path)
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
	rootDir := t.TempDir()
	mtime := time.Date(2026, 11, 17, 21, 11, 0, 0, time.Local)
	testFile := TestFile{
		path:    filepath.Join(rootDir, "docs", "README.md"),
		content: "read me",
		mtime:   mtime,
	}
	testFile.writeTestFile(t)
	if err := os.Chtimes(filepath.Join(rootDir, "docs"), mtime, mtime); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	s := storage.New(root.FS())
	t.Cleanup(func() {
		root.Close()
	})

	tests := []struct {
		name        string
		path        string
		wantContent string
		wantName    string
		wantSize    int64
		wantModtime time.Time
		wantErr     bool
	}{
		{
			name:        "open regular file",
			path:        "docs/README.md",
			wantContent: "read me",
			wantName:    "README.md",
			wantSize:    7,
			wantModtime: mtime,
		},
		{
			name:        "trimmed leading and trailing slashes",
			path:        "/docs/README.md/",
			wantContent: "read me",
			wantName:    "README.md",
			wantSize:    7,
			wantModtime: mtime,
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
			stream, info, err := s.OpenFile(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("OpenFile(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			defer stream.Close()

			if info.Name() != tt.wantName {
				t.Errorf("info.Name() = %q, want %q", info.Name(), tt.wantName)
			}
			if info.Size() != tt.wantSize {
				t.Errorf("info.Size() = %v, want %v", info.Size(), tt.wantSize)
			}
			if !info.ModTime().Equal(tt.wantModtime) {
				t.Errorf("info.ModTime() = %v, want %v", info.ModTime(), tt.wantModtime)
			}

			gotBytes, err := io.ReadAll(stream)
			if err != nil {
				t.Fatalf("Failed to read stream: %v", err)
			}
			if string(gotBytes) != tt.wantContent {
				t.Errorf("content = %q, want %q", string(gotBytes), tt.wantContent)
			}
		})
	}
}
