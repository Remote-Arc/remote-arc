//go:build !windows

package lifeline

import (
	"os/exec"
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

// It is one process, however many there are to hold. A signal to all of a session,
// as a closed terminal sends, does not end it, and where it was killed the next
// thing to hold brings another, for all of them.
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
	// Until the Agent has its end: the last of its threads holds the pipe open until then.
	for limit := time.Now().Add(10 * time.Second); syscall.Kill(first, 0) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("it runs on")
		}
	}
	all = append(all, a.starts()...)
	if again := a.waiting(); again == 0 || again == first {
		t.Fatalf("nobody took its place: %d", again)
	}
	a.killed()
	ended(t, all)
}
