//go:build !linux && !darwin && !windows

package agent

func listDisks() []diskUsage { return nil }
