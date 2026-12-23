//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
)

// A broken output is an error to the Agent and no longer its end. The commands
// it runs keep the default, so `yes | head -1` still stops.
func TestOutliveOutput(t *testing.T) {
	stop := outliveOutput(&journal.Journal{Dir: t.TempDir()})
	defer stop()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	read.Close()
	defer write.Close()
	if _, err := write.WriteString("line\n"); err == nil {
		t.Fatal("a write nobody can read succeeds")
	}
	out, err := exec.Command("sh", "-c", "kill -PIPE $$; echo ignored").Output()
	state, ok := err.(*exec.ExitError)
	if !ok || strings.Contains(string(out), "ignored") {
		t.Fatalf("a command inherits the ignored signal: %q %v", out, err)
	}
	if status := state.Sys().(syscall.WaitStatus); status.Signal() != syscall.SIGPIPE {
		t.Fatalf("ended with %v", status)
	}
}
