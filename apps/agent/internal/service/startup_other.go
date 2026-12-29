//go:build !darwin && !windows

package service

func nativeStartup(string) *Startup { return nil }
