package execution

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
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

func TestMacAsksOnlyAboutItsOwnFoldersAndOtherDrives(t *testing.T) {
	const home = "/Users/alex"
	for _, tc := range []struct {
		path  string
		depth int
		asks  bool
	}{
		{"/Users/alex/Documents", 1, true},
		{"/Users/alex/Documents/Plans/budget.md", 1, true},
		{"/Users/alex/Desktop/notes.txt", 1, true},
		{"/users/alex/downloads/file.zip", 1, true}, // a Mac's disk ignores case
		{"/Volumes/Backup/photos", 1, true},

		{"/Users/alex/Projects/app/main.go", 1, false},
		{"/Users/alex/Documents-old/budget.md", 1, false},
		{"/Users/alex/Projects/Documents/budget.md", 1, false},
		{"/Users/sam/Documents/budget.md", 1, false},
		{"/tmp/Volumes/Backup", 1, false},
		{"budget.md", 1, false},
		{"", 1, false},

		// A listing opens the folders below, as deep as it was asked to go.
		{"/Users/alex", 1, false},
		{"/Users/alex", 2, true},
		{"/Users/alex/", 2, true},
		{"/Users", 2, false},
		{"/Users", 3, true},
		{"/Volumes", 1, false},
		{"/Volumes", 2, true},
		{"/", 2, false},
		{"/", 3, true},
		{"/Users/alex/Projects", 10, false},
	} {
		if got := macAsksAbout("darwin", home, tc.path, tc.depth); got != tc.asks {
			t.Errorf("a Mac asks about %q, %d deep: %v, want %v", tc.path, tc.depth, got, tc.asks)
		}
		for _, goos := range []string{"windows", "linux"} {
			if macAsksAbout(goos, home, tc.path, tc.depth) {
				t.Errorf("%s has no such window for %q", goos, tc.path)
			}
		}
	}
}

func onAMac(t *testing.T) {
	t.Helper()
	was := system
	t.Cleanup(func() { system = was })
	system = "darwin"
}

func TestWhichUnfinishedCallsMayWaitForAMac(t *testing.T) {
	onAMac(t)
	inside := filepath.Join(config.Home(), "Documents", "budget.md")
	for _, tc := range []struct {
		tool string
		args map[string]any
		may  bool
	}{
		{"read_file", map[string]any{"path": inside}, true},
		{"read_file", map[string]any{"path": "~/Documents/budget.md"}, true},
		{"read_binary_file", map[string]any{"path": inside}, true},
		{"write_file", map[string]any{"path": inside}, true},
		{"edit_block", map[string]any{"file_path": inside}, true},
		{"list_directory", map[string]any{"path": "~"}, true}, // two levels, unless told otherwise
		{"list_directory", map[string]any{"path": "~", "depth": float64(1)}, false},
		{"browse_directories", map[string]any{"path": "~"}, false},
		{"read_file", map[string]any{"path": "~/Projects/main.go"}, false},
		{"read_file", nil, false},
		// Commands have a note of their own, and nothing else opens a file.
		{"start_process", map[string]any{"path": inside}, false},
		{"get_file_info", map[string]any{"path": inside}, false},
	} {
		if got := MayWaitForMac(tc.tool, tc.args); got != tc.may {
			t.Errorf("%s %v may wait for a Mac: %v, want %v", tc.tool, tc.args, got, tc.may)
		}
	}
}

// A write that a Mac holds up keeps the ones behind it waiting. Those say why
// only when that is likely: a Mac, one of its folders, and long enough.
func TestAWriteBehindOneThatAMacHoldsUpSaysSo(t *testing.T) {
	inside, outside := filepath.Join(config.Home(), "Documents", "budget.md"), filepath.Join(config.Home(), "Projects", "main.go")
	for _, tc := range []struct {
		name, goos, held string
		after            time.Duration
		says             bool
	}{
		{"in Documents", "darwin", inside, 0, true},
		{"somewhere else", "darwin", outside, 0, false},
		{"only just begun", "darwin", inside, time.Hour, false},
		{"a holder that names no file", "darwin", "", 0, false},
		{"on Windows", "windows", inside, 0, false},
		{"on Linux", "linux", inside, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, root, p := mutationFixture(t)
			onAMac(t)
			system = tc.goos
			was := macPromptAfter
			macPromptAfter = tc.after
			t.Cleanup(func() { macPromptAfter = was })
			release, err := c.acquireMutation(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if tc.held != "" {
				c.changes(tc.held)
			}
			write := func(limit time.Duration) error {
				ctx, cancel := context.WithTimeout(context.Background(), limit)
				defer cancel()
				_, err := c.Call(ctx, "write_file", map[string]any{"path": filepath.Join(root, "next.txt"), "content": "next"}, p)
				return err
			}
			err = write(mutationReplyMargin + 50*time.Millisecond)
			want := ErrDeviceBusy.Error()
			if tc.says {
				// The Relay reads these words, in releases that are out too.
				want += " A macOS permission window may be waiting on its screen."
			}
			if !errors.Is(err, ErrDeviceBusy) || err.Error() != want {
				t.Errorf("answered %q, want %q", err, want)
			}
			release()
			if err := write(time.Minute); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The changes themselves say which file they are at, and one that names none is
// not taken for the one before.
func TestAFileChangeSaysWhichFileItIsAt(t *testing.T) {
	c, root, p := mutationFixture(t)
	target := filepath.Join(root, "plan.txt")
	for _, call := range []struct {
		tool, file string
		args       map[string]any
	}{
		{"write_file", target, map[string]any{"path": target, "content": "before"}},
		{"edit_block", target, map[string]any{"file_path": target, "old_string": "before", "new_string": "after"}},
		{"undo_last_change", "", nil},
	} {
		c.changing.Store(nil)
		if call.file == "" {
			c.changes("the one before")
		}
		if _, err := c.Call(context.Background(), call.tool, call.args, p); err != nil {
			t.Fatal(err)
		}
		at := ""
		if held := c.changing.Load(); held != nil {
			at = held.path
		}
		if at != call.file {
			t.Errorf("%s is at %q, want %q", call.tool, at, call.file)
		}
	}
}
