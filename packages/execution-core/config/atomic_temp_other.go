//go:build !windows

package config

import (
	"os"
	"path/filepath"
)

func atomicTemp(path string, _ os.FileMode) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(path), ".remotearc-*.tmp")
}
