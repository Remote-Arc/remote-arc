//go:build !windows

package codingagent

import (
	"os/exec"
	"syscall"
	"time"
)

// prepare starts the agent in a process group of its own, so stopping it
// stops the commands it started too.
func prepare(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func terminateTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if syscall.Kill(-cmd.Process.Pid, 0) != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
	}
	endTree(cmd.Process.Pid)
}

// endTree ends an agent that prepare started, by the number of its process.
func endTree(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	time.Sleep(300 * time.Millisecond)
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
