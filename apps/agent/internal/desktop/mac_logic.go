package desktop

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// The macOS platform drives the screen through JavaScript for Automation
// (osascript), which reaches CoreGraphics and AppKit without cgo. This file
// holds what does not need macOS, so it is tested on every platform.

// macScripts are the JXA programs the macOS platform runs with osascript.
//
//go:embed mac_scripts/*.js
var macScripts embed.FS

// macKeyCodes are the virtual key codes of a US layout for the key names
// desktop_act accepts, other than the modifiers (macModifierKeys).
var macKeyCodes = map[string]int{
	"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9,
	"b": 11, "q": 12, "w": 13, "e": 14, "r": 15, "y": 16, "t": 17, "1": 18, "2": 19,
	"3": 20, "4": 21, "6": 22, "5": 23, "9": 25, "7": 26, "8": 28, "0": 29, "o": 31,
	"u": 32, "i": 34, "p": 35, "l": 37, "j": 38, "k": 40, "n": 45, "m": 46,
	"enter": 36, "tab": 48, "space": 49, "backspace": 51, "escape": 53, "delete": 117,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121,
	"left": 123, "right": 124, "down": 125, "up": 126, "insert": 114, "menu": 110,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97, "f7": 98,
	"f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
}

// macModifierFlags are CGEventFlags; "win" is Command on a Mac.
var macModifierFlags = map[string]int64{
	"shift": 0x00020000, "ctrl": 0x00040000, "alt": 0x00080000, "win": 0x00100000,
}

// macModifierKeys are the modifiers' own (left-hand) keys, pressed and
// released as a keyboard sends them; keys and clicks between carry the flag.
// A key posted with a modifier's flag leaves macOS holding that modifier until
// its own key comes up: as a flag alone, Command stayed down after Command-V.
var macModifierKeys = map[string]int{
	"shift": 56, "ctrl": 59, "alt": 58, "win": 55,
}

// macOp is one operation the JXA input script performs.
type macOp struct {
	Op     string `json:"op"` // move, down, up, wheel, key, press/release (a modifier), text, pause
	X      int    `json:"x,omitempty"`
	Y      int    `json:"y,omitempty"`
	Button string `json:"button,omitempty"`
	DX     int    `json:"dx,omitempty"`
	DY     int    `json:"dy,omitempty"`
	Clicks int    `json:"clicks,omitempty"`
	Code   int    `json:"code,omitempty"`
	Flags  int64  `json:"flags,omitempty"`
	Text   string `json:"text,omitempty"`
	MS     int    `json:"ms,omitempty"`
}

// macBatch is a run of operations sent in one osascript call, and how many
// of the original steps it covers, so input can stop between batches.
type macBatch struct {
	ops   []macOp
	steps int
}

const macBatchOps = 24

// typedRunes are the typed Enter and Tab presses as text.
var typedRunes = map[string]uint16{"enter": '\n', "tab": '\t'}

// typedTextFollows reports whether more typed characters come after steps[i]
// before any other input: only then does a typed Enter or Tab join the text.
func typedTextFollows(steps []Step, i int) bool {
	for _, next := range steps[i+1:] {
		switch {
		case next.Kind == StepChar:
			return true
		case next.Kind == StepPause, next.Typed:
		default:
			return false
		}
	}
	return false
}

// macInputState is what turning steps into operations carries from one step
// to the next: the modifiers and the button held, the pointer, and the
// button last released there with its click count. An AI's action starts
// from nothing; the owner's input, which comes one event at a time, carries
// it from one event to the next (ownerBatches).
type macInputState struct {
	flags        int64
	x, y         int
	held, lastUp string
	clicks       int
	// upAt is when the owner last released a button.
	upAt time.Time
}

// macDoubleClick is how soon after a release the owner's next press there
// continues a double or triple click, as macOS's default double-click speed.
const macDoubleClick = 500 * time.Millisecond

// macBatches turns an action's steps into operations, starting from nothing.
func macBatches(steps []Step) ([]macBatch, error) {
	var state macInputState
	return state.batches(steps)
}

// ownerBatches turns one event of the owner's input into operations, after
// the events before it: a button pressed in one event and released in a
// later one drags the moves between, a modifier pressed before a key is
// held on it, and a press within macDoubleClick of the last release at the
// same point is the next click of a double click, as macOS counts a
// person's clicks.
func (st *macInputState) ownerBatches(steps []Step, now time.Time) ([]macBatch, error) {
	if now.Sub(st.upAt) > macDoubleClick {
		st.lastUp = ""
	}
	batches, err := st.batches(steps)
	if err != nil {
		return nil, err
	}
	for _, step := range steps {
		if step.Kind == StepButtonUp {
			st.upAt = now
		}
	}
	return batches, nil
}

// batches turns steps into JXA operations, from st, and leaves st as the
// steps leave it; on an error st is unchanged. A held modifier becomes a flag
// on the next key or click, consecutive characters become one text operation
// (the pauses between them are left to the system), and a typed Enter or Tab
// with more typed text after it joins that text: the text is pasted, and an
// input method can swallow a key press between two pastes. A typed Enter at
// the end stays a key press, so it still submits a form. The pointer position
// is carried onto button events, which CoreGraphics needs. A move while a
// button is held is a drag, and a press where the last one was released
// counts as the next click of a double or triple click.
func (st *macInputState) batches(steps []Step) ([]macBatch, error) {
	batches := []macBatch{}
	current := macBatch{}
	flags, x, y := st.flags, st.x, st.y
	held, lastUp, clicks := st.held, st.lastUp, st.clicks
	text := []uint16{}
	textSteps := 0
	flushText := func() {
		if len(text) == 0 {
			return
		}
		current.ops = append(current.ops, macOp{Op: "text", Text: string(utf16.Decode(text))})
		current.steps += textSteps
		text, textSteps = text[:0], 0
	}
	flush := func() {
		flushText()
		if len(current.ops) > 0 || current.steps > 0 {
			batches = append(batches, current)
		}
		current = macBatch{}
	}
	for i, step := range steps {
		if r, ok := typedRunes[step.Key]; ok && step.Typed && flags == 0 && typedTextFollows(steps, i) {
			if step.Kind == StepKeyDown {
				text = append(text, r)
			}
			textSteps++
			continue
		}
		if step.Kind == StepChar {
			text = append(text, step.Char)
			textSteps++
			continue
		}
		if step.Kind == StepPause && len(text) > 0 {
			textSteps++
			continue
		}
		flushText()
		switch step.Kind {
		case StepMove:
			if step.X != x || step.Y != y {
				lastUp = ""
			}
			x, y = step.X, step.Y
			current.ops = append(current.ops, macOp{Op: "move", X: x, Y: y, Button: held, Flags: flags})
		case StepButtonDown:
			if !macButton(step.Button) {
				return nil, fmt.Errorf("unknown mouse button %q", step.Button)
			}
			if lastUp == step.Button {
				clicks++
			} else {
				clicks = 1
			}
			held = step.Button
			current.ops = append(current.ops, macOp{Op: "down", X: x, Y: y, Button: step.Button, Clicks: clicks, Flags: flags})
		case StepButtonUp:
			if !macButton(step.Button) {
				return nil, fmt.Errorf("unknown mouse button %q", step.Button)
			}
			held, lastUp = "", step.Button
			current.ops = append(current.ops, macOp{Op: "up", X: x, Y: y, Button: step.Button, Clicks: max(clicks, 1), Flags: flags})
		case StepWheel:
			current.ops = append(current.ops, macOp{Op: "wheel", X: x, Y: y, DX: step.DX, DY: step.DY, Flags: flags})
		case StepKeyDown:
			lastUp = ""
			if flag, ok := macModifierFlags[step.Key]; ok {
				// Held already (the owner's key repeating): pressed once.
				if flags&flag == 0 {
					flags |= flag
					current.ops = append(current.ops, macOp{Op: "press", Code: macModifierKeys[step.Key], Flags: flags})
				}
				break
			}
			code, ok := macKeyCodes[step.Key]
			if !ok {
				return nil, fmt.Errorf("unknown key %q", step.Key)
			}
			current.ops = append(current.ops, macOp{Op: "key", Code: code, Flags: flags})
		case StepKeyUp:
			// Released even when not held here: letting go of what a stopped
			// action left down starts from nothing (releaseHeld).
			if flag, ok := macModifierFlags[step.Key]; ok {
				flags &^= flag
				current.ops = append(current.ops, macOp{Op: "release", Code: macModifierKeys[step.Key], Flags: flags})
			}
		case StepPause:
			current.ops = append(current.ops, macOp{Op: "pause", MS: int(step.Pause.Milliseconds())})
		default:
			return nil, fmt.Errorf("unknown input step %d", step.Kind)
		}
		current.steps++
		if len(current.ops) >= macBatchOps {
			flush()
		}
	}
	flush()
	st.flags, st.x, st.y = flags, x, y
	st.held, st.lastUp, st.clicks = held, lastUp, clicks
	return batches, nil
}

func macButton(name string) bool { return name == "left" || name == "right" || name == "middle" }

// macWindow is one entry the JXA window script prints.
type macWindow struct {
	Number     uint64  `json:"number"`
	Owner      string  `json:"owner"`
	PID        uint32  `json:"pid"`
	Name       string  `json:"name"`
	Layer      int     `json:"layer"`
	Alpha      float64 `json:"alpha"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
	Foreground bool    `json:"foreground"`
}

// macScreenSaver is the screen saver's process, and the owner of its window.
const macScreenSaver = "ScreenSaverEngine"

// macScreenSaverShown reports whether the screen saver has a window on the
// screen, which counts as locked.
func macScreenSaverShown(raw []macWindow) bool {
	for _, w := range raw {
		if strings.EqualFold(w.Owner, macScreenSaver) {
			return true
		}
	}
	return false
}

// parseMacWindows reads the window script's JSON: on-screen windows, front
// to back. Menu bars, the Dock and other system layers are left out, except
// a password or sign-in prompt, which must stay visible to be protected.
func parseMacWindows(data []byte) ([]Window, error) {
	var raw []macWindow
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("could not read the window list: %v", err)
	}
	return macWindowsFrom(raw), nil
}

// macKeyboardWindows is the window list (macWindowsFrom) with the window
// keys go to marked in front: the first one, front to back, of the ordinary
// windows and every protected app's window at any layer. The front window
// is the key window of the app in front, and a password prompt or a
// password manager's panel floating over it counts as where keys go, so
// typing is refused there too. windows.js marks the front app's own first
// ordinary window instead, which missed a system password prompt (above
// the ordinary windows); it needs a script, where this needs only the
// window list read in-process.
func macKeyboardWindows(raw []macWindow) []Window {
	windows := macWindowsFrom(raw)
	for i := range windows {
		windows[i].Foreground = i == 0
	}
	return windows
}

// macWindowsFrom keeps the windows desktop control works with from a
// CoreGraphics window list, front to back: ordinary windows, and any
// protected app's, whatever its layer, so it is masked.
func macWindowsFrom(raw []macWindow) []Window {
	windows := []Window{}
	foreground := false
	for _, w := range raw {
		app := strings.ToLower(strings.TrimSpace(w.Owner))
		if w.Layer != 0 && !protected(app) {
			continue
		}
		if w.Width < 1 || w.Height < 1 || w.Alpha <= 0 {
			continue
		}
		out := Window{
			Handle: uintptr(w.Number),
			Title:  w.Name,
			App:    app,
			PID:    w.PID,
			Bounds: Rect{int(w.X), int(w.Y), int(w.Width), int(w.Height)},
		}
		if out.Title == "" {
			out.Title = w.Owner
		}
		// The front window of the front app has keyboard focus.
		if w.Foreground && !foreground && w.Layer == 0 {
			out.Foreground, foreground = true, true
		}
		windows = append(windows, out)
	}
	return windows
}

// parseMacDisplays reads the display script's JSON, in points with the origin at
// the top left of the main display, as CoreGraphics events use.
func parseMacDisplays(data []byte) ([]Display, error) {
	var raw []struct {
		X      float64 `json:"x"`
		Y      float64 `json:"y"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
		Main   bool    `json:"main"`
	}
	if err := json.Unmarshal(data, &raw); err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("could not read the displays: %v", err)
	}
	displays := []Display{}
	for _, d := range raw {
		displays = append(displays, Display{Bounds: Rect{int(d.X), int(d.Y), int(d.Width), int(d.Height)}, Primary: d.Main})
	}
	return displays, nil
}

var (
	macIdleTime     = regexp.MustCompile(`"HIDIdleTime"\s*=\s*([0-9]+)`)
	macConsoleEntry = regexp.MustCompile(`\{[^{}]+\}`)
	macConsoleUID   = regexp.MustCompile(`"kCGSSessionUserIDKey"\s*=\s*([0-9]+)`)
	macOnConsole    = regexp.MustCompile(`"kCGSSessionOnConsoleKey"\s*=\s*Yes`)
	macConsoleName  = regexp.MustCompile(`"kCGSSessionUserNameKey"\s*=\s*"[^"]+"`)
	macScreenLocked = regexp.MustCompile(`"CGSSessionScreenIsLocked"\s*=\s*Yes`)
	macLoginNotDone = regexp.MustCompile(`"kCGSessionLoginDoneKey"\s*=\s*No`)
)

// parseMacIdle reads HIDIdleTime, in nanoseconds, from `ioreg -c IOHIDSystem`.
func parseMacIdle(data []byte) (time.Duration, bool) {
	match := macIdleTime.FindSubmatch(data)
	if len(match) != 2 {
		return 0, false
	}
	idle, err := strconv.ParseUint(string(match[1]), 10, 63)
	if err != nil {
		return 0, false
	}
	return time.Duration(idle), true
}

// macHasSession reports whether uid has a window server session in the
// console users from `ioreg -n Root -d 1 -l`, on the screen or switched out.
func macHasSession(data []byte, uid int) bool {
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, `"IOConsoleUsers"`) {
			continue
		}
		for _, entry := range macConsoleEntry.FindAllString(line, -1) {
			if match := macConsoleUID.FindStringSubmatch(entry); len(match) == 2 && match[1] == strconv.Itoa(uid) {
				return true
			}
		}
	}
	return false
}

// macSessionLocked reads uid's session in the console users from `ioreg -n
// Root -d 1 -l`, on the screen or switched out: ok when it is listed, and
// then whether its screen is locked.
func macSessionLocked(data []byte, uid int) (locked, ok bool) {
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, `"IOConsoleUsers"`) {
			continue
		}
		for _, entry := range macConsoleEntry.FindAllString(line, -1) {
			if match := macConsoleUID.FindStringSubmatch(entry); len(match) == 2 && match[1] == strconv.Itoa(uid) {
				return macScreenLocked.MatchString(entry), true
			}
		}
	}
	return false, false
}

// macServesDesktop reports whether an Agent running as uid can serve desktop
// control: it owns /dev/console (consoleOwner, -1 when unknown), or the
// console users from `ioreg -n Root -d 1 -l` list a session of its own, on
// the screen or switched out. macOS can leave /dev/console root's after a
// session comes back to the screen (seen on macOS 27), so the console users
// decide then. Root is never a console user: a LaunchDaemon has no window
// server session, even while root owns /dev/console at the login window.
func macServesDesktop(consoleOwner int, console []byte, uid int) bool {
	if uid == 0 {
		return false
	}
	return consoleOwner == uid || macHasSession(console, uid)
}

// macLockReason reads the console users from `ioreg -n Root -d 1 -l` and says
// why uid cannot use the screen, or "" when it can: its own screen is locked
// (LockScreen), another user is signed in at the screen after fast user
// switching (LockOtherUser), or nobody is (LockLoginWindow). Output it cannot
// read counts as LockScreen, so nothing is ever shown by mistake.
func macLockReason(data []byte, uid int) string {
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.Contains(line, `"IOConsoleUsers"`) {
			continue
		}
		entries := macConsoleEntry.FindAllString(line, -1)
		for _, entry := range entries {
			match := macConsoleUID.FindStringSubmatch(entry)
			if len(match) != 2 || match[1] != strconv.Itoa(uid) || !macOnConsole.MatchString(entry) {
				continue
			}
			if macScreenLocked.MatchString(entry) {
				return LockScreen
			}
			return ""
		}
		for _, entry := range entries {
			if macOnConsole.MatchString(entry) && !macLoginWindowSession(entry) {
				return LockOtherUser
			}
		}
		return LockLoginWindow
	}
	return LockScreen
}

// macLoginWindowSession reports whether a console users entry is the login
// window's own session rather than a person's. It has no user name, or, at
// the login window after a restart (seen on macOS 27 after a FileVault
// restart), belongs to a system account (uid 1-499, such as _windowserver)
// whose login never finishes. A person's session, hidden accounts below 500
// included, finishes its login; root's counts as a person's.
func macLoginWindowSession(entry string) bool {
	if !macConsoleName.MatchString(entry) {
		return true
	}
	match := macConsoleUID.FindStringSubmatch(entry)
	if len(match) != 2 || !macLoginNotDone.MatchString(entry) {
		return false
	}
	uid, err := strconv.Atoi(match[1])
	return err == nil && uid > 0 && uid < 500
}

// macLoginWindowShowing reads the console users from `ioreg -n Root -d 1 -l`
// and is true only while nobody is signed in at the screen. Output it cannot
// read counts as false, so the login window helper never acts by mistake.
func macLoginWindowShowing(data []byte) bool {
	return macLockReason(data, -1) == LockLoginWindow
}

// ConsoleHasSession and ConsoleShowsLoginWindow read console users already
// taken from `ioreg -n Root -d 1 -l`, as HasSession and LoginWindowShowing
// do on a Mac, so the before-login service and the login window helper can
// be checked against a recorded console.
func ConsoleHasSession(console []byte, uid int) bool { return macHasSession(console, uid) }

func ConsoleShowsLoginWindow(console []byte) bool { return macLoginWindowShowing(console) }
