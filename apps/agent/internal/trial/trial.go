// Package trial decides whether a newly installed Agent has to give way to the
// one before it. A release is on trial on a computer until it has been connected
// there once. It fails only when the network is fine and this release still
// cannot connect: a computer that is offline, or a service that has trouble of
// its own, says nothing about the release.
package trial

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/release"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

const (
	// Between two checks. They are counted and not timed, so that a computer
	// that wakes after hours of sleep has made one check, not hundreds.
	Between = time.Minute
	// failures is how many checks may find the release unable to connect.
	failures = 3
	// starts is how often in a row the release may end as soon as it started:
	// one that does so never gets to a check.
	starts = 5
	// Alive is how long a start must last not to count as one of those.
	Alive = time.Minute
)

// note is what is known of one release on this computer.
type note struct {
	Connected bool `json:"connected,omitempty"`
	Failed    int  `json:"failed,omitempty"`
	Starts    int  `json:"starts,omitempty"`
	// WentBack is when this release gave way to the one before it. Failed then
	// counts the checks of that one, which decide whose fault it was (return.go).
	WentBack string `json:"wentBack,omitempty"`
	// Cleared: the release before it could not connect either.
	Cleared bool `json:"cleared,omitempty"`
	// Confirmed: it was at fault. The release before it has connected, or it
	// ended as soon as it started, which no network explains.
	Confirmed bool `json:"confirmed,omitempty"`
}

type notes struct {
	Releases map[string]note `json:"releases"`
}

func file(dir string) string { return filepath.Join(dir, "release-trials.json") }

// read treats a damaged file as an empty one: the trial starts anew.
func read(dir string) (notes, error) {
	var n notes
	raw, err := os.ReadFile(file(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return n, err
	}
	if json.Unmarshal(raw, &n) != nil || n.Releases == nil {
		n = notes{Releases: map[string]note{}}
	}
	return n, nil
}

func (n notes) write(dir string) error {
	raw, err := json.MarshalIndent(n, "", "  ")
	if err != nil {
		return err
	}
	return config.DurableWrite(file(dir), append(raw, '\n'), 0o600)
}

// Unproven reports whether version was installed on this computer and never
// connected there, so it is no release to go back to. Of releases before this
// record nothing is known, and they count as proven.
func Unproven(dir, version string) bool {
	n, err := read(dir)
	known, found := n.Releases[version]
	return err == nil && found && !known.Connected
}

// WentBack reports whether version gave way on this computer.
func WentBack(dir, version string) bool {
	n, err := read(dir)
	return err == nil && n.Releases[version].WentBack != ""
}

// GaveWay is the newest release after version that gave way on this computer
// through a fault of its own, or "".
func GaveWay(dir, version string) string {
	n, err := read(dir)
	if err != nil {
		return ""
	}
	return n.newest(version, func(known note) bool { return !known.Cleared })
}

// newest is the newest release after version that gave way and that want takes.
func (n notes) newest(version string, want func(note) bool) string {
	newest := ""
	for candidate, known := range n.Releases {
		if known.WentBack != "" && want(known) && release.Older(version, candidate) && (newest == "" || release.Older(newest, candidate)) {
			newest = candidate
		}
	}
	return newest
}

// Trial is one release's trial on this computer. A nil Trial is over. Several
// processes of one release may hold it, so each step reads the record again.
type Trial struct {
	dir, version string
	mu           sync.Mutex
	pace         pace
}

// pace spaces checks out.
type pace struct{ next time.Time }

// due reports whether it is time for a check, which this then is.
func (p *pace) due(now time.Time) bool {
	// A clock set back must not put the next check off for longer than usual.
	if left := p.next.Sub(now); left > 0 && left <= Between {
		return false
	}
	p.next = now.Add(Between)
	return true
}

// Begin returns version's trial, or nil when it has been connected on this
// computer before. dir is the Agent's folder. again is a person or the service
// installing a release that gave way before: it is tried anew.
func Begin(dir, version string, again bool) (*Trial, error) {
	t := &Trial{dir: dir, version: version}
	n, err := read(dir)
	if err != nil {
		return nil, err
	}
	known, found := n.Releases[version]
	if known.Connected {
		return nil, nil
	}
	if found && !(again && known.WentBack != "") {
		return t, nil
	}
	n.Releases[version] = note{}
	return t, n.write(dir)
}

// change applies one step to the record. It writes only what is different, and
// nothing at all once the release has connected.
func (t *Trial) change(step func(*note)) (note, error) {
	n, err := read(t.dir)
	if err != nil {
		return note{}, err
	}
	before := n.Releases[t.version]
	after := before
	if !before.Connected {
		step(&after)
	}
	if after == before {
		return after, nil
	}
	n.Releases[t.version] = after
	if after.Connected {
		// Of the older ones, only those that never worked here still matter.
		for version, known := range n.Releases {
			if known.Connected && release.Older(version, t.version) {
				delete(n.Releases, version)
			}
		}
	}
	return after, n.write(t.dir)
}

// Started notes one more start of the background worker, and reports whether
// the release has done nothing but start and end for too long.
func (t *Trial) Started() (bool, error) {
	if t == nil {
		return false, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now, err := t.change(func(n *note) { n.Starts++ })
	return now.Starts >= starts, err
}

// Lasted notes that a start has lasted for Alive.
func (t *Trial) Lasted() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.change(func(n *note) { n.Starts = 0 })
	return err
}

// Connected ends the trial: the service has answered this release.
func (t *Trial) Connected() error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.change(func(n *note) { *n = note{Connected: true} })
	return err
}

// GoneBack notes that the release gave way to the one before it. The record
// still has why: a release that lasted and could not connect has no starts.
func (t *Trial) GoneBack(now time.Time) error {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	_, err := t.change(func(n *note) {
		*n = note{WentBack: now.UTC().Format(time.RFC3339), Confirmed: n.Starts >= starts}
	})
	return err
}

// Refused says whether a connection attempt that failed may be this release's
// fault. The service that answers "too many" or "not now" has trouble of its
// own, and "payment required" is about the account's plan, whatever runs here.
func Refused(answer *http.Response) bool {
	return answer == nil || (answer.StatusCode != http.StatusPaymentRequired &&
		answer.StatusCode != http.StatusTooManyRequests && answer.StatusCode < 500)
}

// Failed notes a connection attempt that may be this release's fault, and says
// whether the release has failed its trial. The count then starts anew, so a
// way back that did not work is tried again no sooner than the first time.
// reachable asks the service itself over the same network; it is asked at most
// once every Between.
func (t *Trial) Failed(now time.Time, reachable func() bool) (bool, error) {
	if t == nil {
		return false, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.pace.due(now) {
		return false, nil
	}
	n, err := read(t.dir)
	if err != nil || n.Releases[t.version].Connected || !reachable() {
		return false, err
	}
	failed := false
	_, err = t.change(func(n *note) {
		n.Failed++
		if failed = n.Failed >= failures; failed {
			n.Failed = 0
		}
	})
	return failed, err
}
