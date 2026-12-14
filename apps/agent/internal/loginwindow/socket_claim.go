//go:build !windows

package loginwindow

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// launchd starts one helper in each login window session. Usually there is
// one, at the computer's screen, but Fast User Switching and a Screen
// Sharing sign-in each bring another for a while. They share the account
// sockets: the helper that answers on one keeps it, a later one waits, and a
// helper that stops removes only the sockets it made, so the helper at the
// screen keeps serving when another comes and goes.

// errSocketTaken: another helper answers on the account's socket.
var errSocketTaken = errors.New("another login window helper serves this account")

// claimRetry is how often a waiting helper looks again for a socket that no
// helper answers on any more (a variable so tests can shorten it).
var claimRetry = 5 * time.Second

// claimLock is the file that keeps two helpers from claiming at once.
const claimLock = ".claim.lock"

// claimSocket listens on path, unless another helper answers there
// (errSocketTaken). A socket nobody answers on is stale and is replaced.
// Closing the listener removes the socket only while it is still this one.
func claimSocket(path string) (net.Listener, error) {
	var listener net.Listener
	err := withClaimLock(filepath.Dir(path), func() error {
		if answers(path) {
			return errSocketTaken
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		l, err := net.Listen("unix", path)
		if err != nil {
			return err
		}
		unix := l.(*net.UnixListener)
		// Go would remove the path on Close even after another helper
		// took it over; claimed removes it only while it is this socket.
		unix.SetUnlinkOnClose(false)
		made, err := os.Lstat(path)
		if err != nil {
			_ = unix.Close()
			return err
		}
		listener = &claimed{UnixListener: unix, path: path, made: made}
		return nil
	})
	return listener, err
}

// removeStale removes the sockets matching pattern that no helper answers
// on, such as those of accounts this helper no longer serves.
func removeStale(pattern string) {
	paths, _ := filepath.Glob(pattern)
	for _, path := range paths {
		_ = withClaimLock(filepath.Dir(path), func() error {
			if !answers(path) {
				_ = os.Remove(path)
			}
			return nil
		})
	}
}

// claimed is a socket this helper made.
type claimed struct {
	*net.UnixListener
	path string
	made os.FileInfo
	once sync.Once
}

// Close removes the socket if it is still the one this helper made, then
// stops listening. It removes it first: while it still answers, no other
// helper takes the path, so it never removes another helper's socket.
func (c *claimed) Close() error {
	c.once.Do(func() {
		_ = withClaimLock(filepath.Dir(c.path), func() error {
			if now, err := os.Lstat(c.path); err == nil && os.SameFile(now, c.made) {
				_ = os.Remove(c.path)
			}
			return nil
		})
	})
	return c.UnixListener.Close()
}

// answers reports whether a helper listens on path.
func answers(path string) bool {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// withClaimLock runs claim while no other helper claims or releases a
// socket in dir.
func withClaimLock(dir string, claim func() error) error {
	f, err := os.OpenFile(filepath.Join(dir, claimLock), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return claim()
}

// waitToClaim listens for owner once no other helper answers on its socket,
// looking again every claimRetry, until ctx ends (nil).
func waitToClaim(ctx context.Context, owner int, listen func(owner int) (net.Listener, error)) net.Listener {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(claimRetry):
		}
		if l, err := listen(owner); err == nil {
			return l
		}
	}
}
