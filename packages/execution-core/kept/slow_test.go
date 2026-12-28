package kept

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

// stillClock stops the clock until the test ends, so that a slow machine does not
// run out of time where the test expects there to be enough.
func stillClock(t *testing.T) {
	usual, now := clock, time.Now()
	t.Cleanup(func() { clock = usual })
	clock = func() time.Time { return now }
}

// A clock that goes on by one second each time it is asked runs out at every place
// where it can. Nothing stays in the store then, and every file has only the names it
// had.
func TestATimeThatRunsOut(t *testing.T) {
	h := newHome(t)
	names := []string{"w/a.md", "w/b.md", "w/deep/c.md", "w/deep/d.md"}
	h.put(names...)
	usual := clock
	t.Cleanup(func() { clock = usual })
	ended, needs := map[bool]int{}, time.Duration(0)
	for seconds := 1; ; seconds++ {
		start, asked := time.Unix(0, 0), 0
		clock = func() time.Time { asked++; return start.Add(time.Duration(asked) * time.Second) }
		b, err := h.store.Keep(h.paths("w"), nil, everything, start.Add(time.Duration(seconds)*time.Second))
		if err == nil {
			b.Cancel()
			// Close to the end, the guess is close to the truth.
			if enough := time.Duration(seconds) * time.Second; needs > enough*3/2 {
				t.Errorf("%v were enough, and it said %v", enough, needs)
			}
			break
		}
		var slow *SlowError
		if !errors.As(err, &slow) || b == nil || seconds > 100 {
			t.Fatalf("after %d seconds: %v %v", seconds, b, err)
		}
		ended[slow.Files > 0]++
		if slow.Files > 0 && slow.Files != len(names) || slow.Needs > 0 && slow.Needs <= time.Duration(seconds)*time.Second {
			t.Errorf("after %d seconds: %+v", seconds, slow)
		}
		needs = slow.Needs
		b.Cancel()
		h.nothingLeft()
		for _, path := range h.paths(names...) {
			if n, err := namesOf(path); err != nil || n != 1 {
				t.Fatalf("after %d seconds: %s has %d names, %v", seconds, path, n, err)
			}
		}
	}
	// While looking through the folders, and for each file in each of the two looks.
	if ended[false] < len(names) || ended[true] < 2*len(names) {
		t.Fatalf("it ran out %d times before the files were counted and %d times after", ended[false], ended[true])
	}
}

func TestTheFoldersToDeleteOneAtATime(t *testing.T) {
	h := newHome(t)
	part := func(name string, n int) Part { return Part{Path: h.path(name), Files: n} }
	for _, c := range []struct {
		files []string
		want  []Part
	}{
		{[]string{"w/a.md"}, []Part{}},
		{[]string{"w/a.md", "w/b.md"}, []Part{}},
		// Side by side, wherever that is.
		{[]string{"w/x/one/a", "w/x/two/a", "w/x/two/deep/b"}, []Part{part("w/x/two", 2), part("w/x/one", 1)}},
		{[]string{"w/x/a", "w/xy/a", "w/xy/b"}, []Part{part("w/xy", 2), part("w/x", 1)}},
		{[]string{"w/loose", "w/x/a"}, []Part{part("w/x", 1)}},
		{[]string{"w/1/a", "w/2/a", "w/3/a", "w/4/a", "w/5/a", "w/5/b"}, []Part{part("w/5", 2), part("w/1", 1), part("w/2", 1), part("w/3", 1)}},
	} {
		files := []file{}
		for _, name := range c.files {
			files = append(files, file{Path: h.path(name)})
		}
		if got := largest(files); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %v, want %v", c.files, got, c.want)
		}
	}
}
