package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"mygo/internal/config"
)

func TestLoad(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}

	tests := []struct {
		name        string
		envRoot     string
		envLog      string
		wantRootDir string
		wantLogPath string
	}{
		{
			name:        "env set with absolute path returns as is",
			envRoot:     filepath.Join(cwd, "mygo"),
			envLog:      filepath.Join(cwd, "mygo.log"),
			wantRootDir: filepath.Join(cwd, "mygo"),
			wantLogPath: filepath.Join(cwd, "mygo.log"),
		},
		{
			name:        "env set with relative path converts to absolute",
			envRoot:     "relative/root",
			envLog:      "relative/log",
			wantRootDir: filepath.Join(cwd, "relative", "root"),
			wantLogPath: filepath.Join(cwd, "relative", "log"),
		},
		{
			name:        "env not set defaults to cwd and cache directory",
			envRoot:     "",
			envLog:      "",
			wantRootDir: cwd,
			wantLogPath: filepath.Join(cacheDir, "mygo", "mygo.log"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MYGO_ROOT_DIR", tt.envRoot)
			t.Setenv("MYGO_LOG_FILE", tt.envLog)
			got, err := config.Load([]string{})
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if got.RootDir != tt.wantRootDir {
				t.Errorf("RootDir = %q, want %q", got.RootDir, tt.wantRootDir)
			}
			if got.LogPath != tt.wantLogPath {
				t.Errorf("LogPath = %q, want %q", got.LogPath, tt.wantLogPath)
			}
		})
	}
}
