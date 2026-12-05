//go:build linux

package desktop

import (
	"os"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/jezek/xgb/xproto"
)

func TestX11RefusesWaylandAndMissingDisplays(t *testing.T) {
	release := osRelease
	t.Cleanup(func() { osRelease = release })
	osRelease = func() ([]byte, error) { return []byte("6.8.0-45-generic\n"), nil }
	t.Setenv("WSL_DISTRO_NAME", "")
	t.Setenv("WSL_INTEROP", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	code := func() string { return newManager(&x11Platform{}, nil).UnavailableCode() }

	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if err := (&x11Platform{}).Ready(); err == nil || !strings.Contains(err.Error(), "Wayland") {
		t.Fatalf("a Wayland session is refused: %v", err)
	}
	if code() != UnavailableWayland {
		t.Fatalf("Wayland code: %q", code())
	}
	// XWayland: DISPLAY is set but X11 sees only other X11 windows.
	t.Setenv("XDG_SESSION_TYPE", "")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if code() != UnavailableWayland {
		t.Fatalf("a Wayland desktop with XWayland is refused: %q", code())
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("DISPLAY", "")
	if err := (&x11Platform{}).Ready(); err == nil || !strings.Contains(err.Error(), "DISPLAY") {
		t.Fatalf("no display is refused: %v", err)
	}
	if code() != UnavailableNoDisplay {
		t.Fatalf("headless code: %q", code())
	}
	t.Setenv("DISPLAY", ":4242")
	if err := (&x11Platform{}).Ready(); err == nil || !strings.Contains(err.Error(), "could not connect") {
		t.Fatalf("an unreachable display is refused: %v", err)
	}
	if code() != UnavailableX11 {
		t.Fatalf("unreachable display code: %q", code())
	}
	if New().Available() && os.Getenv("DISPLAY") == ":4242" {
		t.Fatal("not available without a display")
	}

	// WSL comes first: its X server never shows the Windows desktop.
	for _, wsl := range []func(){
		func() { t.Setenv("WSL_DISTRO_NAME", "Ubuntu") },
		func() { t.Setenv("WSL_INTEROP", "/run/WSL/1_interop") },
		func() {
			osRelease = func() ([]byte, error) { return []byte("5.15.153.1-microsoft-standard-WSL2\n"), nil }
		},
	} {
		t.Setenv("WSL_DISTRO_NAME", "")
		t.Setenv("WSL_INTEROP", "")
		osRelease = func() ([]byte, error) { return []byte("6.8.0-45-generic\n"), nil }
		wsl()
		t.Setenv("DISPLAY", ":0")
		if err := (&x11Platform{}).Ready(); err == nil || !strings.Contains(err.Error(), "WSL") || code() != UnavailableWSL {
			t.Fatalf("WSL is refused with its own code: %v %q", err, code())
		}
	}
}

func TestX11KeymapFindsShiftedKeysAndASpareKey(t *testing.T) {
	// Keycodes 8..11: a/A, 1/!, empty, é/É.
	k := keymap{first: 8, perCode: 2, syms: []xproto.Keysym{'a', 'A', '1', '!', 0, 0, 0xe9, 0xc9}}
	for _, c := range []struct {
		sym   xproto.Keysym
		code  xproto.Keycode
		shift bool
	}{{'a', 8, false}, {'A', 8, true}, {'!', 9, true}, {0xe9, 11, false}} {
		code, shift, found := k.find(c.sym)
		if !found || code != c.code || shift != c.shift {
			t.Fatalf("%x: got %d %v %v", c.sym, code, shift, found)
		}
	}
	if _, _, found := k.find(keysymFor('😀')); found {
		t.Fatal("😀 is not on this layout")
	}
	if spare, ok := k.spare(); !ok || spare != 10 {
		t.Fatalf("the empty keycode is borrowed: %d %v", spare, ok)
	}
	if _, ok := (keymap{first: 8, perCode: 1, syms: []xproto.Keysym{'a'}}).spare(); ok {
		t.Fatal("no spare key on a full layout")
	}
	if _, _, found := (keymap{}).find('a'); found {
		t.Fatal("an empty keymap finds nothing")
	}
}

func TestX11KeysymsAndCharacters(t *testing.T) {
	if keysymFor('a') != 'a' || keysymFor('é') != 0xe9 || keysymFor('中') != 0x01004e2d || keysymFor('😀') != 0x0101f600 {
		t.Fatal("keysyms: Latin-1 directly, the rest as 0x01000000 + code point")
	}
	units := utf16.Encode([]rune("a😀b"))
	steps := []Step{{Kind: StepKeyDown, Key: "shift"}}
	for _, u := range units {
		steps = append(steps, Step{Kind: StepChar, Char: u})
	}
	got := charRunes(steps)
	if len(got) != 3 || got[1] != 'a' || got[2] != '😀' || got[4] != 'b' {
		t.Fatalf("a surrogate pair is one character on its first unit: %v", got)
	}
	for name := range keyNames {
		if _, ok := x11Keysyms[name]; !ok {
			t.Fatalf("key %q has no X11 keysym", name)
		}
	}
	if x11Keysyms["f12"] != 0xffc9 || x11Keysyms["enter"] != 0xff0d {
		t.Fatal("function and named keys")
	}
}

func TestLinuxProcessNames(t *testing.T) {
	if linuxProcessName(0) != "unknown" || linuxProcessName(1<<30) != "unknown" {
		t.Fatal("unknown processes")
	}
	if name := linuxProcessName(uint32(os.Getpid())); name == "unknown" || name != strings.ToLower(name) {
		t.Fatalf("own process: %q", name)
	}
}
