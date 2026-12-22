//go:build !windows

package policy

import "path/filepath"

func canonicalExisting(path string) (string, error) { return filepath.EvalSymlinks(path) }

// spelled returns the path to open. Nothing is folded here, so it is the checked one.
func spelled(real, _ string) string { return real }
