package storage_test

import (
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
	Mtime := time.Date(2026, 11, 17, 13, 37, 0, 0, time.Local)
	wantTime := Mtime.UTC().Format(time.RFC3339)
	testFiles := []TestFile{
		{
			path:    filepath.Join(rootDir, "README.md"),
			content: "Temp Root",
			mtime:   Mtime,
		},
		{
			path:    filepath.Join(rootDir, "never-open-this"),
			content: "Nothing",
			mtime:   Mtime,
		},
		{
			path:    filepath.Join(rootDir, "Docs", "paper.pdf"),
			content: "My Paper",
			mtime:   Mtime,
		},
		{
			path:    filepath.Join(rootDir, "Docs", "presentation.ppt"),
			content: "Noooo",
			mtime:   Mtime,
		},
		{
			path:    filepath.Join(rootDir, "images", "image.png"),
			content: "Simple image",
			mtime:   Mtime,
		},
	}

	for _, tf := range testFiles {
		tf.writeTestFile(t)
	}
	if err := os.Chtimes(filepath.Join(rootDir, "Docs"), Mtime, Mtime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(rootDir, "images"), Mtime, Mtime); err != nil {
		t.Fatal(err)
	}

	root, _ := os.OpenRoot(rootDir)
	s := storage.New(root.FS())
	defer root.Close()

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
			name: "sub folder",
			path: "Docs",
			want: wantDocs,
		},
		{
			name:    "does not exist",
			path:    "not-a-path",
			wantErr: true,
		},
		{
			name:    "not a folder",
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
