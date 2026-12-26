package desktop

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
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
	there atomic.Bool
	// told is whether the Agent knows that the disk does not take it, and again
	// tries it once more by itself.
	told  bool
	again *time.Timer
}

// The disk can refuse the file for a while: a program that scans it has it open,
// or the disk is full. It is tried again after a second, then ever later, at
// least once a minute, so that a pause does not depend on how the Agent ends.
const (
	pauseRetryFirst = time.Second
	pauseRetryMost  = time.Minute
	// pauseRetryAtEnd is the time between two tries while the Agent ends.
	pauseRetryAtEnd = 100 * time.Millisecond
)

// KeepPause makes a pause outlive this process, in the file at path, and
// pauses the AI when that file says so: paused is true then. The Agent calls it
// before its first connection, so before any AI can call. failed is told when
// the file could not be written or removed, once until the disk took it: it is
// tried again, and the pause itself counts all the while.
func (m *Manager) KeepPause(path string, failed func(error)) (paused bool) {
	_, err := os.Lstat(path)
	there := !errors.Is(err, fs.ErrNotExist)
	if there {
		m.ctl.paused.CompareAndSwap(0, m.ctl.pauses.Add(1))
	}
	mark := &pauseMark{path: path, failed: failed}
	mark.there.Store(there)
	m.ctl.mark.Store(mark)
	if !there && m.AIPaused() {
		m.PauseSaved() // it was paused before this could be asked
	}
	return there
}

// PauseSaved writes what the pause is now, unless the disk says so already, and
// does not wait for it: a slow disk holds up neither a pause nor the loop that
// reads from the Relay. The channel is closed once this was tried.
func (m *Manager) PauseSaved() <-chan struct{} {
	done := make(chan struct{})
	mark := m.ctl.mark.Load()
	if mark == nil {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		_ = m.savePause(mark, pauseRetryFirst)
	}()
	return done
}

// SavePause is for the end of the Agent: it writes what the pause is now and,
// while the disk refuses it, tries again until ctx ends. An error says that the
// disk has not taken it.
func (m *Manager) SavePause(ctx context.Context) error {
	mark := m.ctl.mark.Load()
	if mark == nil {
		return nil
	}
	defer mark.rest()
	err := errors.New("the disk did not answer in time")
	for {
		tried := make(chan error, 1)
		go func() { tried <- m.savePause(mark, pauseRetryFirst) }()
		select {
		case err = <-tried:
		case <-ctx.Done():
			if mark.there.Load() == m.AIPaused() {
				return nil // only the flush is still going on
			}
			return err
		}
		if err == nil {
			return nil
		}
		select {
		case <-time.After(pauseRetryAtEnd):
		case <-ctx.Done():
			return err
		}
	}
}

// savePause tries it once. When the disk refuses it, it is tried again after
// wait, and after twice as long the time after that.
func (m *Manager) savePause(mark *pauseMark, wait time.Duration) error {
	mark.mu.Lock()
	defer mark.mu.Unlock()
	mark.stop()
	err := mark.write(m.AIPaused(), m.now())
	if err == nil {
		mark.told = false
		return nil
	}
	if !mark.told {
		mark.failed(err)
		mark.told = true
	}
	mark.again = time.AfterFunc(wait, func() { _ = m.savePause(mark, min(2*wait, pauseRetryMost)) })
	return err
}

// stop takes back the next try. The caller holds mu.
func (k *pauseMark) stop() {
	if k.again != nil {
		k.again.Stop()
		k.again = nil
	}
}

// rest takes it back at the end of the Agent, unless a try is going on.
func (k *pauseMark) rest() {
	if k.mu.TryLock() {
		defer k.mu.Unlock()
		k.stop()
	}
}

func (k *pauseMark) write(paused bool, now time.Time) error {
	if paused == k.there.Load() {
		return nil
	}
	if !paused {
		if err := os.Remove(k.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		k.there.Store(false)
		return nil
	}
	since := []byte("Paused by the owner since " + now.UTC().Format(time.RFC3339) + "\n")
	// First the file is there, which is all that counts, also when this process
	// ends in this moment. Then it is made to outlast a power cut, which a busy
	// disk can take seconds for.
	if err := config.AtomicWriteWithDurability(k.path, since, 0o600, "atomic"); err != nil {
		return err
	}
	k.there.Store(true)
	flush(k.path)
	return nil
}

// flush asks the disk to keep the file that is there through a power cut. It
// never makes one: the owner may have resumed the AI meanwhile, in the next Agent.
func flush(path string) {
	if f, err := openToFlush(path); err == nil {
		_ = f.Sync()
		_ = f.Close()
	}
	_ = config.SyncDirectoryWithDurability(filepath.Dir(path), "durable")
}

// openToFlush opens the file through its folder, because Windows then lets a
// resume remove it while it is open. os.OpenFile does not ask for that.
func openToFlush(path string) (*os.File, error) {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	return folder.OpenFile(filepath.Base(path), os.O_WRONLY, 0)
}
