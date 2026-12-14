//go:build darwin

package desktop

import (
	"errors"
	"math"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// In-process CoreGraphics reads on a Mac. displays.js, cursor.js and
// windows.js each start osascript and take 100 to 160 ms; these read the
// same CoreGraphics values in well under a millisecond, which a 60 fps
// Live Desktop stream and its pointer updates need. The Agent is built
// without cgo, so the functions are reached through purego. Each caller
// falls back to its script when they cannot load.

type cgPoint struct{ X, Y float64 }

type cgRect struct{ X, Y, W, H float64 }

const (
	cfUTF8          = 0x08000100 // kCFStringEncodingUTF8
	cfSInt64        = 4          // kCFNumberSInt64Type
	cfFloat64       = 6          // kCFNumberFloat64Type
	cgOnScreenOnly  = 1          // kCGWindowListOptionOnScreenOnly
	cgNoDesktop     = 16         // kCGWindowListExcludeDesktopElements
	cgHIDState      = 1          // kCGEventSourceStateHIDSystemState
	cgAnyInput      = ^uint32(0) // kCGAnyInputEventType
	cgMaxDisplays   = 32
	cgShortString   = 256
	cgLongString    = 4096
	screenSaverName = "ScreenSaverEngine"
)

var errCG = errors.New("CoreGraphics could not be read")

var cg struct {
	once sync.Once
	err  error

	release     func(ref uintptr)
	typeOf      func(ref uintptr) uintptr
	arrayCount  func(array uintptr) int
	arrayAt     func(array uintptr, index int) uintptr
	dictValue   func(dict, key uintptr) uintptr
	numberValue func(number uintptr, kind int, out unsafe.Pointer) bool
	boolValue   func(value uintptr) bool
	cString     func(str uintptr, buf *byte, size int, encoding uint32) bool
	newString   func(alloc uintptr, text *byte, encoding uint32) uintptr

	eventCreate    func(source uintptr) uintptr
	eventLocation  func(event uintptr) cgPoint
	idleSeconds    func(state int32, kind uint32) float64
	activeDisplays func(max uint32, ids *uint32, count *uint32) int32
	displayBounds  func(display uint32) cgRect
	mainDisplay    func() uint32
	mirrors        func(display uint32) uint32
	windowList     func(option, relativeTo uint32) uintptr
	rectFromDict   func(dict uintptr, rect *cgRect) bool
	session        func() uintptr

	// CoreFoundation type numbers.
	numberType, stringType, boolType, dictType uintptr
	// Window list and session keys.
	keyNumber, keyOwner, keyPID, keyLayer, keyAlpha, keyBounds uintptr
	keyOnConsole, keyLocked, keyUser                           uintptr
}

func loadCG() error {
	cg.once.Do(func() { cg.err = loadCGOnce() })
	return cg.err
}

func loadCGOnce() (err error) {
	defer func() {
		// purego panics on a malformed function type; never let that reach the Agent.
		if recover() != nil {
			err = errCG
		}
	}()
	libs := map[string]uintptr{}
	for _, name := range []string{"CoreFoundation", "CoreGraphics"} {
		handle, e := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			return errCG
		}
		libs[name] = handle
	}
	fn := func(target any, lib, name string) {
		addr, e := purego.Dlsym(libs[lib], name)
		if e != nil || addr == 0 {
			err = errCG
			return
		}
		purego.RegisterFunc(target, addr)
	}
	var numberID, stringID, boolID, dictID func() uintptr
	fn(&cg.release, "CoreFoundation", "CFRelease")
	fn(&cg.typeOf, "CoreFoundation", "CFGetTypeID")
	fn(&numberID, "CoreFoundation", "CFNumberGetTypeID")
	fn(&stringID, "CoreFoundation", "CFStringGetTypeID")
	fn(&boolID, "CoreFoundation", "CFBooleanGetTypeID")
	fn(&dictID, "CoreFoundation", "CFDictionaryGetTypeID")
	fn(&cg.arrayCount, "CoreFoundation", "CFArrayGetCount")
	fn(&cg.arrayAt, "CoreFoundation", "CFArrayGetValueAtIndex")
	fn(&cg.dictValue, "CoreFoundation", "CFDictionaryGetValue")
	fn(&cg.numberValue, "CoreFoundation", "CFNumberGetValue")
	fn(&cg.boolValue, "CoreFoundation", "CFBooleanGetValue")
	fn(&cg.cString, "CoreFoundation", "CFStringGetCString")
	fn(&cg.newString, "CoreFoundation", "CFStringCreateWithCString")
	fn(&cg.eventCreate, "CoreGraphics", "CGEventCreate")
	fn(&cg.eventLocation, "CoreGraphics", "CGEventGetLocation")
	fn(&cg.idleSeconds, "CoreGraphics", "CGEventSourceSecondsSinceLastEventType")
	fn(&cg.activeDisplays, "CoreGraphics", "CGGetActiveDisplayList")
	fn(&cg.displayBounds, "CoreGraphics", "CGDisplayBounds")
	fn(&cg.mainDisplay, "CoreGraphics", "CGMainDisplayID")
	fn(&cg.mirrors, "CoreGraphics", "CGDisplayMirrorsDisplay")
	fn(&cg.windowList, "CoreGraphics", "CGWindowListCopyWindowInfo")
	fn(&cg.rectFromDict, "CoreGraphics", "CGRectMakeWithDictionaryRepresentation")
	fn(&cg.session, "CoreGraphics", "CGSessionCopyCurrentDictionary")
	if err != nil {
		return err
	}
	cg.numberType, cg.stringType, cg.boolType, cg.dictType = numberID(), stringID(), boolID(), dictID()
	// The window keys are exported constants; the session keys are only
	// macros, so their strings are made once and kept.
	for target, name := range map[*uintptr]string{
		&cg.keyNumber: "kCGWindowNumber", &cg.keyOwner: "kCGWindowOwnerName", &cg.keyPID: "kCGWindowOwnerPID",
		&cg.keyLayer: "kCGWindowLayer", &cg.keyAlpha: "kCGWindowAlpha", &cg.keyBounds: "kCGWindowBounds",
	} {
		addr, e := purego.Dlsym(libs["CoreGraphics"], name)
		if e != nil || addr == 0 {
			return errCG
		}
		*target = **(**uintptr)(unsafe.Pointer(&addr))
	}
	for target, name := range map[*uintptr]string{
		&cg.keyOnConsole: "kCGSSessionOnConsoleKey", &cg.keyLocked: "CGSSessionScreenIsLocked", &cg.keyUser: "kCGSSessionUserIDKey",
	} {
		text := append([]byte(name), 0)
		if *target = cg.newString(0, &text[0], cfUTF8); *target == 0 {
			return errCG
		}
	}
	return nil
}

// cgCursor is the pointer in points, as cursor.js reads it.
func cgCursor() (int, int, error) {
	if err := loadCG(); err != nil {
		return 0, 0, err
	}
	event := cg.eventCreate(0)
	if event == 0 {
		return 0, 0, errCG
	}
	defer cg.release(event)
	at := cg.eventLocation(event)
	// JavaScript's Math.round, as cursor.js rounds.
	return int(math.Floor(at.X + 0.5)), int(math.Floor(at.Y + 0.5)), nil
}

// cgDisplays are the displays in points, the main display first, as
// displays.js lists NSScreen's screens: one for each set of mirrored
// displays.
func cgDisplays() ([]Display, error) {
	if err := loadCG(); err != nil {
		return nil, err
	}
	ids := make([]uint32, cgMaxDisplays)
	var count uint32
	if cg.activeDisplays(cgMaxDisplays, &ids[0], &count) != 0 || count == 0 || count > cgMaxDisplays {
		return nil, errCG
	}
	main := cg.mainDisplay()
	displays := []Display{}
	for _, id := range ids[:count] {
		if id != main && cg.mirrors(id) != 0 {
			continue
		}
		r := cg.displayBounds(id)
		d := Display{Bounds: Rect{int(r.X), int(r.Y), int(r.W), int(r.H)}, Primary: id == main}
		if d.Bounds.empty() {
			continue
		}
		if d.Primary {
			displays = append([]Display{d}, displays...)
		} else {
			displays = append(displays, d)
		}
	}
	if len(displays) == 0 || !displays[0].Primary {
		return nil, errCG
	}
	return displays, nil
}

// cgIdle is how long ago the last mouse or keyboard input reached the HID
// system, as IOHIDSystem's HIDIdleTime says.
func cgIdle() (time.Duration, bool) {
	if loadCG() != nil {
		return 0, false
	}
	seconds := cg.idleSeconds(cgHIDState, cgAnyInput)
	if math.IsNaN(seconds) || seconds < 0 || seconds > 1e9 {
		return 0, false
	}
	return time.Duration(seconds * float64(time.Second)), true
}

// cgWindows is the on-screen window list front to back, as windows.js
// reads it, without titles or which app is frontmost: what masking needs.
// A window whose app cannot be read fails the whole list, so no protected
// window is ever missed.
func cgWindows() ([]macWindow, error) {
	if err := loadCG(); err != nil {
		return nil, err
	}
	list := cg.windowList(cgOnScreenOnly|cgNoDesktop, 0)
	if list == 0 {
		return nil, errCG
	}
	defer cg.release(list)
	count := cg.arrayCount(list)
	windows := make([]macWindow, 0, count)
	for i := range count {
		info := cg.arrayAt(list, i)
		if info == 0 || cg.typeOf(info) != cg.dictType {
			return nil, errCG
		}
		w := macWindow{Alpha: 1}
		number, _ := cgNumber(info, cg.keyNumber)
		pid, _ := cgNumber(info, cg.keyPID)
		layer, _ := cgNumber(info, cg.keyLayer)
		w.Number, w.PID, w.Layer = uint64(number), uint32(pid), int(layer)
		if alpha, ok := cgFloat(info, cg.keyAlpha); ok {
			w.Alpha = alpha
		}
		if owner := cg.dictValue(info, cg.keyOwner); owner != 0 {
			name, ok := cgString(owner)
			if !ok {
				return nil, errCG
			}
			w.Owner = name
		}
		var r cgRect
		if bounds := cg.dictValue(info, cg.keyBounds); bounds != 0 && cg.typeOf(bounds) == cg.dictType && cg.rectFromDict(bounds, &r) {
			w.X, w.Y, w.Width, w.Height = r.X, r.Y, r.W, r.H
		}
		windows = append(windows, w)
	}
	return windows, nil
}

// cgSessionUsable reports whether this process's own window server session
// is on the screen and unlocked. Anything it cannot read counts as no.
func cgSessionUsable() bool {
	locked, ok := cgOwnSession()
	return ok && !locked
}

// cgSessionLocked reports whether this process's own window server session
// is on the screen and locked. Anything it cannot read counts as no, and so
// does a screen saver over an unlocked session: only this says a password
// typed now goes into the lock screen.
func cgSessionLocked() bool {
	locked, ok := cgOwnSession()
	return ok && locked
}

// cgOwnSession reads this process's own window server session: ok when it
// is on the screen, is this user's and could be read, and then whether its
// screen is locked.
func cgOwnSession() (locked, ok bool) {
	if loadCG() != nil {
		return false, false
	}
	session := cg.session()
	if session == 0 {
		return false, false
	}
	defer cg.release(session)
	if on, ok := cgBool(session, cg.keyOnConsole); !ok || !on {
		return false, false
	}
	if uid, ok := cgNumber(session, cg.keyUser); !ok || uid != int64(os.Getuid()) {
		return false, false
	}
	// The key is there only while the screen is locked.
	if cg.dictValue(session, cg.keyLocked) == 0 {
		return false, true
	}
	return cgBool(session, cg.keyLocked)
}

func cgNumber(dict, key uintptr) (int64, bool) {
	value := cg.dictValue(dict, key)
	var number int64
	if value == 0 || cg.typeOf(value) != cg.numberType || !cg.numberValue(value, cfSInt64, unsafe.Pointer(&number)) {
		return 0, false
	}
	return number, true
}

func cgFloat(dict, key uintptr) (float64, bool) {
	value := cg.dictValue(dict, key)
	var number float64
	if value == 0 || cg.typeOf(value) != cg.numberType || !cg.numberValue(value, cfFloat64, unsafe.Pointer(&number)) {
		return 0, false
	}
	return number, true
}

func cgBool(dict, key uintptr) (bool, bool) {
	value := cg.dictValue(dict, key)
	switch {
	case value == 0:
		return false, false
	case cg.typeOf(value) == cg.boolType:
		return cg.boolValue(value), true
	case cg.typeOf(value) == cg.numberType:
		var number int64
		ok := cg.numberValue(value, cfSInt64, unsafe.Pointer(&number))
		return number != 0, ok
	}
	return false, false
}

func cgString(value uintptr) (string, bool) {
	if cg.typeOf(value) != cg.stringType {
		return "", false
	}
	for _, size := range []int{cgShortString, cgLongString} {
		buf := make([]byte, size)
		if cg.cString(value, &buf[0], size, cfUTF8) {
			for i, b := range buf {
				if b == 0 {
					return string(buf[:i]), true
				}
			}
		}
	}
	return "", false
}
