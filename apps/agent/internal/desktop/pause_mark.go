package desktop

import (
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// A pause outlives the Agent: a restart, an update or a crash must not resume
// the AI, because only the owner does. A file on this computer says that the AI
// is paused, by being there; what is in it only tells a person since when. So a
// damaged file still pauses the AI, and so does one that cannot be looked up.

// pauseMark is that file.
type pauseMark struct {
	path   string
	failed func(error)
	// mu is held while the disk is written, so what is written last is what the
	// pause is now. Nothing that has to answer at once may wait for it.
	mu sync.Mutex
	// there is whether the file is on the disk, as far as this process knows.
	there bool
}

// KeepPause makes a pause outlive this process, in the file at path, and
// pauses the AI when that file says so: paused is true then. The Agent calls it
// before its first connection, so before any AI can call. failed is told when
// the pause could not be written or removed; the pause itself still counts.
func (m *Manager) KeepPause(path string, failed func(error)) (paused bool) {
	_, err := os.Lstat(path)
	there := !errors.Is(err, fs.ErrNotExist)
	if there {
		m.ctl.paused.CompareAndSwap(0, m.ctl.pauses.Add(1))
	}
	m.ctl.mark.Store(&pauseMark{path: path, failed: failed, there: there})
	if !there && m.AIPaused() {
		m.PauseSaved() // it was paused before this could be asked
	}
	return there
}

// PauseSaved writes what the pause is now, unless the disk says so already, and
// does not wait for it: a slow disk holds up neither a pause nor the loop that
// reads from the Relay. The channel is closed once it is written.
func (m *Manager) PauseSaved() <-chan struct{} {
	done := make(chan struct{})
	mark := m.ctl.mark.Load()
	if mark == nil {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		mark.mu.Lock()
		defer mark.mu.Unlock()
		if err := mark.write(m.AIPaused(), m.now()); err != nil {
			mark.failed(err)
		}
	}()
	return done
}

func (k *pauseMark) write(paused bool, now time.Time) error {
	if paused == k.there {
		return nil
	}
	if paused {
		since := []byte("Paused by the owner since " + now.UTC().Format(time.RFC3339) + "\n")
		if err := config.DurableWrite(k.path, since, 0o600); err != nil {
			return err
		}
	} else if err := os.Remove(k.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	k.there = paused
	return nil
}
