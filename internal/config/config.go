package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	RootDir string
	LogPath string
}

func Load() (Config, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}

	root := os.Getenv("MYGO_ROOT_DIR")
	if !filepath.IsAbs(root) {
		root = filepath.Join(cwd, root)
	}

	logPath := os.Getenv("MYGO_LOG_FILE")
	if logPath == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			cacheDir = os.TempDir()
		}
		logPath = filepath.Join(cacheDir, "mygo", "mygo.log")
	} else if !filepath.IsAbs(logPath) {
		logPath = filepath.Join(cwd, logPath)
	}

	return Config{
		RootDir: root,
		LogPath: logPath,
	}, nil
}
