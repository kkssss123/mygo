package testutil

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kkssss123/mygo/internal/storage"
)

type ErrFS struct {
	Err error
}

func (e ErrFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: e.Err}
}

type Fixture struct {
	IsDir   bool
	Path    string
	Name    string
	Content string
	Size    int64
	ModTime time.Time
}

func (f Fixture) ToEntry() storage.Entry {
	return storage.Entry{
		IsDir:   f.IsDir,
		Name:    f.Name,
		Path:    f.Path,
		Size:    f.Size,
		ModTime: f.ModTime.UTC().Format(time.RFC3339),
	}
}

func getFixtures(baseTime time.Time) map[string]Fixture {
	fixtures := map[string]Fixture{
		"README.md":                  {IsDir: false, Content: "Temp Root", ModTime: baseTime},
		"never-open-this":            {IsDir: false, Content: "Nothing", ModTime: baseTime.Add(1 * time.Hour)},
		"Docs/paper.pdf":             {IsDir: false, Content: "My Paper", ModTime: baseTime.Add(2 * time.Hour)},
		"Docs/presentation.ppt":      {IsDir: false, Content: "Noooo", ModTime: baseTime.Add(3 * time.Hour)},
		"Docs/archive/2026/note.txt": {IsDir: false, Content: "Deep Note", ModTime: baseTime.Add(5 * time.Hour)},
		"images/image.png":           {IsDir: false, Content: "Simple image", ModTime: baseTime.Add(4 * time.Hour)},
		"images/사진/가족여행.jpg":         {IsDir: false, Content: "Family Trip", ModTime: baseTime.Add(6 * time.Hour)},
	}

	for p := range fixtures {
		for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if _, exists := fixtures[dir]; !exists {
				fixtures[dir] = Fixture{IsDir: true, ModTime: baseTime}
			}
		}
	}

	for p, f := range fixtures {
		f.Path = p
		f.Name = path.Base(p)
		if !f.IsDir {
			f.Size = int64(len(f.Content))
		}
		fixtures[p] = f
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

func WantEntries(fixtures map[string]Fixture, targetDir string) []storage.Entry {
	targetDir = storage.NormalizePath(targetDir)
	entries := make([]storage.Entry, 0)
	for p := range fixtures {
		if path.Dir(p) == targetDir {
			entries = append(entries, fixtures[p].ToEntry())
		}
	}
	return entries
}

func SameEntrySet(got, want []storage.Entry) bool {
	if len(got) != len(want) {
		return false
	}
	sortByName := func(a, b storage.Entry) int {
		return strings.Compare(a.Name, b.Name)
	}
	gotSorted := slices.Clone(got)
	wantSorted := slices.Clone(want)
	slices.SortFunc(gotSorted, sortByName)
	slices.SortFunc(wantSorted, sortByName)
	return slices.Equal(gotSorted, wantSorted)
}

func WantSortedEntries(fixtures map[string]Fixture, targetDir string, names ...string) []storage.Entry {
	targetDir = storage.NormalizePath(targetDir)
	entries := make([]storage.Entry, 0, len(names))
	for _, name := range names {
		p := name
		if targetDir != "." {
			p = path.Join(targetDir, name)
		}
		if f, exists := fixtures[p]; exists {
			entries = append(entries, f.ToEntry())
		}
	}
	return entries
}
