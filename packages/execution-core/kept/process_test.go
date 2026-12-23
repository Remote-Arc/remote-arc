package kept

import (
	"bufio"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestHelperDeletes is another Agent: it keeps two files, deletes one and is
// killed before it can say how it ended.
func TestHelperDeletes(t *testing.T) {
	if os.Getenv("KEPT_HELPER") != "1" {
		t.Skip("run by TestAKilledAgentLosesNothing")
	}
	h := &home{t: t, dir: os.Getenv("REMOTEARC_HOME"), store: Open()}
	h.keep(everything, "w/a.md", "w/b.md")
	if err := os.Remove(h.path("w/a.md")); err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("deleted\n")
	time.Sleep(time.Minute)
}

func TestAKilledAgentLosesNothing(t *testing.T) {
	h := newHome(t)
	h.put("w/a.md", "w/b.md")
	other := exec.Command(os.Args[0], "-test.run=^TestHelperDeletes$")
	other.Env = append(os.Environ(), "KEPT_HELPER=1", "REMOTEARC_HOME="+h.dir)
	out, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || line != "deleted\n" {
		t.Fatalf("the other Agent said %q: %v", line, err)
	}
	equal(t, "listed while the other Agent runs", len(h.store.List()), 0)
	if err := other.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = other.Wait()
	list := h.store.List()
	if len(list) != 1 || list[0].Files != 1 {
		t.Fatalf("after the kill: %+v", list)
	}
	h.restore(list[0].ID)
	equal(t, "at home", h.files(), []string{"w/a.md", "w/b.md"})
}

func TestCommandsDeleteAtTheSameTime(t *testing.T) {
	h := newHome(t)
	const commands = 20
	names := []string{}
	for i := range commands {
		names = append(names, "w/"+string(rune('a'+i))+"/x.md", "w/"+string(rune('a'+i))+"/y.md")
	}
	h.put(names...)
	stores := []*Store{h.store, Open()} // as two Agent processes would have
	stores[1].space = h.store.space
	var done sync.WaitGroup
	for i := range commands {
		done.Go(func() {
			folder := h.path("w/" + string(rune('a'+i)))
			b, err := stores[i%2].Keep([]string{folder}, nil, everything, noEnd)
			if err != nil {
				t.Error(err)
				return
			}
			_ = os.RemoveAll(folder)
			b.Settle()
			stores[(i+1)%2].Tidy()
		})
	}
	done.Wait()
	list := h.store.List()
	equal(t, "commands", len(list), commands)
	for _, item := range list {
		done.Go(func() {
			if result, err := h.store.Restore(item.ID); err != nil || result.Files != 2 {
				t.Errorf("restore: %+v %v", result, err)
			}
		})
	}
	done.Wait()
	equal(t, "at home", h.files(), names)
}

// A lock's file is removed by the holder. Whoever opened it just before must
// not take that for the lock.
func TestOnlyOneHasALockWhoseFileComesAndGoes(t *testing.T) {
	h := newHome(t)
	if err := os.MkdirAll(h.store.root, 0700); err != nil {
		t.Fatal(err)
	}
	var holders, taken atomic.Int32
	var done sync.WaitGroup
	for range 8 {
		done.Go(func() {
			for range 2000 {
				release, ok := h.store.lock("del-1")
				if !ok {
					continue
				}
				if holders.Add(1) > 1 {
					t.Error("two have the lock")
				}
				taken.Add(1)
				holders.Add(-1)
				release()
			}
		})
	}
	done.Wait()
	if taken.Load() == 0 {
		t.Error("nobody ever had the lock")
	}
}

// Other Agents tidy all the time. Whatever they find half done, a command that
// is at work on it must find it as it left it.
func TestTidyingLeavesACommandAtWorkAlone(t *testing.T) {
	h := newHome(t)
	h.store.now = time.Now
	h.put("a.md")
	h.store.patience = time.Minute // a computer that is busy with other tests
	stop := make(chan struct{})
	var others sync.WaitGroup
	for range 3 {
		others.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					h.store.Tidy()
				}
			}
		})
	}
	defer others.Wait()
	defer close(stop)
	for range 100 {
		item := h.remove("a.md")
		equal(t, "restored", h.restore(item.ID).Files, 1)
	}
	for range 30 {
		h.put("a.md")
		h.remove("a.md")
		files, _ := h.store.Empty()
		equal(t, "emptied", files, 1)
	}
}
