package execution

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/kept"
)

// So many files that keeping them takes longer than half of a very short call. The
// command does not run, every file is where it was, the store holds nothing, and the
// AI is told so. With time enough, the same command does what it says.
func TestACommandWhoseFilesCannotBeKeptInTimeDeletesNothing(t *testing.T) {
	d := newDesk(t)
	names := []string{}
	for i := range 1000 {
		names = append(names, fmt.Sprintf("w/trip/%d/IMG_%04d.jpg", i%10, i))
	}
	d.put(names...)
	remove := d.remove("trip")
	if strings.HasPrefix(remove["command"].(string), "del") {
		remove["command"] = "rmdir /s /q trip"
	}
	remove["timeout_ms"] = 60000.0
	// Half of a call is for keeping them. It gets longer until that is enough, so on
	// any computer it also ends in the middle of giving them their second names.
	halfway := 0
	for limit := 10 * time.Millisecond; ; limit = limit * 5 / 4 {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		_, err := d.core.Call(ctx, "start_process", remove, d.policy)
		cancel()
		if err == nil || !strings.HasPrefix(err.Error(), "UNDO_NEEDS_MORE_TIME:") {
			break
		}
		if !strings.HasPrefix(err.Error(), "UNDO_NEEDS_MORE_TIME: nothing was deleted.") {
			t.Fatalf("answered: %v", err)
		}
		if strings.Contains(err.Error(), "keeps 1000 important files") {
			halfway++
		}
		if got := d.there(names...); len(got) != len(names) {
			t.Fatalf("after %v, %d of %d files are left", limit, len(got), len(names))
		}
		d.core.deletes.tidying.Wait()
		if left := d.store(); len(left) != 0 {
			t.Fatalf("after %v, the store holds %v", limit, left)
		}
	}
	if halfway == 0 {
		t.Fatal("it never ended in the middle")
	}
	d.core.Close()

	d = newDesk(t)
	d.put(names...)
	remove["cwd"] = d.path("w")
	if result := said(t, d.must("start_process", remove)); result["kept"] != float64(len(names)) || len(d.there(names...)) != 0 {
		t.Fatalf("with time enough: %v, %d files left", result, len(d.there(names...)))
	}
	if back := d.must("undo_last_change", nil); back["files"] != float64(len(names)) || len(d.there(names...)) != len(names) {
		t.Fatalf("put back: %v", back)
	}
}

func TestHalfOfACallIsForKeeping(t *testing.T) {
	if !keepBy(context.Background()).IsZero() {
		t.Error("a call without an end has one")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if left := time.Until(keepBy(ctx)); left > 30*time.Second || left < 29*time.Second {
		t.Errorf("%v of a minute", left)
	}
}

func TestTheAIIsToldWhichTimeLimitIsEnough(t *testing.T) {
	for _, c := range []struct {
		files int
		needs time.Duration
		say   string
		parts []kept.Part
	}{
		{20000, 23 * time.Second, "20000 important files that this command deletes, so that they can be put back, and there was not enough time for that. Run the same command again with timeout_ms 70000.", nil},
		{1, time.Millisecond, "1 important file that this command deletes, so that they can be put back, and there was not enough time for that. Run the same command again with timeout_ms 10000.", nil},
		{20000, 62 * time.Second, "timeout_ms 120000.", nil},
		{0, 0, "keeps the files this command deletes, so that they can be put back, and there was not enough time for that. Run the same command again with timeout_ms 120000.", nil},
		{20000, 63 * time.Second, "That takes longer than one call may, so delete a smaller part at a time.", nil},
		{20000, 63 * time.Second, "so delete one folder at a time. The largest are /w/a (12000 files), /w/b (1 file).", []kept.Part{{Path: "/w/a", Files: 12000}, {Path: "/w/b", Files: 1}}},
	} {
		got := needsMoreTime(&kept.SlowError{Files: c.files, Needs: c.needs, Largest: c.parts}).Error()
		if !strings.HasPrefix(got, "UNDO_NEEDS_MORE_TIME: nothing was deleted.") || !strings.Contains(got, c.say) {
			t.Errorf("%d files, %v: %s", c.files, c.needs, got)
		}
		// What is said has to be enough: half of the call, which is 5 seconds longer.
		var limit int64
		if _, after, ok := strings.Cut(got, "timeout_ms "); ok && c.needs > 0 {
			fmt.Sscan(after, &limit)
			if half := (time.Duration(limit)*time.Millisecond + 5*time.Second) / 2; half < c.needs {
				t.Errorf("%v are told to fit in %v", c.needs, half)
			}
		}
	}
}
