//go:build !windows

package agent

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// commandRunner runs one of the system's own tools and gives back what it
// printed. Tests pass a stand-in to read a Mac's tools on any computer.
type commandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

func readMachineFacts(ctx context.Context) machineFacts {
	return readMachineFactsOn(ctx, runtime.GOOS, runCommand)
}

func readMachineFactsOn(ctx context.Context, goos string, run commandRunner) machineFacts {
	var facts machineFacts
	switch goos {
	case "linux":
		if raw, err := os.ReadFile("/etc/os-release"); err == nil {
			facts.OS = parseOSRelease(string(raw))
		}
		if raw, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			facts.CPU = parseCPUInfo(string(raw))
		}
		if raw, err := os.ReadFile("/proc/stat"); err == nil {
			facts.Booted = parseLinuxBootTime(string(raw))
		}
	case "darwin":
		if raw, err := run(ctx, "/usr/bin/sw_vers", "-productVersion"); err == nil {
			if version := strings.TrimSpace(string(raw)); version != "" {
				facts.OS = "macOS " + version
			}
		}
		if raw, err := run(ctx, "/usr/sbin/sysctl", "-n", "machdep.cpu.brand_string"); err == nil {
			facts.CPU = tidyName(string(raw))
		}
		if raw, err := run(ctx, "/usr/sbin/sysctl", "-n", "kern.boottime"); err == nil {
			facts.Booted = parseDarwinBootTime(string(raw))
		}
	}
	return facts
}
