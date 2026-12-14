//go:build !windows

package loginwindow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// socketDir is a fresh folder for helper sockets. A Unix socket path is
// short, so it is not under t.TempDir's long name.
func socketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// accept answers every connection on l until it closes, as a helper does.
func accept(l net.Listener) {
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
}

func sameSocket(t *testing.T, path string, l net.Listener) bool {
	t.Helper()
	now, err := os.Lstat(path)
	return err == nil && os.SameFile(now, l.(*claimed).made)
}

// A second helper (another login window session) leaves the first one's
// socket alone, and the first removes it when it stops.
func TestASecondHelperLeavesTheFirstHelpersSocket(t *testing.T) {
	path := filepath.Join(socketDir(t), "501.sock")
	first, err := claimSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	accept(first)
	if second, err := claimSocket(path); !errors.Is(err, errSocketTaken) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("the second helper claimed it: %v", err)
	}
	if !answers(path) || !sameSocket(t, path, first) {
		t.Fatal("the first helper's socket was replaced")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("its own socket stayed after it stopped: %v", err)
	}
}

// A socket left by a helper that is gone is replaced.
func TestAStaleSocketIsReplaced(t *testing.T) {
	path := filepath.Join(socketDir(t), "501.sock")
	old, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	old.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = old.Close()
	l, err := claimSocket(path)
	if err != nil {
		t.Fatalf("a stale socket: %v", err)
	}
	accept(l)
	defer l.Close()
	if !answers(path) {
		t.Fatal("the new socket does not answer")
	}
}

// A helper that stops removes only the socket it made: never one another
// helper made at the same path since.
func TestAHelperRemovesOnlyItsOwnSocket(t *testing.T) {
	path := filepath.Join(socketDir(t), "501.sock")
	first, err := claimSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	// Its socket went, and another helper made one at the same path.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	second, err := claimSocket(path)
	if err != nil {
		t.Fatal(err)
	}
	accept(second)
	defer second.Close()
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if !answers(path) || !sameSocket(t, path, second) {
		t.Fatal("the first helper removed the second helper's socket")
	}
}

// At start, sockets no helper answers on go; answered ones stay.
func TestOnlySocketsNobodyAnswersOnAreRemovedAtStart(t *testing.T) {
	dir := socketDir(t)
	served := filepath.Join(dir, "login-window-501.sock")
	stale := filepath.Join(dir, "login-window-502.sock")
	l, err := claimSocket(served)
	if err != nil {
		t.Fatal(err)
	}
	accept(l)
	defer l.Close()
	old, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatal(err)
	}
	old.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = old.Close()
	removeStale(filepath.Join(dir, "login-window*.sock"))
	if !answers(served) {
		t.Fatal("removed a socket another helper answers on")
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Fatalf("kept a stale socket: %v", err)
	}
}

// Two helpers at once, as with a Screen Sharing sign-in beside the login
// window at the screen: the first keeps serving while the second runs and
// after it stops; a helper that comes while another serves takes over once
// that one stops.
func TestTheHelperAtTheScreenKeepsServingWhenAnotherComesAndGoes(t *testing.T) {
	old := claimRetry
	claimRetry = 20 * time.Millisecond
	t.Cleanup(func() { claimRetry = old })
	dir := socketDir(t)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	socket := func(owner int) string { return filepath.Join(dir, fmt.Sprintf("%d.sock", owner)) }
	client := &Client{Socket: socket(501), Dir: dir, RootUID: os.Getuid(), Timeout: 5 * time.Second}
	// helper starts one and waits for its first try at the socket.
	helper := func(mac *fakeMac, want error) (stop func()) {
		tried := make(chan error, 1)
		listen := func(owner int) (net.Listener, error) {
			l, err := claimSocket(socket(owner))
			select {
			case tried <- err:
			default:
			}
			return l, err
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			done <- serveOwners(ctx, []int{501}, listen, func(owner int) *server {
				return &server{owner: owner, b: mac, peer: peerBySocket}
			})
		}()
		if err := <-tried; !errors.Is(err, want) {
			t.Fatalf("its first try at the socket: %v, want %v", err, want)
		}
		return func() {
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Errorf("a helper stopped with %v", err)
			}
		}
	}
	atScreen, beside := &fakeMac{atLogin: []bool{true}}, &fakeMac{atLogin: []bool{true}}
	stopAtScreen := helper(atScreen, nil)
	stopBeside := helper(beside, errSocketTaken)
	frame := func(why string) {
		t.Helper()
		if _, err := client.Frame(context.Background()); err != nil {
			t.Fatalf("%s: %v", why, err)
		}
	}
	frame("while another helper runs")
	stopBeside()
	frame("after the other helper stopped")
	if atScreen.captures != 2 || beside.captures != 0 {
		t.Fatalf("pictures from the helper at the screen %d, from the other %d", atScreen.captures, beside.captures)
	}
	// One that comes while another serves takes over when that one stops.
	next := &fakeMac{atLogin: []bool{true}}
	stopNext := helper(next, errSocketTaken)
	stopAtScreen()
	waitAnswers(t, socket(501))
	frame("once the first helper stopped")
	if next.captures != 1 {
		t.Fatalf("the waiting helper took %d pictures", next.captures)
	}
	stopNext()
	if _, err := os.Lstat(socket(501)); !os.IsNotExist(err) {
		t.Fatalf("its socket stayed after the last helper stopped: %v", err)
	}
}

func waitAnswers(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !answers(path) {
		if time.Now().After(deadline) {
			t.Fatal("nothing answers on " + path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
