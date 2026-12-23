//go:build !windows

package execution

// knownFolder: only Windows moves home folders without the path showing it.
func knownFolder(string) string { return "" }
