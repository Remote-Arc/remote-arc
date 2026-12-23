//go:build windows && (amd64 || arm64)

package desktop

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// worker runs calls one at a time on one OS thread that is per-monitor DPI
// aware and in the COM multithreaded apartment, so coordinates are physical
// pixels everywhere. Every capture and input call shares one; reading a
// window's controls and bringing one forward each have their own, because
// they wait for the window's program.
type worker struct {
	once sync.Once
	jobs chan func()
	dpi  bool
}

func (w *worker) do(job func() error) error {
	w.once.Do(func() {
		w.jobs = make(chan func())
		ready := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			if procSetThreadDpiAwarenessContext.Find() == nil {
				previous, _, _ := procSetThreadDpiAwarenessContext.Call(dpiPerMonitorV2)
				w.dpi = previous != 0
			}
			procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
			close(ready)
			for job := range w.jobs {
				job()
			}
		}()
		<-ready
	})
	done := make(chan error, 1)
	w.jobs <- func() { done <- job() }
	return <-done
}

// watcher owns the low-level input hooks. Hooks must be answered fast, so
// this thread does nothing else.
type watcher struct {
	once     sync.Once
	err      error
	lastUser atomic.Int64 // unix nanoseconds of the last physical input
	// injected counts hook events that carried an injected flag, which is
	// how the Agent's own SendInput arrives.
	injected atomic.Int64
}

var theWatcher watcher

var (
	mouseHookCallback = syscall.NewCallback(func(code, wparam, lparam uintptr) uintptr {
		if int32(code) >= 0 {
			info := (*mouseHookInfo)(at(lparam))
			theWatcher.record(info.Flags, llmhfInjected|llmhfLowerInjected)
		}
		r, _, _ := procCallNextHookEx.Call(0, code, wparam, lparam)
		return r
	})
	keyboardHookCallback = syscall.NewCallback(func(code, wparam, lparam uintptr) uintptr {
		if int32(code) >= 0 {
			info := (*keyboardHookInfo)(at(lparam))
			theWatcher.record(info.Flags, llkhfInjected|llkhfLowerInjected)
		}
		r, _, _ := procCallNextHookEx.Call(0, code, wparam, lparam)
		return r
	})
)

// record sorts one hook event: input with an injected flag is a program's,
// the Agent's included; anything else is the person's.
func (w *watcher) record(flags, injectedMask uint32) {
	if flags&injectedMask != 0 {
		w.injected.Add(1)
		return
	}
	w.lastUser.Store(time.Now().UnixNano())
}

// start installs the hooks. Desktop control stays off if the hooks cannot be installed: without them the
// Agent could not tell when the person takes over.
func (w *watcher) start() error {
	w.once.Do(func() {
		result := make(chan error, 1)
		go func() {
			runtime.LockOSThread()
			if procSetThreadDpiAwarenessContext.Find() == nil {
				procSetThreadDpiAwarenessContext.Call(dpiPerMonitorV2)
			}
			module, _, _ := procGetModuleHandleW.Call(0)
			mouse, _, _ := procSetWindowsHookExW.Call(whMouseLL, mouseHookCallback, module, 0)
			keyboard, _, _ := procSetWindowsHookExW.Call(whKeyboardLL, keyboardHookCallback, module, 0)
			if mouse == 0 || keyboard == 0 {
				result <- errors.New("Windows did not allow the Agent to watch for the user's mouse and keyboard, so desktop control stays off")
				return
			}
			result <- nil
			var msg winMsg
			for {
				r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
				if int32(r) <= 0 {
					return
				}
				procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
				procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
			}
		}()
		w.err = <-result
	})
	return w.err
}
