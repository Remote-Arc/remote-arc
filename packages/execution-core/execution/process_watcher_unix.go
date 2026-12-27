//go:build !windows

package execution

import (
	"errors"
	"net"
	"os/exec"
	"syscall"
	"time"
)

func listenForAgent(socket string) (net.Listener, error) { return net.Listen("unix", socket) }

func nobodyListens(e error) bool { return errors.Is(e, syscall.ECONNREFUSED) }

// apart gives a watcher a session of its own: launchd stops a service's whole
// process group with the service, and a terminal its session.
func apart(cmd *exec.Cmd) []*exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return []*exec.Cmd{cmd}
}

// holdTree is for Windows. Here the command has a process group, which the Agent
// ends if the watcher cannot (endLeft).
func holdTree() (letGo func(), err error) { return func() {}, nil }

// endLeft ends the command that a watcher left when it was killed itself. pid also
// names its process group, which nothing else can have while anything in it runs.
func endLeft(pid int) {
	if pid <= 1 || syscall.Kill(-pid, syscall.SIGTERM) != nil {
		return
	}
	time.Sleep(300 * time.Millisecond)
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}

// encodeOutput is for Windows, whose consoles have code pages.
func encodeOutput(string) []byte { return nil }
