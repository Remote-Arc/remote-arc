package execution

import (
	"context"
	"os/exec"
	"runtime"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/kept"
)

// removeAndStay deletes a file at once and then runs on.
func removeAndStay(name string) string {
	if runtime.GOOS == "windows" {
		return "del /q " + name + " && ping -n 60 127.0.0.1 >nul"
	}
	return "rm " + name + " && sleep 60"
}

// A command can pass its time limit and not have ended when the AI is answered. What
// it deleted is known once it has.
func TestACommandThatDoesNotStopInTimeSaysLaterWhatItDeleted(t *testing.T) {
	release := holdStop(t)
	defer release()
	d := newDesk(t)
	d.put("w/plan.md")
	// The file is gone by the time the limit starts, however long that took.
	call := callOnceUp(t, 2*StopReplyMargin+time.Second, func(*exec.Cmd) bool { return len(d.there("w/plan.md")) == 0 })
	r, err := d.core.Call(call, "start_process", map[string]any{"command": removeAndStay("plan.md"), "cwd": d.path("w"), "timeout_ms": 100.0}, d.policy)
	if err != nil {
		t.Fatal(err)
	}
	result := payload(t, r)
	id, _ := result["process_id"].(string)
	if id == "" || result["deleted_files"] != nil {
		t.Fatalf("while it still runs: %v", result)
	}
	release()
	later := said(t, d.must("process_status", map[string]any{"process_id": id, "wait_ms": 20000.0}))
	d.must("undo_change", map[string]any{"action_id": later["undo_id"]})
	if got := d.there("w/plan.md"); len(got) != 1 {
		t.Fatal("the file did not come back")
	}
}

// The Agent ends while the system still starts a command, which may have deleted
// something by then. The next Agent sorts that out; nothing is let go before.
func TestWhatACommandDeletedWhileTheAgentEndedIsKept(t *testing.T) {
	d := newDesk(t)
	d.put("w/plan.md")
	usual, started := startCommand, make(chan struct{})
	hold, release := holdUp(t, "the start of a command")
	defer release()
	startCommand = func(cmd *exec.Cmd) error {
		err := usual(cmd)
		for end := time.Now().Add(heldTooLong); len(d.there("w/plan.md")) > 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		}
		close(started)
		hold()
		return err
	}
	t.Cleanup(func() { startCommand = usual })
	answered := make(chan error, 1)
	go func() {
		_, err := d.core.Call(context.Background(), "start_process", map[string]any{"command": removeAndStay("plan.md"), "cwd": d.path("w")}, d.policy)
		answered <- err
	}()
	await(t, "the start of the command", started)
	ended := make(chan struct{})
	go func() { defer close(ended); d.core.Close() }()
	awaitClosing(t, d.core.Processes)
	release()
	if err := await(t, "the answer", answered); err != errCoreClosed {
		t.Fatalf("the command was answered with %v", err)
	}
	await(t, "the end of the core", ended)
	if len(d.there("w/plan.md")) != 0 {
		t.Fatal("the file is still there")
	}
	// As the next Agent finds it.
	items := kept.Open().List()
	if len(items) != 1 || items[0].Files != 1 {
		t.Fatalf("kept: %+v", items)
	}
	if back, err := kept.Open().Restore(items[0].ID); err != nil || back.Files != 1 || len(d.there("w/plan.md")) != 1 {
		t.Fatalf("put back: %+v %v", back, err)
	}
}
