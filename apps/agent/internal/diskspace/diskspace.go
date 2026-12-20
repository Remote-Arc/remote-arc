// Package diskspace keeps the Agent running on a computer whose disk is full.
//
// On 2026-12-20 a Mac's disk filled; the Agent failed its startup writes,
// exited, and launchd started it again every few seconds until the computer
// dropped offline, with nothing to tell its owner. The Agent now recognises a
// full disk, frees a small reserve it kept for exactly this, waits inside the
// process and tries again, and keeps its service logs from growing without end.
package diskspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// ReserveBytes is held in a file so that, once the disk is full, deleting it
// gives the Agent room for its lease, control file and log lines.
const ReserveBytes = 64 << 20

// LogLimit is the size at which a service log moves to its ".1" copy.
const LogLimit = 10 << 20

const reserveName = "disk-reserve"

// Windows reports a full disk as ERROR_DISK_FULL or ERROR_HANDLE_DISK_FULL.
const (
	windowsDiskFull       = syscall.Errno(112)
	windowsHandleDiskFull = syscall.Errno(39)
)

// Full reports whether err comes from a disk with no space left.
func Full(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ENOSPC) {
		return true
	}
	var errno syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &errno) &&
		(errno == windowsDiskFull || errno == windowsHandleDiskFull)
}

// KeepReserve makes sure dir holds the reserve file. It never fails the
// caller: on a disk without room for it, there is simply no reserve yet.
func KeepReserve(dir string) {
	p := filepath.Join(dir, reserveName)
	if s, e := os.Stat(p); e == nil && s.Size() >= ReserveBytes {
		return
	}
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_WRONLY, 0600)
	if e != nil {
		return
	}
	// Write real bytes rather than a sparse length, so the space is held.
	block := make([]byte, 1<<20)
	var written int64
	for written < ReserveBytes {
		n, e := f.Write(block)
		written += int64(n)
		if e != nil {
			break
		}
	}
	_ = f.Close()
	if written < ReserveBytes {
		_ = os.Remove(p)
	}
}

// FreeReserve deletes the reserve file and says whether there was one.
func FreeReserve(dir string) bool {
	return os.Remove(filepath.Join(dir, reserveName)) == nil
}

// Retry runs try until it succeeds, fails for a reason other than a full disk,
// or ctx ends. On a full disk it frees the reserve in dir once, calls waiting
// with the delay, and waits 5 seconds, doubling to at most 5 minutes.
func Retry(ctx context.Context, dir string, waiting func(time.Duration), try func() error) error {
	delay := 5 * time.Second
	for {
		e := try()
		if !Full(e) {
			return e
		}
		if FreeReserve(dir) {
			continue
		}
		if waiting != nil {
			waiting(delay)
		}
		select {
		case <-ctx.Done():
			return e
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Minute)
	}
}

// RotateLog moves path to path.1 once it passes LogLimit, replacing an older
// copy. Errors are ignored: a log that cannot rotate must not stop the Agent.
func RotateLog(path string) {
	s, e := os.Stat(path)
	if e != nil || s.Size() <= LogLimit {
		return
	}
	_ = os.Remove(path + ".1")
	_ = os.Rename(path, path+".1")
}
