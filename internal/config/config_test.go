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

	tests := []struct {
		name     string
		envValue string
		want     string
	}{
		{
			name:     "env set with absolute path returns as is",
			envValue: filepath.Join(cwd, "mygo"),
			want:     filepath.Join(cwd, "mygo"),
		},
		{
			name:     "env set with relative path converts to absolute",
			envValue: "relative/path",
			want:     filepath.Join(cwd, "relative/path"),
		},
		{
			name:     "env not set defaults to cwd",
			envValue: "",
			want:     cwd,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("MYGO_ROOT_DIR", tt.envValue)
			got, err := config.Load()
			if err != nil {
				t.Fatal(err)
			}
			if got.RootDir != tt.want {
				t.Errorf("Load() = %v, want %v", got.RootDir, tt.want)
			}
		})
	}
}
