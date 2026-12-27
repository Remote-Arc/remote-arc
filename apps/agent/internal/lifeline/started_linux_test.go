package lifeline

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// The start is a time, in hundredths of a second since the computer started:
// only that tells a program from another that has its number later.
func TestTheStartIsATime(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	up, err := os.ReadFile("/proc/uptime")
	if err != nil {
		t.Fatal(err)
	}
	now, err := strconv.ParseFloat(strings.Fields(string(up))[0], 64)
	if err != nil {
		t.Fatal(err)
	}
	boot, ticks, _ := strings.Cut(StartedAt(cmd.Process.Pid), " ")
	at, err := strconv.ParseFloat(ticks, 64)
	if err != nil || len(boot) != 36 || now-at/100 < -1 || now-at/100 > 30 {
		t.Fatalf("started at %q %q, and it is %v now", boot, ticks, now)
	}
}
