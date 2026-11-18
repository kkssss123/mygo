package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mygo/internal/storage"
)

type Fixture struct {
	IsDir   bool
	Path    string
	Name    string
	Content string
	Size    int64
	ModTime time.Time
}

func (f Fixture) toEntry() storage.Entry {
	return storage.Entry{
		IsDir:          f.IsDir,
		Name:           f.Name,
		NormalizedName: strings.ToLower(f.Name),
		Size:           f.Size,
		ModTime:        f.ModTime.UTC().Format(time.RFC3339),
	}
}

func getFixtures(baseTime time.Time) map[string]Fixture {
	fixtures := map[string]Fixture{
		"README.md":             {IsDir: false, Content: "Temp Root", ModTime: baseTime},
		"never-open-this":       {IsDir: false, Content: "Nothing", ModTime: baseTime.Add(1 * time.Hour)},
		"Docs":                  {IsDir: true, ModTime: baseTime.Add(2 * time.Hour)},
		"Docs/paper.pdf":        {IsDir: false, Content: "My Paper", ModTime: baseTime.Add(3 * time.Hour)},
		"Docs/presentation.ppt": {IsDir: false, Content: "Noooo", ModTime: baseTime.Add(4 * time.Hour)},
		"images":                {IsDir: true, ModTime: baseTime.Add(5 * time.Hour)},
		"images/image.png":      {IsDir: false, Content: "Simple image", ModTime: baseTime.Add(6 * time.Hour)},
	}

	for path, f := range fixtures {
		f.Path = path
		f.Name = filepath.Base(path)
		if !f.IsDir {
			f.Size = int64(len(f.Content))
		}
		fixtures[path] = f
	}
	return fixtures
}

func SetupTestStorage(t *testing.T, baseTime time.Time) (*storage.Storage, map[string]Fixture) {
	t.Helper()
	rootDir := t.TempDir()

	fixtures := getFixtures(baseTime)
	for _, f := range fixtures {
		fullPath := filepath.Join(rootDir, f.Path)
		if f.IsDir {
			if err := os.MkdirAll(fullPath, 0755); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fullPath, []byte(f.Content), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, f := range fixtures {
		fullPath := filepath.Join(rootDir, f.Path)
		if err := os.Chtimes(fullPath, f.ModTime, f.ModTime); err != nil {
			t.Fatal(err)
		}
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		root.Close()
	})

	return storage.New(root.FS()), fixtures
}

func WantEntries(fixtures map[string]Fixture, paths ...string) []storage.Entry {
	entries := make([]storage.Entry, 0, len(paths))
	for _, p := range paths {
		entries = append(entries, fixtures[p].toEntry())
	}
	return entries
}
