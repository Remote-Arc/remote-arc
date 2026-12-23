package trial

import (
	"sync"
	"time"
)

// A network may let web pages through and stop the Agent's connection, as some
// companies' do. A new release then gives way although nothing is wrong with
// it, and the release before it cannot connect either. So that one is measured
// too: when it fails as many checks as the new release did, the new one is
// cleared, and nobody is told that it was at fault.

// Return is the release before, back in place of one that gave way, until it
// has connected. A nil Return has nothing to find out.
type Return struct {
	dir, gaveWay string
	mu           sync.Mutex
	pace         pace
}

// Returned is version's Return, or nil when no newer release gave way to it, when
// it has connected since, or when the newer one ended as soon as it started: that
// has nothing to do with the network.
func Returned(dir, version string) *Return {
	n, err := read(dir)
	if err != nil {
		return nil
	}
	gaveWay := n.newest(version, func(known note) bool { return !known.Confirmed })
	if gaveWay == "" {
		return nil
	}
	return &Return{dir: dir, gaveWay: gaveWay}
}

// change applies a step to the record of the release that gave way.
func (r *Return) change(step func(*note)) error {
	n, err := read(r.dir)
	if err != nil {
		return err
	}
	before := n.Releases[r.gaveWay]
	after := before
	if before.WentBack != "" && !before.Confirmed { // else tried again meanwhile, or settled
		step(&after)
	}
	if after == before {
		return nil
	}
	n.Releases[r.gaveWay] = after
	return n.write(r.dir)
}

// Failed notes that this release could not connect, as Trial.Failed does.
func (r *Return) Failed(now time.Time, reachable func() bool) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.pace.due(now) || !reachable() {
		return nil
	}
	return r.change(func(n *note) {
		n.Failed = min(n.Failed+1, failures)
		n.Cleared = n.Failed == failures
	})
}

// Connected notes that this release has connected. One that is cleared may be
// installed again like any other, now that the network lets an Agent through.
func (r *Return) Connected() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.change(func(n *note) {
		if n.Cleared {
			*n = note{}
		} else {
			n.Confirmed = true
		}
	})
}
