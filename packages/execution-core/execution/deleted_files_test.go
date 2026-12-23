package execution

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/kept"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// desk is a computer with a Core, on which commands really run and delete.
type desk struct {
	t      *testing.T
	home   string
	core   *Core
	policy protocol.Policy
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("REMOTEARC_ALLOW_DESTRUCTIVE", "")
	d := &desk{t: t, home: home, core: New("full")}
	d.policy.KeepDeleted = &protocol.KeepDeleted{Enabled: true, Documents: true, Media: true, Code: true}
	t.Cleanup(d.core.Close)
	return d
}

func (d *desk) path(name string) string { return filepath.Join(d.home, filepath.FromSlash(name)) }

func (d *desk) put(names ...string) {
	d.t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(d.path(name)), 0755); err != nil {
			d.t.Fatal(err)
		}
		if err := os.WriteFile(d.path(name), []byte(name), 0644); err != nil {
			d.t.Fatal(err)
		}
	}
}

func (d *desk) there(names ...string) (found []string) {
	for _, name := range names {
		if _, err := os.Lstat(d.path(name)); err == nil {
			found = append(found, name)
		}
	}
	return found
}

func (d *desk) call(tool string, args map[string]any) (map[string]any, error) {
	d.t.Helper()
	r, err := d.core.Call(context.Background(), tool, args, d.policy)
	if err != nil {
		return nil, err
	}
	return payload(d.t, r), nil
}

func (d *desk) must(tool string, args map[string]any) map[string]any {
	d.t.Helper()
	result, err := d.call(tool, args)
	if err != nil {
		d.t.Fatalf("%s %v: %v", tool, args, err)
	}
	return result
}

// remove is a command that deletes names in the folder w.
func (d *desk) remove(names ...string) map[string]any {
	command := "rm -rf " + strings.Join(names, " ")
	if runtime.GOOS == "windows" {
		command = "del /q " + strings.ReplaceAll(strings.Join(names, " "), "/", `\`)
	}
	return map[string]any{"command": command, "cwd": d.path("w"), "timeout_ms": float64(30000)}
}

// store is what is in the store's folder.
func (d *desk) store() (names []string) {
	entries, _ := os.ReadDir(filepath.Join(d.home, ".remotearc", "deleted"))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func said(t *testing.T, result map[string]any) map[string]any {
	t.Helper()
	deleted, ok := result["deleted_files"].(map[string]any)
	if !ok {
		t.Fatalf("says nothing of deleted files: %v", result)
	}
	return deleted
}

func TestWhatACommandDeletesCanBePutBack(t *testing.T) {
	d := newDesk(t)
	d.put("w/plan.md", "w/notes.md", "w/run.log", "w/stays.md")
	result := d.must("start_process", d.remove("plan.md", "notes.md", "run.log"))
	if left := d.there("w/plan.md", "w/notes.md", "w/run.log", "w/stays.md"); !slices.Equal(left, []string{"w/stays.md"}) {
		t.Fatalf("the command did not run as it should: %v", left)
	}
	deleted := said(t, result)
	if deleted["kept"] != 2.0 || deleted["not_kept"] != 1.0 || !strings.Contains(deleted["note"].(string), "2 deleted files (1 KB) can be put back for 7 days") {
		t.Fatalf("said: %v", deleted)
	}
	restored := d.must("undo_change", map[string]any{"action_id": deleted["undo_id"]})
	if restored["files"] != 2.0 || len(d.there("w/plan.md", "w/notes.md")) != 2 {
		t.Fatalf("restored: %v", restored)
	}
	if _, err := d.call("undo_change", map[string]any{"action_id": deleted["undo_id"]}); err == nil {
		t.Fatal("restored twice")
	}
}

func TestACommandThatDeletesNothingSaysNothing(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md")
	for _, args := range []map[string]any{
		{"command": "echo hello"},
		d.remove("none.md"),
	} {
		if result := d.must("start_process", args); result["deleted_files"] != nil {
			t.Errorf("%v: %v", args, result)
		}
	}
	// It may also fail to delete what it names.
	deletes, err := d.core.keepDeletes(context.Background(), "rm "+filepath.ToSlash(d.path("w/a.md")), "", d.policy)
	if err != nil || deletes == nil {
		t.Fatalf("%v %v", deletes, err)
	}
	if result := deletes.follow(map[string]any{}); result["deleted_files"] != nil {
		t.Errorf("nothing was deleted: %v", result)
	}
	// Turned off, or a Relay that does not know of it.
	for _, choice := range []*protocol.KeepDeleted{nil, {Documents: true}} {
		d.policy.KeepDeleted = choice
		d.put("w/b.md")
		if result := d.must("start_process", d.remove("b.md")); result["deleted_files"] != nil {
			t.Errorf("%+v: %v", choice, result)
		}
	}
}

func TestABackgroundTaskSaysWhatItDeletedWhenItHasEnded(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md")
	args := d.remove("a.md")
	args["background"] = true
	started := d.must("start_process", args)
	if started["deleted_files"] != nil {
		t.Fatalf("said too early: %v", started)
	}
	id := map[string]any{"process_id": started["process_id"], "wait_ms": 30000.0}
	deleted := said(t, d.must("process_status", id))
	if deleted["kept"] != 1.0 {
		t.Fatalf("said: %v", deleted)
	}
	for _, tool := range []string{"process_output", "stop_process"} {
		if again := said(t, d.must(tool, id)); again["undo_id"] != deleted["undo_id"] {
			t.Errorf("%s: %v", tool, again)
		}
	}
	if restored := d.must("undo_last_change", nil); restored["files"] != 1.0 {
		t.Fatalf("restored: %v", restored)
	}
	// A second one does not take away what the first has to say.
	args["process_id"] = nil
	d.must("process_status", map[string]any{"process_id": d.must("start_process", args)["process_id"], "wait_ms": 30000.0})
	if said(t, d.must("process_status", id))["undo_id"] != deleted["undo_id"] {
		t.Error("the first task's result is forgotten")
	}
}

func TestATaskThatStillRunsKeepsNobodyWaiting(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md")
	args := d.remove("a.md")
	pause := "sleep 60 && "
	if runtime.GOOS == "windows" {
		pause = "ping -n 60 127.0.0.1 >nul && "
	}
	args["command"], args["background"] = pause+args["command"].(string), true
	id := map[string]any{"process_id": d.must("start_process", args)["process_id"]}
	began := time.Now()
	if status := d.must("process_status", id); status["status"] != "running" || status["deleted_files"] != nil || time.Since(began) > 30*time.Second {
		t.Fatalf("after %v: %v", time.Since(began), status)
	}
	if stopped := d.must("stop_process", id); stopped["deleted_files"] != nil || len(d.there("w/a.md")) != 1 {
		t.Fatalf("stopped before it deleted anything: %v", stopped)
	}
}

func TestAStoreThatCannotBeUsed(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md", ".remotearc/deleted")
	deleted := said(t, d.must("start_process", d.remove("a.md")))
	if deleted["kept"] != 0.0 || !strings.Contains(deleted["note"].(string), "gone for good") || len(d.there("w/a.md")) != 0 {
		t.Fatalf("said: %v", deleted)
	}
}

func TestTheStoreIsTidiedAfterADelete(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md", ".remotearc/deleted/gone-del-1-a")
	d.must("start_process", d.remove("a.md"))
	d.core.Close()
	if left := d.store(); len(left) != 1 || left[0] == "gone-del-1-a" {
		t.Fatalf("in the store: %v", left)
	}
}

func TestTheLastChangeIsAnEditOrADelete(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md", "w/b.md")
	edit := func(text string) {
		d.must("write_file", map[string]any{"path": d.path("w/a.md"), "content": text})
		time.Sleep(5 * time.Millisecond) // edits are dated by the millisecond
	}
	edit("one")
	d.must("start_process", d.remove("b.md"))
	time.Sleep(5 * time.Millisecond)
	edit("two")
	read := func() string { b, _ := os.ReadFile(d.path("w/a.md")); return string(b) }
	d.must("undo_last_change", nil)
	if read() != "one" || len(d.there("w/b.md")) != 0 {
		t.Fatalf("the edit was the last: %q", read())
	}
	d.must("undo_last_change", nil)
	if read() != "one" || len(d.there("w/b.md")) != 1 {
		t.Fatalf("then the delete: %q", read())
	}
	d.must("undo_last_change", nil)
	if read() != "w/a.md" {
		t.Fatalf("then the first edit: %q", read())
	}
	// Undo for edits is a switch of its own.
	off := false
	d.policy.UndoEnabled = &off
	if _, err := d.call("undo_last_change", nil); err == nil {
		t.Fatal("undid an edit with Undo turned off")
	}
	d.must("start_process", d.remove("b.md"))
	d.must("undo_last_change", nil)
	if len(d.there("w/b.md")) != 1 {
		t.Fatal("the delete stays gone while Undo for edits is off")
	}
}

func TestAnAIPutsBackOnlyWhatIsInTrustedFolders(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md", "other/x.md")
	deleted := said(t, d.must("start_process", d.remove("a.md")))
	d.policy.WorkspaceRoots = []string{d.path("other")}
	if _, err := d.call("undo_change", map[string]any{"action_id": deleted["undo_id"]}); err == nil {
		t.Fatal("put back outside the trusted folders")
	}
	if _, err := d.call("undo_last_change", nil); err == nil {
		t.Fatal("put back the last outside the trusted folders")
	}
	// The last that the AI may put back is not always the last.
	d.put("other/y.md")
	d.policy.WorkspaceRoots = nil
	args := d.remove(d.path("other/y.md"))
	d.must("start_process", args)
	d.put("w/b.md")
	d.must("start_process", d.remove("b.md"))
	d.policy.WorkspaceRoots = []string{d.path("other")}
	d.must("undo_last_change", nil)
	if left := d.there("other/y.md", "w/b.md"); !slices.Equal(left, []string{"other/y.md"}) {
		t.Fatalf("put back: %v", left)
	}
	// The owner may put back any, from the Dashboard.
	list, err := d.core.OwnerDeletedFiles(context.Background(), "list_deleted_files", nil)
	if err != nil || len(payload(t, protocol.TextResult(list))["items"].([]any)) != 2 {
		t.Fatalf("list: %v %v", list, err)
	}
	if _, err := d.core.OwnerDeletedFiles(context.Background(), "restore_deleted_files", map[string]any{"id": deleted["undo_id"]}); err != nil || len(d.there("w/a.md")) != 1 {
		t.Fatalf("the owner's restore: %v", err)
	}
	d.policy.WorkspaceRoots = nil
	d.must("start_process", d.remove("a.md"))
	emptied, err := d.core.OwnerDeletedFiles(context.Background(), "empty_deleted_files", nil)
	if err != nil || payload(t, protocol.TextResult(emptied))["files"] != 2.0 {
		t.Fatalf("emptied: %v %v", emptied, err)
	}
	for _, tool := range []string{"list_deleted_files", "restore_deleted_files", "empty_deleted_files"} {
		if _, err := d.call(tool, map[string]any{"id": "del-1"}); err == nil {
			t.Errorf("an AI on this computer reaches %s", tool)
		}
	}
}

// Safe mode is a hard cap set on this computer: not even the owner's page changes
// anything on its disk. Looking changes nothing.
func TestSafeModeOnlyListsDeletedFiles(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md")
	id := said(t, d.must("start_process", d.remove("a.md")))["undo_id"]
	safe := New("safe")
	defer safe.Close()
	if got := safe.OwnerTools(); !slices.Equal(got, []string{"list_deleted_files"}) {
		t.Fatalf("safe mode names %v", got)
	}
	if _, err := safe.OwnerDeletedFiles(context.Background(), "list_deleted_files", nil); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"restore_deleted_files", "empty_deleted_files"} {
		if _, err := safe.OwnerDeletedFiles(context.Background(), tool, map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "blocked by local permission mode") {
			t.Errorf("%s in safe mode: %v", tool, err)
		}
	}
	if len(d.there("w/a.md")) != 0 {
		t.Error("put back in safe mode")
	}
	if got := d.core.OwnerTools(); len(got) != 3 {
		t.Errorf("outside safe mode: %v", got)
	}
	if _, err := d.core.OwnerDeletedFiles(context.Background(), "restore_deleted_files", map[string]any{"id": id}); err != nil {
		t.Errorf("nothing was emptied, so it can still be put back: %v", err)
	}
}

// An important file that cannot be kept stops the command once.
func TestTheAIIsToldBeforeAnImportantFileIsGoneForGood(t *testing.T) {
	d := newDesk(t)
	d.put("w/film.mov", "w/a.md", "w/build.log")
	if err := os.Truncate(d.path("w/film.mov"), 6<<30); err != nil {
		t.Skip("no room for a sparse file: ", err)
	}
	args := d.remove("film.mov", "a.md")
	_, err := d.call("start_process", args)
	if err == nil || !strings.HasPrefix(err.Error(), "IMPORTANT_FILES_NOT_KEPT: nothing was deleted yet.") || !strings.Contains(err.Error(), "film.mov (6.0 GB, more than Undo has room for)") {
		t.Fatalf("told: %v", err)
	}
	if left := d.there("w/film.mov", "w/a.md"); len(left) != 2 {
		t.Fatalf("deleted all the same: %v", left)
	}
	if left := d.store(); len(left) != 0 {
		t.Fatalf("something is kept of a command that did not run: %v", left)
	}
	deleted := said(t, d.must("start_process", args))
	if deleted["kept"] != 1.0 || deleted["not_kept"] != 1.0 || !strings.Contains(deleted["note"].(string), "1 important file could not be kept") {
		t.Fatalf("said: %v", deleted)
	}
	if left := d.there("w/film.mov", "w/a.md"); len(left) != 0 {
		t.Fatalf("still there: %v", left)
	}
}

func TestWhatTheAIIsToldBeforehand(t *testing.T) {
	film := kept.Missed{Path: "/w/film.mov", Bytes: 6 << 30, Reason: kept.NoRoom}
	other := kept.Missed{Path: "/disk/a.md", Bytes: 5 << 20, Reason: kept.Refused}
	maybe := film
	maybe.Maybe = true
	for _, c := range []struct {
		batch kept.Batch
		want  string
	}{
		{kept.Batch{}, ""},
		{kept.Batch{Missed: []kept.Missed{maybe}}, ""},
		{kept.Batch{Missed: []kept.Missed{maybe, other}}, "Undo cannot keep 1 important file that this command deletes: /disk/a.md (5.0 MB, on another disk, or not this user's)."},
		{kept.Batch{Missed: []kept.Missed{film, film, film, film, film, film, film}}, "Undo cannot keep 7 important files that this command deletes: " + strings.TrimSuffix(strings.Repeat("/w/film.mov (6.0 GB, more than Undo has room for); ", 5), "; ") + " and 2 more."},
		{kept.Batch{Unseen: true}, "This command deletes more files than Undo can look through, and some may be important."},
	} {
		if got := cannotKeep(&c.batch); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}

func TestARoutineIsNotStopped(t *testing.T) {
	d := newDesk(t)
	d.policy.KeepDeleted.Unattended = true
	d.put("w/film.mov")
	if err := os.Truncate(d.path("w/film.mov"), 6<<30); err != nil {
		t.Skip("no room for a sparse file: ", err)
	}
	if deleted := said(t, d.must("start_process", d.remove("film.mov"))); deleted["kept"] != 0.0 || deleted["undo_id"] != nil {
		t.Fatalf("said: %v", deleted)
	}
}

// Of what nobody looked at, a routine could delete anything, and no one would hear of it.
func TestARoutineDoesNotDeleteWhatNobodyLookedAt(t *testing.T) {
	film := kept.Missed{Path: "/w/film.mov", Bytes: 6 << 30, Reason: kept.NoRoom}
	for _, c := range []struct {
		batch   kept.Batch
		routine bool
		first   string
		again   string
	}{
		{kept.Batch{Unseen: true}, true, "nothing was deleted. This command deletes more files", "nothing was deleted. This command deletes more files"},
		{kept.Batch{Unseen: true, Missed: []kept.Missed{film}}, true, "nothing was deleted. This command deletes more files", "nothing was deleted. This command deletes more files"},
		{kept.Batch{Missed: []kept.Missed{film}}, true, "", ""},
		{kept.Batch{Unseen: true}, false, "nothing was deleted yet. This command deletes more files", ""},
		{kept.Batch{Missed: []kept.Missed{film}}, false, "nothing was deleted yet. Undo cannot keep 1 important file", ""},
		{kept.Batch{}, false, "", ""},
	} {
		var d deletesHeld
		for _, want := range []string{c.first, c.again} {
			err := d.refusal(&c.batch, "a", c.routine)
			if want == "" && err != nil || want != "" && (err == nil || !strings.HasPrefix(err.Error(), "IMPORTANT_FILES_NOT_KEPT: "+want)) {
				t.Errorf("%+v, routine %v: %v, want %q", c.batch, c.routine, err, want)
			}
		}
	}
}

// Told once, the AI has ten minutes to run the command again. After that, and
// for any other command, it is told again.
func TestHowLongTheAIHasToRunACommandAgain(t *testing.T) {
	var d deletesHeld
	for _, step := range []struct {
		command string
		later   time.Duration
		told    bool
	}{
		{"a", 0, true}, {"b", 0, true}, {"a", 9 * time.Minute, false}, {"a", 0, true}, {"a", 11 * time.Minute, true}, {"a", 0, false},
	} {
		for command, at := range d.told {
			d.told[command] = at.Add(-step.later)
		}
		if told := d.tellFirst(step.command); told != step.told {
			t.Fatalf("%+v: %v", step, told)
		}
	}
}

func TestWhatTheAIReadsAboutDeletedFiles(t *testing.T) {
	made := time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	item := kept.Item{ID: "del-1", Created: made, Expires: made.Add(7 * 24 * time.Hour), Files: 62, Bytes: 500_000, Changed: 1, Targets: []kept.Target{
		{NotKept: map[kept.Reason]int{kept.Rebuildable: 17_000, kept.Temporary: 2, kept.Refused: 1}},
		{NotKept: map[kept.Reason]int{kept.Rebuildable: 983, kept.Installer: 1, kept.NoRoom: 1, kept.TurnedOff: 1, kept.Large: 1, kept.OnlineOnly: 1}, More: true},
	}}
	said := describe(item)
	if said["not_kept"] != 17_991 || said["kept_until"] != "2026-12-29T20:00:00Z" || said["kept_bytes"] != int64(500_000) {
		t.Errorf("said: %v", said)
	}
	want := "62 deleted files (489 KB) can be put back for 7 days: undo with this undo_id as action_id. Until then the space is not free. " +
		"1 of them had been written over before the delete, so the copy has the new content. " +
		"2 important files could not be kept, and cannot be put back. " +
		"At least 17983 files that can be installed or built again were not kept. " +
		"At least 3 cache, log, temporary or installer files were not kept. " +
		"At least 3 files were not kept: of a kind the owner turned off, of no known type and large, or only online."
	if said["note"] != want {
		t.Errorf("note:\n%s", said["note"])
	}
	one := describe(kept.Item{Targets: []kept.Target{{NotKept: map[kept.Reason]int{kept.Rebuildable: 1, kept.Temporary: 1, kept.TurnedOff: 1}}}})
	if one["note"] != "1 file that can be installed or built again was not kept. 1 cache, log, temporary or installer file was not kept. "+
		"1 file was not kept: of a kind the owner turned off, of no known type and large, or only online." {
		t.Errorf("one of each: %s", one["note"])
	}
	if describe(kept.Item{Targets: []kept.Target{{}}}) != nil {
		t.Error("says something of nothing")
	}
}

func TestATaskThatDoesNotStartKeepsNothing(t *testing.T) {
	d := newDesk(t)
	d.put("w/a.md")
	args := d.remove("a.md")
	args["stdin_secret"] = "no handle"
	if _, err := d.call("start_process", args); err == nil {
		t.Fatal("started")
	}
	if left := d.store(); len(left) != 0 || len(d.there("w/a.md")) != 1 {
		t.Fatalf("left behind: %v", left)
	}
}
