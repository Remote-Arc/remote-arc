//go:build !windows

package lifeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func inItsOwnGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// waiting is the process that waits for this Agent's end.
func (a *theAgent) waiting() int {
	a.t.Helper()
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,args=").Output()
	if err != nil {
		a.t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 3 && fields[1] == strconv.Itoa(a.cmd.Process.Pid) && fields[3] == Argument {
			pid, _ := strconv.Atoi(fields[0])
			return pid
		}
	}
	return 0
}

// another is who waits in the place of one that was killed.
func (a *theAgent) another(killed int) (pid int) {
	a.t.Helper()
	for limit := time.Now().Add(10 * time.Second); pid == 0 || pid == killed; pid = a.waiting() {
		if time.Now().After(limit) {
			a.t.Fatal("nobody took its place")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return pid
}

// It is one process, however many there are to hold. A signal to all of a session,
// as a closed terminal sends, does not end it, and where it was killed another takes
// its place, for all of them.
func TestSomebodyAlwaysWaits(t *testing.T) {
	a := newAgent(t)
	all := a.starts()
	first := a.waiting()
	all = append(all, a.starts()...)
	if first == 0 || a.waiting() != first {
		t.Fatalf("%d waited, then %d", first, a.waiting())
	}
	for _, signal := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT} {
		if err := syscall.Kill(first, signal); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if a.waiting() != first {
		t.Fatal("a signal ended it")
	}
	if group, err := syscall.Getpgid(first); err != nil || group != first {
		t.Fatalf("it is in the group %d: %v", group, err)
	}
	if err := syscall.Kill(first, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	again := a.another(first)
	all = append(all, a.starts()...)
	if a.waiting() != again {
		t.Fatalf("%d waited, then %d", again, a.waiting())
	}
	a.killed()
	ended(t, all)
}

// One that is being killed still takes what it is told: the pipe is open until the
// last of its threads is gone. Here it is stopped first, so that it is always so.
func TestWhatOneIsToldAsItIsKilledIsNotLost(t *testing.T) {
	a := newAgent(t)
	all := a.starts()
	first := a.waiting()
	if err := syscall.Kill(first, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	all = append(all, a.starts()...)
	if err := syscall.Kill(first, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	a.another(first)
	a.killed()
	ended(t, all)
}

// A program that cannot wait is not started for ever.
func TestOneThatEndsAtOnceIsTriedAFewTimes(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	starts, program := filepath.Join(t.TempDir(), "starts"), filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho >> '"+starts+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	line := New(program)
	defer line.Release()
	for i, most := range []int{shortMost, shortMost + 1} {
		cmd, _ := fake("its server")
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		line.Hold(strconv.Itoa(i), cmd.Process.Pid)
		tried := func() int { b, _ := os.ReadFile(starts); return len(b) }
		for limit := time.Now().Add(10 * time.Second); tried() < most && time.Now().Before(limit); {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(200 * time.Millisecond)
		if tried() != most {
			t.Fatalf("it was started %d times and not %d", tried(), most)
		}
	}
}
