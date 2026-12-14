//go:build darwin

package mackeys

import (
	"errors"
	"os/exec"
	"runtime"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/ebitengine/purego"
)

// Virtual key codes and event flags.
const (
	KeyA       = 0
	KeyQ       = 12
	KeyReturn  = 36
	KeyTab     = 48
	KeyDelete  = 51
	KeyEscape  = 53
	KeyCommand = 55
	KeyControl = 59
	FlagCtrl   = 1 << 18 // kCGEventFlagMaskControl
	FlagCmd    = 1 << 20 // kCGEventFlagMaskCommand
)

const (
	hidTap   = 0 // kCGHIDEventTap
	keyPause = 12 * time.Millisecond
	// WakeSettle is how long the display takes to show a password field
	// after Wake.
	WakeSettle = 700 * time.Millisecond
	caffeinate = "/usr/bin/caffeinate"
)

var keys struct {
	once sync.Once
	err  error

	create  func(source uintptr, key uint16, down bool) uintptr
	unicode func(event uintptr, length uint64, chars *uint16)
	flags   func(event uintptr, flags uint64)
	post    func(tap uint32, event uintptr)
	release func(ref uintptr)
}

// Load finds the CoreGraphics functions once; every other function needs it.
func Load() error {
	keys.once.Do(func() { keys.err = load() })
	return keys.err
}

func load() (err error) {
	unavailable := errors.New("CoreGraphics keyboard events are unavailable on this Mac")
	defer func() {
		// purego panics on a malformed function type; never let that reach the Agent.
		if recover() != nil {
			err = unavailable
		}
	}()
	libs := map[string]uintptr{}
	for _, name := range []string{"CoreFoundation", "CoreGraphics"} {
		handle, e := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			return unavailable
		}
		libs[name] = handle
	}
	fn := func(target any, lib, name string) {
		addr, e := purego.Dlsym(libs[lib], name)
		if e != nil || addr == 0 {
			err = unavailable
			return
		}
		purego.RegisterFunc(target, addr)
	}
	fn(&keys.create, "CoreGraphics", "CGEventCreateKeyboardEvent")
	fn(&keys.unicode, "CoreGraphics", "CGEventKeyboardSetUnicodeString")
	fn(&keys.flags, "CoreGraphics", "CGEventSetFlags")
	fn(&keys.post, "CoreGraphics", "CGEventPost")
	fn(&keys.release, "CoreFoundation", "CFRelease")
	return err
}

// post sends one key event.
func post(key uint16, down bool, flags uint64, text []uint16) error {
	event := keys.create(0, key, down)
	if event == 0 {
		return errors.New("could not make a key event")
	}
	keys.flags(event, flags)
	if len(text) > 0 {
		keys.unicode(event, uint64(len(text)), &text[0])
	}
	keys.post(hidTap, event)
	keys.release(event)
	runtime.KeepAlive(text)
	return nil
}

// Key posts one key press and release. text, when given, is the UTF-16 the
// key types whatever the keyboard layout.
func Key(key uint16, flags uint64, text []uint16) error {
	for _, down := range []bool{true, false} {
		if err := post(key, down, flags, text); err != nil {
			return err
		}
		time.Sleep(keyPause)
	}
	return nil
}

// ErrStopped: TypePassword stopped because the field it types into was no
// longer in front. Nothing more was typed and Return was not pressed.
var ErrStopped = errors.New("stopped typing: the password field is no longer in front")

func always() bool { return true }

// keyWhile presses one key only while still says yes.
func keyWhile(still func() bool, key uint16, flags uint64, text []uint16) error {
	if !still() {
		return ErrStopped
	}
	return Key(key, flags, text)
}

// Type types UTF-16 text one character (one or two units) at a time.
func Type(units []uint16) error { return typeWhile(always, units) }

func typeWhile(still func() bool, units []uint16) error {
	for i := 0; i < len(units); {
		n := 1
		if utf16.IsSurrogate(rune(units[i])) && i+1 < len(units) {
			n = 2
		}
		if err := keyWhile(still, 0, 0, units[i:i+n]); err != nil {
			return err
		}
		i += n
	}
	return nil
}

// TypePassword clears the focused field, types password and presses Return,
// asking still before every key, Command-A and Delete included: keys meant
// for a password field must never reach an app that took its place. As soon
// as still says no it returns ErrStopped, with nothing more typed and Return
// not pressed. Its UTF-16 copy is wiped afterwards.
func TypePassword(password string, still func() bool) error {
	if err := clearField(still); err != nil {
		return err
	}
	units := utf16.Encode([]rune(password))
	defer clear(units)
	if err := typeWhile(still, units); err != nil {
		return err
	}
	return keyWhile(still, KeyReturn, 0, nil)
}

// ClearField removes anything typed into the focused field.
func ClearField() error { return clearField(always) }

func clearField(still func() bool) error {
	if err := keyWhile(still, KeyA, FlagCmd, []uint16{'a'}); err != nil {
		return err
	}
	return keyWhile(still, KeyDelete, 0, nil)
}

// Wake declares user activity for seconds, which turns the display on and
// shows a password field. caffeinate holds the assertion for its lifetime,
// so it is started and left to end on its own (-t), then reaped.
func Wake(seconds string) error {
	cmd := exec.Command(caffeinate, "-u", "-t", seconds)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// LockScreen locks the screen with Control-Command-Q, pressed as a person
// does: the system's shortcut needs Control and Command themselves held down,
// not only their flags on the Q.
func LockScreen() error {
	for _, step := range []struct {
		key   uint16
		down  bool
		flags uint64
	}{
		{KeyControl, true, FlagCtrl},
		{KeyCommand, true, FlagCtrl | FlagCmd},
		{KeyQ, true, FlagCtrl | FlagCmd},
		{KeyQ, false, FlagCtrl | FlagCmd},
		{KeyCommand, false, FlagCtrl},
		{KeyControl, false, 0},
	} {
		if err := post(step.key, step.down, step.flags, nil); err != nil {
			return err
		}
		time.Sleep(40 * time.Millisecond)
	}
	return nil
}
