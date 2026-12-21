//go:build darwin

package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

// Input posted from the Agent's own process through CoreGraphics
// (mac_input.go), reached through purego like the reads in mac_cg_darwin.go.
// The events are posted at the HID tap, as a mouse or keyboard sends them,
// so moving to the top of the screen shows the menu bar or a full-screen
// window's title bar as it does for a person.

const (
	cgHIDTap     = 0 // kCGHIDEventTap
	cgScrollLine = 1 // kCGScrollEventUnitLine
)

var errCGEvent = errors.New("CoreGraphics could not make an input event")

var cgIn struct {
	once sync.Once
	err  error

	mouse    func(source uintptr, kind uint32, at cgPoint, button uint32) uintptr
	keyboard func(source uintptr, key uint16, down bool) uintptr
	// CGEventCreateScrollWheelEvent2 (macOS 10.13) takes its three wheels as
	// fixed arguments, unlike the variadic CGEventCreateScrollWheelEvent.
	scroll   func(source uintptr, units, count uint32, wheel1, wheel2, wheel3 int32) uintptr
	setFlags func(event uintptr, flags uint64)
	// CGEventKeyboardSetUnicodeString: what a key event types, as UTF-16.
	unicode  func(event uintptr, length uint64, text *uint16)
	setField func(event uintptr, field uint32, value int64)
	post     func(tap uint32, event uintptr)
}

// loadCGInput finds the input functions once, after the reads (loadCG),
// whose pointer and release it uses.
func loadCGInput() error {
	cgIn.once.Do(func() { cgIn.err = loadCGInputOnce() })
	return cgIn.err
}

func loadCGInputOnce() (err error) {
	if err := loadCG(); err != nil {
		return err
	}
	defer func() {
		// purego panics on a malformed function type; never let that reach the Agent.
		if recover() != nil {
			err = errCG
		}
	}()
	lib, e := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		return errCG
	}
	fn := func(target any, name string) {
		addr, e := purego.Dlsym(lib, name)
		if e != nil || addr == 0 {
			err = errCG
			return
		}
		purego.RegisterFunc(target, addr)
	}
	fn(&cgIn.mouse, "CGEventCreateMouseEvent")
	fn(&cgIn.keyboard, "CGEventCreateKeyboardEvent")
	fn(&cgIn.scroll, "CGEventCreateScrollWheelEvent2")
	fn(&cgIn.setFlags, "CGEventSetFlags")
	fn(&cgIn.unicode, "CGEventKeyboardSetUnicodeString")
	fn(&cgIn.setField, "CGEventSetIntegerValueField")
	fn(&cgIn.post, "CGEventPost")
	return err
}

// cgPoster posts through CoreGraphics; loadCGInput must have succeeded.
type cgPoster struct{}

func (cgPoster) post(e macEvent) error {
	var event uintptr
	switch e.Type {
	case cgKeyDown, cgKeyUp:
		// Typed text goes on a key event for no key in particular.
		event = cgIn.keyboard(0, e.Key, e.Type == cgKeyDown)
		if event != 0 && len(e.Text) > 0 {
			cgIn.unicode(event, uint64(len(e.Text)), &e.Text[0])
		}
	case cgScrollWheel:
		event = cgIn.scroll(0, cgScrollLine, 2, e.Wheel1, e.Wheel2, 0)
	default:
		event = cgIn.mouse(0, e.Type, cgPoint{X: float64(e.X), Y: float64(e.Y)}, e.Button)
	}
	if event == 0 {
		return errCGEvent
	}
	defer cg.release(event)
	if e.Clicks > 0 {
		cgIn.setField(event, cgClickState, e.Clicks)
	}
	// Always set, 0 included: an event made with no source takes the
	// modifiers macOS holds when it is made, and typed text never carries
	// one (macEvent.Text).
	flags := e.Flags
	if len(e.Text) > 0 {
		flags = 0
	}
	cgIn.setFlags(event, uint64(flags))
	cgIn.post(cgHIDTap, event)
	return nil
}

func (cgPoster) pointer() (int, int, bool) {
	x, y, err := cgCursor()
	return x, y, err == nil
}

func (cgPoster) sleep(d time.Duration) { time.Sleep(d) }

// Send posts an action's input in batches and checks for the person between
// batches; each batch also stops if the pointer moves (macRun, input.js).
func (p *macPlatform) Send(steps []Step, abort func() bool) (int, error) {
	batches, err := macBatches(steps)
	if err != nil {
		return 0, err
	}
	return p.sendBatches(batches, abort, true, false)
}

// SendOwner posts one event of the owner's input from Live Desktop, after
// the events before it (ownerBatches), without waiting for the pointer. Its
// text is typed in-process unless an input method is the Mac's input source
// (macKeysGoStraight), and then pasted.
func (p *macPlatform) SendOwner(steps []Step) (int, error) {
	p.ownerMu.Lock()
	defer p.ownerMu.Unlock()
	batches, err := p.owner.ownerBatches(steps, time.Now())
	if err != nil {
		return 0, err
	}
	typing := macHasText(batches) && macKeysGoStraight()
	return p.sendBatches(batches, func() bool { return false }, false, typing)
}

// sendBatches posts each batch in-process, or through input.js for pasted
// text or where CoreGraphics cannot be loaded. check is false only for the
// owner's own input (macRun); typing lets its text be typed (macPostable).
func (p *macPlatform) sendBatches(batches []macBatch, abort func() bool, check, typing bool) (int, error) {
	inProcess := loadCGInput() == nil
	sent := 0
	var placed *[2]int
	for _, batch := range batches {
		if abort() {
			return sent, nil
		}
		var result macResult
		var err error
		p.lastInjected.Store(time.Now().UnixNano())
		switch {
		case len(batch.ops) == 0: // only a modifier pressed or released
		case inProcess && macPostable(batch.ops, typing):
			result, err = macRun(cgPoster{}, batch.ops, placed, check)
		default:
			result, err = macScriptBatch(batch.ops, placed)
		}
		p.lastInjected.Store(time.Now().UnixNano())
		if err != nil {
			return sent, err
		}
		if result.Moved || result.Done < len(batch.ops) {
			return sent, nil
		}
		sent += batch.steps
		if result.Placed {
			placed = &[2]int{result.X, result.Y}
		}
	}
	return sent, nil
}

// macScriptBatch runs one batch through input.js, which pastes text.
func macScriptBatch(ops []macOp, placed *[2]int) (macResult, error) {
	encoded, err := json.Marshal(ops)
	if err != nil {
		return macResult{}, err
	}
	at := ""
	if placed != nil {
		at = fmt.Sprintf(`{"x":%d,"y":%d}`, placed[0], placed[1])
	}
	out, err := jxa("input.js", 60*time.Second, string(encoded), at)
	if err != nil {
		return macResult{}, err
	}
	var result macResult
	if err := json.Unmarshal(out, &result); err != nil {
		return macResult{}, fmt.Errorf("could not read the input result: %v", err)
	}
	return result, nil
}
