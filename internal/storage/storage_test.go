package storage_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"mygo/internal/storage"
	"mygo/internal/testutil"
)

func TestGetAllEntries(t *testing.T) {
	baseTime := time.Date(2026, 11, 17, 13, 37, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)
	wantRoot := testutil.WantEntries(fixtures, ".")
	wantDocs := testutil.WantEntries(fixtures, "Docs")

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
			path:    "Docs/paper.pdf",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "Docs/../../",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := st.GetAllEntries(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetAllEntries(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if !tt.wantErr && !testutil.SameEntrySet(got, tt.want) {
				t.Errorf("GetAllEntries(%q) \n[got]\n%+v \n[want]\n%+v", tt.path, got, tt.want)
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
			path:    "Docs",
			wantErr: true,
		},
		{
			name:    "cannot open root",
			path:    "/",
			wantErr: true,
		},
		{
			name:    "missing file",
			path:    "Docs/missing-file.txt",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "Docs/../../no.txt",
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
				t.Errorf("name = %q, want %q", info.Name(), tt.wantFixture.Name)
			}
			if info.Size() != tt.wantFixture.Size {
				t.Errorf("size() = %v, want %v", info.Size(), tt.wantFixture.Size)
			}
			if !info.ModTime().Equal(tt.wantFixture.ModTime) {
				t.Errorf("mtime() = %v, want %v", info.ModTime(), tt.wantFixture.ModTime)
			}

			gotBytes, err := io.ReadAll(stream)
			if err != nil {
				t.Fatalf("failed to read stream: %v", err)
			}
			if string(gotBytes) != tt.wantFixture.Content {
				t.Errorf("content = %q, want %q", string(gotBytes), tt.wantFixture.Content)
			}
		})
	}
}

func TestPathTraversals(t *testing.T) {
	outsideDir := t.TempDir()
	secretPath := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(secretPath, []byte("SECRET"), 0644); err != nil {
		t.Fatal(err)
	}

	rootDir := t.TempDir()
	safePath := filepath.Join(rootDir, "safe.txt")
	if err := os.WriteFile(safePath, []byte("SAFE"), 0644); err != nil {
		t.Fatal(err)
	}

	symlinks := map[string]string{
		"escape_abs_file": secretPath,
		"escape_rel_file": filepath.Join("..", filepath.Base(outsideDir), "secret.txt"),
		"escape_dir":      outsideDir,
		"safe":            "safe.txt",
	}

	for name, target := range symlinks {
		if err := os.Symlink(target, filepath.Join(rootDir, name)); err != nil {
			t.Skipf("skip symlink test: %v", err)
		}
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	st := storage.New(root.FS())

	t.Run("block external file symlink via OpenFile", func(t *testing.T) {
		for _, name := range []string{"escape_abs_file", "escape_rel_file"} {
			if stream, _, err := st.OpenFile(name); err == nil {
				stream.Close()
				t.Errorf("OpenFile(%q) succeeded, want error blocking symlink escape", name)
			}
		}
	})

	t.Run("block external dir symlink via GetAllEntries", func(t *testing.T) {
		entries, err := st.GetAllEntries("escape_dir")
		if runtime.GOOS != "windows" && err == nil {
			t.Errorf("GetAllEntries(\"escape_dir\") succeeded, want error blocking symlink escape")
		}
		if len(entries) > 0 {
			t.Errorf("GetAllEntries(\"escape_dir\") leaked external entries: %+v", entries)
		}
	})

	t.Run("allow internal symlink within root", func(t *testing.T) {
		rc, _, err := st.OpenFile("safe")
		if err != nil {
			t.Fatalf("OpenFile(\"safe\") failed: %v", err)
		}
		rc.Close()
	})
}

func TestPermissionDenied(t *testing.T) {
	st := storage.New(testutil.ErrFS{Err: fs.ErrPermission})

	if _, _, err := st.OpenFile("file.txt"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Openfile() error = %v, want fs.ErrPermission", err)
	}
	if _, err := st.GetAllEntries("dir"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("GetAllEntries() error = %v, want fs.ErrPermission", err)
	}
}
