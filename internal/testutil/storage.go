package testutil

import (
	"mygo/internal/storage"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func SetupTestStorage(t *testing.T, mtime time.Time) *storage.Storage {
	t.Helper()
	rootDir := t.TempDir()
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
	t.Cleanup(func() {
		root.Close()
	})

	return storage.New(root.FS())
}
