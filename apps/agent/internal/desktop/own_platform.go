package desktop

import (
	"errors"
	"fmt"
	"image"
	"time"
	"unicode/utf16"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/screensharing"
)

// ownPlatform sends the owner's Live Desktop input to an own session
// (own_session.go) over its Screen Sharing connection. Windows come from
// this Agent's own platform where it can list them; before this account
// signed in at the computer it cannot, and none are listed.
type ownPlatform struct {
	base platform
	s    OwnSession
	st   *ownState
}

var errOwnUnsupported = errors.New("not available on your own screen opened from Live Desktop")

func (p *ownPlatform) Ready() error { return nil }
func (p *ownPlatform) Start() error { return nil }

func (p *ownPlatform) Displays() ([]Display, error) {
	w, h := p.s.Size()
	if w == 0 || h == 0 {
		return nil, errors.New("your own screen has no picture yet")
	}
	return []Display{{Bounds: Rect{W: w, H: h}, Primary: true}}, nil
}

func (p *ownPlatform) Capture(Rect) (*image.RGBA, error) { return nil, errOwnUnsupported }

func (p *ownPlatform) Windows() ([]Window, error) {
	windows, err := p.base.Windows()
	if err != nil {
		return nil, nil
	}
	return windows, nil
}

func (p *ownPlatform) Elements(Window, int) ([]Element, bool, error) { return nil, false, nil }

func (p *ownPlatform) WindowAt(x, y int) (Window, error) {
	w, err := p.base.WindowAt(x, y)
	if err != nil {
		return Window{}, nil
	}
	return w, nil
}

func (p *ownPlatform) Cursor() (int, int, error) {
	p.st.mu.Lock()
	defer p.st.mu.Unlock()
	if !p.st.moved {
		return 0, 0, errNoPointer
	}
	return p.st.x, p.st.y, nil
}

func (p *ownPlatform) Locked() bool             { return false }
func (p *ownPlatform) LastUserInput() time.Time { return time.Time{} }
func (p *ownPlatform) Focus(Window) error       { return errOwnUnsupported }
func (p *ownPlatform) buttonBit(b string) byte  { return ownButtons[b] }
func (p *ownPlatform) wheel(n int, up, down byte) error {
	bit := up
	if n < 0 {
		bit, n = down, -n
	}
	for range n {
		for _, held := range []byte{bit, 0} {
			if err := p.pointer(-1, -1, held, true); err != nil {
				return err
			}
		}
	}
	return nil
}

var ownButtons = map[string]byte{
	"left": screensharing.ButtonLeft, "middle": screensharing.ButtonMiddle, "right": screensharing.ButtonRight,
}

// pointer sends the pointer at x, y (-1 keeps it where it is) with the held
// buttons plus extra; extra is a wheel notch when wheel is true.
func (p *ownPlatform) pointer(x, y int, extra byte, wheel bool) error {
	p.st.mu.Lock()
	if x >= 0 {
		p.st.x, p.st.y, p.st.moved = x, y, true
	}
	x, y, buttons := p.st.x, p.st.y, p.st.buttons
	p.st.mu.Unlock()
	if wheel {
		buttons |= extra
	}
	return p.s.Pointer(x, y, buttons)
}

func (p *ownPlatform) Send(steps []Step, abort func() bool) (int, error) {
	for i, step := range steps {
		if abort() {
			return i, nil
		}
		if err := p.send(step); err != nil {
			return i, err
		}
	}
	return len(steps), nil
}

func (p *ownPlatform) send(step Step) error {
	switch step.Kind {
	case StepMove:
		return p.pointer(step.X, step.Y, 0, false)
	case StepButtonDown, StepButtonUp:
		bit := p.buttonBit(step.Button)
		p.st.mu.Lock()
		if step.Kind == StepButtonDown {
			p.st.buttons |= bit
		} else {
			p.st.buttons &^= bit
		}
		p.st.mu.Unlock()
		return p.pointer(-1, -1, 0, false)
	case StepWheel:
		if err := p.wheel(step.DY, screensharing.ButtonWheelUp, screensharing.ButtonWheelDown); err != nil {
			return err
		}
		return p.wheel(step.DX, screensharing.ButtonWheelRight, screensharing.ButtonWheelLeft)
	case StepKeyDown, StepKeyUp:
		sym, ok := ownKeysym(step.Key)
		if !ok {
			return fmt.Errorf("the key %q cannot be sent to your own screen", step.Key)
		}
		return p.s.Key(sym, step.Kind == StepKeyDown)
	case StepChar:
		return p.char(step.Char)
	case StepPause:
		time.Sleep(step.Pause)
	}
	return nil
}

// char types one UTF-16 code unit: printable ASCII as a US keyboard types
// it, anything else as its Unicode keysym. A surrogate cannot be typed.
func (p *ownPlatform) char(unit uint16) error {
	r := rune(unit)
	if utf16.IsSurrogate(r) {
		return errors.New("that character cannot be typed on your own screen")
	}
	if screensharing.CanType(string(r)) {
		return p.s.Type(string(r))
	}
	sym := uint32(r)
	if r > 0xff {
		sym = 0x01000000 + uint32(r)
	}
	if err := p.s.Key(sym, true); err != nil {
		return err
	}
	return p.s.Key(sym, false)
}

// ownKeysym is the X11 keysym of a key name (keyNames). "win" is Command.
func ownKeysym(name string) (uint32, bool) {
	if len(name) == 1 && (name[0] >= 'a' && name[0] <= 'z' || name[0] >= '0' && name[0] <= '9') {
		return uint32(name[0]), true
	}
	if len(name) >= 2 && len(name) <= 3 && name[0] == 'f' {
		var n int
		if _, err := fmt.Sscanf(name[1:], "%d", &n); err == nil && n >= 1 && n <= 12 {
			return uint32(0xffbd + n), true
		}
	}
	sym, ok := ownKeysyms[name]
	return sym, ok
}

var ownKeysyms = map[string]uint32{
	"ctrl": 0xffe3, "alt": 0xffe9, "shift": 0xffe1, "win": 0xffeb, "menu": 0xff67,
	"enter": 0xff0d, "tab": 0xff09, "escape": 0xff1b, "backspace": 0xff08, "space": 0x20,
	"pageup": 0xff55, "pagedown": 0xff56, "end": 0xff57, "home": 0xff50,
	"left": 0xff51, "up": 0xff52, "right": 0xff53, "down": 0xff54, "insert": 0xff63, "delete": 0xffff,
}
