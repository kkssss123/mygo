package config

import (
	"os"
	"path/filepath"
)

func Load() (string, error) {
	root := os.Getenv("MYGO_ROOT")
	if !filepath.IsAbs(root) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		root = filepath.Join(cwd, root)
	}
	return root, nil
}
