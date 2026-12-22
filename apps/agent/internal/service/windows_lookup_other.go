//go:build !windows

package service

func nativeWindowsLookup() WindowsLookup { return WindowsLookup{} }
