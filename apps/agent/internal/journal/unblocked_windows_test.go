package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const selectionReport = "REMOTEARC_TEST_SELECTION_REPORT"

// selectionOutcome is what the process in the console window found.
type selectionOutcome struct {
	Problem  string
	RawHeld  bool // a plain write waited while text was selected
	OursHeld bool // so did the Agent's log
	Resumed  bool // the plain write ended with the selection
}

// The Agent's log must not wait where a plain write does. This opens a real
// console window, hidden, and selects its text as the window's own menu does.
func TestASelectionInAConsoleWindowDoesNotHoldTheAgent(t *testing.T) {
	report := filepath.Join(t.TempDir(), "report.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestSelectionInAConsoleWindow$")
	cmd.Env = append(os.Environ(), selectionReport+"="+report)
	const createNewConsole = 0x10
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNewConsole}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { defer close(ended); _ = cmd.Wait() }()
	if !closedWithin(ended, time.Minute) {
		_ = cmd.Process.Kill()
		t.Fatal("the process in the console window did not end")
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	var found selectionOutcome
	if err := json.Unmarshal(data, &found); err != nil {
		t.Fatal(err)
	}
	if found != (selectionOutcome{RawHeld: true, Resumed: true}) {
		t.Fatalf("with text selected in a console window: %+v", found)
	}
}

// TestSelectionInAConsoleWindow is the process in the window, not a test.
func TestSelectionInAConsoleWindow(t *testing.T) {
	report := os.Getenv(selectionReport)
	if report == "" {
		return
	}
	data, err := json.Marshal(selectText(filepath.Dir(report)))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(report, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func selectText(dir string) (found selectionOutcome) {
	window, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	if window == 0 {
		found.Problem = "no console window"
		return found
	}
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		found.Problem = err.Error()
		return found
	}
	defer console.Close()
	if _, err := fmt.Fprintln(console, "a line to select"); err != nil {
		found.Problem = err.Error()
		return found
	}
	const (
		wmKeyDown, wmCommand = 0x0100, 0x0111
		selectAll, escape    = 0xFFF5, 0x1B
	)
	send := syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")
	_, _, _ = send.Call(window, wmCommand, selectAll, 0)
	raw := make(chan struct{})
	go func() { defer close(raw); fmt.Fprintln(console, "a plain write") }()
	found.RawHeld = !closedWithin(raw, 2*time.Second)
	ours := make(chan struct{})
	go func() {
		defer close(ours)
		(&Journal{Dir: dir, Output: console}).Log("event", "a line of the Agent")
	}()
	found.OursHeld = !closedWithin(ours, 5*time.Second)
	_, _, _ = send.Call(window, wmKeyDown, escape, 0)
	found.Resumed = closedWithin(raw, 10*time.Second)
	return found
}

func closedWithin(done <-chan struct{}, limit time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(limit):
		return false
	}
}
