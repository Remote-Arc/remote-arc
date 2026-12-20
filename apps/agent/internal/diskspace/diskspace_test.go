package diskspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestFullRecognisesOnlyANoSpaceError(t *testing.T) {
	wrapped := &os.PathError{Op: "mkdir", Path: "x", Err: syscall.ENOSPC}
	if !Full(wrapped) || !Full(fmt.Errorf("lease: %w", wrapped)) {
		t.Fatal("a full disk was not recognised")
	}
	for _, e := range []error{nil, os.ErrPermission, syscall.EACCES, errors.New("no space")} {
		if Full(e) {
			t.Fatalf("%v taken for a full disk", e)
		}
	}
}

func TestReserveIsKeptOnceAndFreedOnce(t *testing.T) {
	dir := t.TempDir()
	KeepReserve(dir)
	s, err := os.Stat(filepath.Join(dir, reserveName))
	if err != nil || s.Size() != ReserveBytes {
		t.Fatalf("reserve %v %v", s, err)
	}
	KeepReserve(dir) // already there: left as it is
	if !FreeReserve(dir) || FreeReserve(dir) {
		t.Fatal("the reserve should free exactly once")
	}
}

func TestRetryFreesTheReserveThenWaitsOnAFullDisk(t *testing.T) {
	dir := t.TempDir()
	KeepReserve(dir)
	full := &os.PathError{Op: "write", Path: "control.json", Err: syscall.ENOSPC}
	calls, waits := 0, 0
	err := Retry(context.Background(), dir, func(time.Duration) { waits++ }, func() error {
		calls++
		if calls < 2 {
			return full
		}
		return nil
	})
	if err != nil || calls != 2 || waits != 0 {
		t.Fatalf("freeing the reserve should allow the retry at once: err=%v calls=%d waits=%d", err, calls, waits)
	}
	if _, e := os.Stat(filepath.Join(dir, reserveName)); !os.IsNotExist(e) {
		t.Fatal("the reserve was not freed")
	}

	// No reserve left: it waits, and gives up only when asked to stop.
	ctx, cancel := context.WithCancel(context.Background())
	err = Retry(ctx, dir, func(d time.Duration) {
		if d != 5*time.Second {
			t.Errorf("first wait %v", d)
		}
		cancel()
	}, func() error { return full })
	if !Full(err) {
		t.Fatalf("stopping should return the full-disk error, got %v", err)
	}

	// Any other error comes back at once, without waiting.
	other := errors.New("permission denied")
	if Retry(context.Background(), dir, func(time.Duration) { t.Error("waited") }, func() error { return other }) != other {
		t.Fatal("another error was not returned")
	}
}

func TestRotateLogKeepsOneOlderCopy(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "agent.log")
	if err := os.WriteFile(p, make([]byte, 10), 0600); err != nil {
		t.Fatal(err)
	}
	RotateLog(p)
	if _, err := os.Stat(p); err != nil {
		t.Fatal("a small log was rotated")
	}
	if err := os.WriteFile(p+".1", []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, LogLimit+1), 0600); err != nil {
		t.Fatal(err)
	}
	RotateLog(p)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("a large log stayed in place")
	}
	if s, err := os.Stat(p + ".1"); err != nil || s.Size() != LogLimit+1 {
		t.Fatal("the large log did not replace the older copy")
	}
	RotateLog(filepath.Join(dir, "missing.log")) // nothing to do, no panic
}
