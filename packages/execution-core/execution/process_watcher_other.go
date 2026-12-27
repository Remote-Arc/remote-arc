//go:build !linux

package execution

import "os/exec"

func watcherCommands(program, _ string) []*exec.Cmd {
	return apart(exec.Command(program, WatchArgument))
}

// endScope is for systemd.
func endScope(string) {}
