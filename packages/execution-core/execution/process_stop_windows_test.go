package execution

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The time limit ends the program a command started, not only cmd.exe: one left
// running would go on working on the user's files.
func TestTheTimeLimitEndsWhatTheCommandStartedOnWindows(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	result, e := p.Run(context.Background(), "cmd /d /c "+helper(t, "pid"), "", 5000)
	if e != nil || result["timed_out"] != true {
		t.Fatalf("%v %v", result, e)
	}
	pid, e := strconv.Atoi(strings.TrimSpace(result["stdout"].(string)))
	if e != nil {
		t.Fatalf("the program did not say which it is: %v", result)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		left, e := os.FindProcess(pid) // fails on Windows once the program is gone
		if e != nil {
			return
		}
		left.Release()
		if time.Now().After(end) {
			t.Fatalf("program %d still runs", pid)
		}
	}
}
