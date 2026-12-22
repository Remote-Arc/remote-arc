package execution

import (
	"context"
	"runtime"
	"strings"
	"testing"
)

func TestASilentTimeoutOnAMacSpeaksOfItsPermissionWindow(t *testing.T) {
	for _, tc := range []struct {
		name, goos, stdout, stderr string
		timedOut, noted            bool
	}{
		{"silent on a Mac", "darwin", "", "", true, true},
		{"finished in time", "darwin", "", "", false, false},
		{"slow, with output", "darwin", "building", "", true, false},
		{"slow, with a warning", "darwin", "", "warning", true, false},
		{"silent on Windows", "windows", "", "", true, false},
		{"silent on Linux", "linux", "", "", true, false},
	} {
		got := notePrompt(tc.goos, map[string]any{"stdout": tc.stdout, "stderr": tc.stderr, "timed_out": tc.timedOut})
		note, _ := got["note"].(string)
		if strings.Contains(note, "permission window") != tc.noted {
			t.Errorf("%s: note %q", tc.name, note)
		}
	}
}

// A silent command may have done its work, such as sending a request, so the AI
// is never told to simply run it again.
func TestTheNoteAsksToCheckBeforeRunningAgain(t *testing.T) {
	for _, want := range []string{"only once the user says", "check what it did before", "do not answer it for them"} {
		if !strings.Contains(macPromptNote, want) {
			t.Errorf("the note does not say %q", want)
		}
	}
}

// The same through a real command that says nothing until its time is up.
func TestARunThatTimesOutSilently(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	r, e := p.Run(context.Background(), helper(t, "quiet"), "", 300)
	if e != nil || r["timed_out"] != true || r["stdout"] != "" || r["stderr"] != "" {
		t.Fatalf("run %v %v", r, e)
	}
	if _, noted := r["note"]; noted != (runtime.GOOS == "darwin") {
		t.Errorf("on %s the note is %v", runtime.GOOS, r["note"])
	}
}
