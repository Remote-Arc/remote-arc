//go:build windows && (amd64 || arm64)

package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

const hungWindowEnv = "REMOTEARC_TEST_HUNG_WINDOW"

// TestWindowOfAnotherProgram is that other program: the test below starts it.
// It shows a minimized window with a button and answers no message, until a
// line on its input tells it to.
func TestWindowOfAnotherProgram(t *testing.T) {
	if os.Getenv(hungWindowEnv) != "1" {
		t.Skip("started by TestWindowsDesktopAgainstARealWindowThatDoesNotAnswer")
	}
	runtime.LockOSThread()
	module, _, _ := procGetModuleHandleW.Call(0)
	create := func(class, text string, style, x, y, w, h, parent uintptr) uintptr {
		hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(class))), uintptr(unsafe.Pointer(utf16Ptr(text))), style, x, y, w, h, parent, 0, module, 0)
		return hwnd
	}
	const visible, overlapped, child, minimized = 0x10000000, 0x00CF0000, 0x40000000, 0x20000000
	top := create("STATIC", "Remote Arc hung window", visible|overlapped|minimized, 160, 160, 420, 200, 0)
	create("BUTTON", "Remote Arc hung button", visible|child, 20, 20, 220, 40, top)
	pump := func() {
		var msg winMsg
		for {
			if got, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); got == 0 { // PM_REMOVE
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
	for range 20 {
		pump()
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Printf("window %d\n", top)
	in := bufio.NewReader(os.Stdin)
	in.ReadString('\n') // hangs here
	ended := make(chan struct{})
	go func() { io.Copy(io.Discard, in); close(ended) }()
	for {
		select {
		case <-ended:
			return
		case <-time.After(5 * time.Millisecond):
			pump()
		}
	}
}

// Windows takes the shorter times, so the thread that reads windows is soon free
// again after one that does not answer.
func TestReadingAWindowHasTheShorterTimes(t *testing.T) {
	var w worker
	if err := w.do(func() error {
		object := newUIAutomation()
		if object == 0 {
			return errors.New("UI Automation is not available")
		}
		defer release(object)
		for method, want := range map[int]time.Duration{uiaGetConnectionTimeout: connectionTimeout, uiaGetTransactionTimeout: transactionTimeout} {
			got := new(uint32)
			if err := comCall(object, method, uintptr(unsafe.Pointer(got))); err != nil {
				return err
			}
			if time.Duration(*got)*time.Millisecond != want {
				return fmt.Errorf("method %d says %d ms, want %v", method, *got, want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsDesktopAgainstARealWindowThatDoesNotAnswer(t *testing.T) {
	needsDesktop(t)
	p := &windowsPlatform{}
	program := exec.Command(os.Args[0], "-test.run=^TestWindowOfAnotherProgram$")
	program.Env = append(os.Environ(), hungWindowEnv+"=1")
	program.Stderr = os.Stderr
	in, _ := program.StdinPipe()
	out, _ := program.StdoutPipe()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); program.Wait() })
	var hwnd uintptr
	for lines := bufio.NewScanner(out); hwnd == 0; {
		if !lines.Scan() {
			t.Fatal("the other program showed no window")
		}
		fmt.Sscanf(lines.Text(), "window %d", &hwnd)
	}
	window := Window{Handle: hwnd}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic == 0 {
		t.Fatal("the window is not minimized")
	}

	// It hangs now, and is asked to come forward and to say what it shows.
	// Meanwhile the computer can be seen and used.
	type answer struct {
		err   error
		after time.Duration
	}
	hung := time.Now()
	begin := func(ask func() error) chan answer {
		done := make(chan answer, 1)
		go func() { err := ask(); done <- answer{err, time.Since(hung).Round(time.Millisecond)} }()
		return done
	}
	focused := begin(func() error { return p.Focus(window) })
	read := begin(func() error { _, _, err := p.Elements(window, 50); return err })
	seen := begin(func() error {
		for range 20 {
			if _, _, err := p.Cursor(); err != nil {
				return err
			}
			if _, err := p.Displays(); err != nil {
				return err
			}
			if _, err := p.Windows(); err != nil {
				return err
			}
			time.Sleep(20 * time.Millisecond)
		}
		return nil
	})
	var took []string
	defer func() {
		end := "ran to its end"
		if t.Failed() {
			end = "failed"
		}
		notice(t, end+": "+strings.Join(took, ", "))
	}()
	within := func(what string, done chan answer) error {
		t.Helper()
		select {
		case got := <-done:
			t.Logf("%s after %v: %v", what, got.after, got.err)
			took = append(took, fmt.Sprintf("%s after %v", what, got.after))
			return got.err
		case <-time.After(20 * time.Second):
			t.Fatalf("%s still waits for the window that does not answer", what)
			return nil
		}
	}
	if err := within("the screen was looked at 20 times", seen); err != nil {
		t.Fatal(err)
	}
	if err := within("bringing the window forward given up", focused); err == nil {
		t.Fatal("a window that hangs came forward")
	}
	if err := within("reading its controls given up", read); err != errNoAnswer {
		t.Fatalf("the AI is not told that the app does not answer: %v", err)
	}

	// It answers again, and so does everything that asks it.
	io.WriteString(in, "\n")
	woke := time.Now()
	for end := woke.Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		elements, _, err := p.Elements(window, 50)
		if err == nil && len(elements) > 0 {
			took = append(took, fmt.Sprintf("%d controls read %v after it answered again", len(elements), time.Since(woke).Round(time.Millisecond)))
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the window answers again, but its controls cannot be read: %v", err)
		}
	}
}
