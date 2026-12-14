//go:build !windows

package systempower

// commandEnv is every command's whole environment: system paths and English
// messages, which checkPassword reads.
var commandEnv = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=C", "LC_ALL=C"}
