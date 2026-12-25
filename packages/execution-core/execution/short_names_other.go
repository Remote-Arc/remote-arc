//go:build !windows

package execution

func systemLongPath(string) (string, bool) { return "", false }
