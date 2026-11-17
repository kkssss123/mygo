package config

import (
	"os"
	"path/filepath"
)

func Load() string {
	root := os.Getenv("MYGO_ROOT")
	if !filepath.IsAbs(root) {
		cwd, err := os.Getwd()
		if err != nil {
			panic(err)
		}
		root = filepath.Join(cwd, root)
	}
	return root
}
