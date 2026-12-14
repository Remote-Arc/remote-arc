//go:build !darwin && !linux && !windows

package systempower

// New: this system restarts and shuts down only at the computer.
func New() Controller { return unsupported{} }
