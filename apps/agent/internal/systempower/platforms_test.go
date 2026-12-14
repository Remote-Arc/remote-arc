package systempower

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var restartingLinux = linuxFacts{admin: true, atSignIn: true, comesBack: true, shutdown: "/usr/sbin/shutdown"}

func newLinux(f *fakeSudo, known linuxFacts) *linuxPower {
	return &linuxPower{sudoer: sudoer{run: f.run}, facts: func() linuxFacts { return known }}
}

// Linux restarts and shuts down through sudo with the owner's password on
// its input, checked once, and shutdown's one-minute delay.
func TestLinuxRestartsAndShutsDownThroughSudo(t *testing.T) {
	f := &fakeSudo{password: "pw"}
	l := newLinux(f, restartingLinux)
	if got := l.Offer(); got != (Offer{Restart: true, ShutDown: true}) {
		t.Fatalf("got %+v", got)
	}
	for _, c := range []struct {
		act  func(context.Context, string) error
		argv string
	}{
		{l.Restart, "/usr/bin/sudo -S -k -p  /usr/sbin/shutdown -r +1"},
		{l.ShutDown, "/usr/bin/sudo -S -k -p  /usr/sbin/shutdown -h +1"},
	} {
		f.calls = nil
		if err := c.act(context.Background(), "pw"); err != nil {
			t.Fatal(err)
		}
		if len(f.calls) != 3 || f.calls[1].stdin != "pw\n" || f.calls[2].argv != c.argv || f.calls[2].stdin != "pw\n" || !f.calls[2].keep {
			t.Fatalf("got %#v", f.calls)
		}
	}
	f.calls = nil
	if err := l.Restart(context.Background(), "wrong"); err == nil || !strings.HasPrefix(err.Error(), ErrPassword+":") || len(f.calls) != 2 {
		t.Fatalf("a wrong password is one check and nothing more: %v %#v", err, f.calls)
	}
	// sudo and true can live elsewhere.
	f.calls = nil
	l.truePath = "/bin/true"
	if err := l.ShutDown(context.Background(), "pw"); err != nil || f.calls[0].argv != "/usr/bin/sudo -n -k /bin/true" {
		t.Fatalf("got %v %#v", err, f.calls)
	}
}

// Linux offers Restart where the Agent starts at sign-in, saying it stays
// offline unless it also starts with no one at the screen; neither without
// sudo or a shutdown program.
func TestLinuxOffersRestartWhereTheAgentStartsAtSignIn(t *testing.T) {
	cases := []struct {
		facts linuxFacts
		want  Offer
	}{
		{restartingLinux, Offer{Restart: true, ShutDown: true}},
		{linuxFacts{admin: true, atSignIn: true, shutdown: "/sbin/shutdown"}, Offer{Restart: true, ShutDown: true, StaysOffline: true}},
		{linuxFacts{admin: true, shutdown: "/sbin/shutdown"}, Offer{ShutDown: true}},
		{linuxFacts{atSignIn: true, comesBack: true, shutdown: "/sbin/shutdown"}, Offer{}},
		{linuxFacts{admin: true, atSignIn: true, comesBack: true}, Offer{}},
	}
	for _, c := range cases {
		f := &fakeSudo{password: "pw"}
		l := newLinux(f, c.facts)
		if got := l.Offer(); got != c.want {
			t.Fatalf("%+v: got %+v", c.facts, got)
		}
		if !c.want.Restart {
			if err := l.Restart(context.Background(), "pw"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
				t.Fatalf("%+v: got %v", c.facts, err)
			}
		}
		if !c.want.ShutDown {
			if err := l.ShutDown(context.Background(), "pw"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
				t.Fatalf("%+v: got %v", c.facts, err)
			}
		}
		if len(f.calls) != 0 {
			t.Fatalf("%+v: sudo was asked", c.facts)
		}
	}
}

// A display manager that signs someone in by itself names them in its own
// way; one that is off, or a commented line, signs no one in.
func TestAutoLoginUserReadsEachDisplayManager(t *testing.T) {
	cases := []struct {
		manager, config, want string
	}{
		{"gdm", "[daemon]\nAutomaticLoginEnable=True\nAutomaticLogin=sam\n", "sam"},
		{"gdm", "[daemon]\n# AutomaticLoginEnable=true\nAutomaticLogin=sam\n", ""},
		{"gdm", "[security]\nAutomaticLoginEnable=true\nAutomaticLogin=sam\n", ""},
		{"lightdm", "[Seat:*]\nautologin-user = jo\n", "jo"},
		{"lightdm", "[Seat:*]\n#autologin-user=jo\n", ""},
		{"sddm", "[Autologin]\nUser=kim\nSession=plasma\n", "kim"},
		{"sddm", "[General]\nUser=kim\n", ""},
		{"gdm", "not an ini file", ""},
	}
	for _, c := range cases {
		if got := autoLoginUser(c.manager, c.config); got != c.want {
			t.Fatalf("%s %q: got %q, want %q", c.manager, c.config, got, c.want)
		}
	}
}

// fakeShutdown answers like Windows's shutdown.exe and records its arguments.
type fakeShutdown struct {
	answer result
	err    error
	argv   []string
}

func (f *fakeShutdown) run(_ context.Context, stdin []byte, _ time.Duration, keep bool, name string, args ...string) (result, error) {
	if stdin != nil || keep {
		return result{}, errors.New("shutdown.exe takes no input and is not kept")
	}
	f.argv = append([]string{name}, args...)
	return f.answer, f.err
}

var restartingWindows = windowsFacts{autoSignIn: true, atSignIn: true, shutdown: `C:\Windows\System32\shutdown.exe`}

// Windows restarts and shuts down with shutdown.exe after a minute, with a
// notice for whoever is at the computer, and needs no password.
func TestWindowsRestartsAndShutsDownWithShutdownExe(t *testing.T) {
	f := &fakeShutdown{}
	w := &windowsPower{run: f.run, facts: func() windowsFacts { return restartingWindows }}
	if got := w.Offer(); got != (Offer{Restart: true, ShutDown: true, NoPassword: true}) {
		t.Fatalf("got %+v", got)
	}
	for how, act := range map[string]func(context.Context, string) error{"/r": w.Restart, "/s": w.ShutDown} {
		if err := act(context.Background(), ""); err != nil {
			t.Fatal(err)
		}
		want := []string{restartingWindows.shutdown, how, "/t", "60", "/d", "p:0:0", "/c", windowsNotice}
		if strings.Join(f.argv, "|") != strings.Join(want, "|") {
			t.Fatalf("got %q", f.argv)
		}
	}
	f.answer = result{code: 1190, output: "A system shutdown has already been scheduled.(1190)\r\n"}
	if err := w.Restart(context.Background(), ""); err == nil || err.Error() != ErrFailed+": Windows refused: A system shutdown has already been scheduled.(1190)" {
		t.Fatalf("got %v", err)
	}
	f.answer, f.err = result{}, errors.New("exec: not found")
	if err := w.ShutDown(context.Background(), ""); err == nil || !strings.HasPrefix(err.Error(), ErrFailed+": Windows could not be asked") {
		t.Fatalf("got %v", err)
	}
	f.answer, f.err = result{running: true}, nil
	if err := w.ShutDown(context.Background(), ""); err == nil || !strings.HasPrefix(err.Error(), ErrFailed+": Windows did not answer") {
		t.Fatalf("got %v", err)
	}
}

// Windows offers Restart where the Agent starts at sign-in, saying it stays
// offline unless Windows signs this user in by itself; shutting down needs
// only shutdown.exe.
func TestWindowsOffersRestartWhereTheAgentStartsAtSignIn(t *testing.T) {
	cases := []struct {
		facts windowsFacts
		want  Offer
	}{
		{restartingWindows, Offer{Restart: true, ShutDown: true, NoPassword: true}},
		{windowsFacts{atSignIn: true, shutdown: `C:\shutdown.exe`}, Offer{Restart: true, ShutDown: true, NoPassword: true, StaysOffline: true}},
		{windowsFacts{autoSignIn: true, shutdown: `C:\shutdown.exe`}, Offer{ShutDown: true, NoPassword: true}},
		{windowsFacts{autoSignIn: true, atSignIn: true}, Offer{NoPassword: true}},
	}
	for _, c := range cases {
		f := &fakeShutdown{}
		w := &windowsPower{run: f.run, facts: func() windowsFacts { return c.facts }}
		if got := w.Offer(); got != c.want {
			t.Fatalf("%+v: got %+v", c.facts, got)
		}
		if !c.want.Restart {
			if err := w.Restart(context.Background(), ""); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
				t.Fatalf("%+v: got %v", c.facts, err)
			}
		}
		if !c.want.ShutDown {
			if err := w.ShutDown(context.Background(), ""); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
				t.Fatalf("%+v: got %v", c.facts, err)
			}
		}
		if f.argv != nil {
			t.Fatalf("%+v: shutdown.exe ran", c.facts)
		}
	}
	for _, c := range []struct {
		defaultUser, current string
		want                 bool
	}{
		{"sam", `DESKTOP-1\sam`, true},
		{"SAM", `DESKTOP-1\sam`, true},
		{`DESKTOP-1\sam`, `DESKTOP-1\sam`, true},
		{"jo", `DESKTOP-1\sam`, false},
		{"", `DESKTOP-1\sam`, false},
		{"sam", "sam", true},
	} {
		if got := sameAccount(c.defaultUser, c.current); got != c.want {
			t.Fatalf("%q %q: got %v", c.defaultUser, c.current, got)
		}
	}
}
