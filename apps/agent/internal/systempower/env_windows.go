//go:build windows

package systempower

// commandEnv is nil on Windows: shutdown.exe runs with the Agent's own
// environment, which Windows needs (SystemRoot among it).
var commandEnv []string
