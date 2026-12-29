package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// said is what the system answers: on, off, or nothing for sure.
func said(off bool) *bool { return &off }

// onMac is a Mac whose Agent is installed and running, with what launchctl lists as
// disabled and what the system says of the person's switch.
func onMac(t *testing.T, disabled func() string, startup *Startup) *Controller {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	if err := os.WriteFile(source, []byte("binary-fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	c := &Controller{Home: dir, Platform: "darwin", Executable: source, Version: "test", UID: "501", Wait: func(time.Duration) {}, Startup: startup}
	c.Run = func(_ context.Context, _ string, args ...string) (string, error) {
		switch line := strings.Join(args, " "); {
		case strings.HasPrefix(line, "print-disabled"):
			return disabled(), nil
		case strings.HasPrefix(line, "print "):
			r, err := c.read()
			if err != nil {
				return "", errors.New("not loaded")
			}
			return "program = " + r.Binary + "\npid = 101", nil
		}
		return "", nil
	}
	if _, err := c.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLaunchdSaysDisabledInTwoWays(t *testing.T) {
	for _, one := range []struct {
		list    string
		enabled bool
	}{
		{"", true},
		{`"app.remotearc.agent" => false`, true},
		{`"app.remotearc.agent" => enabled`, true},
		{`"app.remotearc.agent" => true`, false},
		{`"app.remotearc.agent" => disabled`, false},
		// Another service of a name that begins or ends the same is not this one.
		{`"app.remotearc.agent.before-login.501" => disabled`, true},
		{`"org.app.remotearc.agent" => disabled`, true},
	} {
		list := ""
		c := onMac(t, func() string { return "disabled services = {\n\t\"com.apple.x\" => disabled\n\t" + list + "\n}" }, nil)
		list = one.list
		if s := c.Status(context.Background()); s.Enabled != one.enabled || !s.Active {
			t.Errorf("%q: enabled %v, active %v", one.list, s.Enabled, s.Active)
		}
	}
}

// Turning it off from the Dashboard asks for Enabled to be false afterwards. A Mac that
// writes "disabled" answered that it was still on, and the change was said to have failed.
func TestDisableIsSeenOnANewerMac(t *testing.T) {
	disabled := false
	c := onMac(t, func() string {
		if disabled {
			return `"app.remotearc.agent" => disabled`
		}
		return `"app.remotearc.agent" => enabled`
	}, nil)
	run, enabledAgain := c.Run, false
	c.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		switch args[0] {
		case "disable":
			disabled = true
		case "enable":
			disabled, enabledAgain = false, true
		}
		return run(ctx, name, args...)
	}
	if err := c.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := c.Status(context.Background()); s.Enabled || !s.Active {
		t.Fatalf("after turning it off: %+v", s)
	}
	if s, err := c.Enable(context.Background()); err != nil || !s.Enabled || !enabledAgain {
		t.Fatalf("after turning it on again: %+v %v", s, err)
	}
}

func TestStatusSaysThePersonsOwnSwitch(t *testing.T) {
	for _, one := range []struct {
		name string
		off  *bool
		warn bool
	}{{"on", said(false), false}, {"off", said(true), true}, {"not known", nil, false}} {
		c := onMac(t, func() string { return "" }, &Startup{Off: func() *bool { return one.off }})
		s := c.Status(context.Background())
		if !s.Enabled || !s.Active {
			t.Errorf("%s: it runs either way: %+v", one.name, s)
		}
		if (s.StartupOff == nil) != (one.off == nil) || (one.off != nil && *s.StartupOff != *one.off) {
			t.Errorf("%s: said %v", one.name, s.StartupOff)
		}
		if warned := len(s.Warnings()) > 0; warned != one.warn {
			t.Errorf("%s: warnings %q", one.name, s.Warnings())
		}
	}
	// A computer whose Agent has no service has nothing to start.
	c := &Controller{Home: t.TempDir(), Platform: "darwin", Startup: &Startup{Off: func() *bool { t.Error("asked for no service"); return nil }}}
	if s := c.Status(context.Background()); s.StartupOff != nil {
		t.Errorf("no service: %+v", s)
	}
}

func TestTheSystemIsNotAskedWithEveryReport(t *testing.T) {
	var asked atomic.Int32
	off := said(false)
	startup := &Startup{Off: func() *bool { asked.Add(1); return off }}
	c := &Controller{Startup: startup}
	for range 50 {
		startup.off()
	}
	if asked.Load() != 1 {
		t.Fatalf("asked %d times for 50 reports", asked.Load())
	}
	// While it is off, a report half a minute later asks again; otherwise not for minutes.
	for _, one := range []struct {
		off   *bool
		again bool
	}{{said(true), true}, {said(false), false}} {
		if got := holdsFor(one.off) < 30*time.Second; got != one.again {
			t.Errorf("%v holds for %v", *one.off, holdsFor(one.off))
		}
	}
	off = said(true)
	if now := c.LookAtStartup(); now == nil || !*now || asked.Load() != 2 {
		t.Fatalf("looking now: %v after %d questions", now, asked.Load())
	}
}

// A question from before a change must not answer for after it.
func TestAnOlderAnswerIsNotKept(t *testing.T) {
	first, begun := make(chan struct{}), make(chan struct{}, 2)
	var asked atomic.Int32
	startup := &Startup{Off: func() *bool {
		n := asked.Add(1)
		begun <- struct{}{}
		if n == 1 {
			<-first
			return said(true)
		}
		return said(false)
	}}
	go startup.off()
	<-begun
	startup.forget()
	close(first)
	for range 200 {
		if off := startup.off(); off != nil && !*off {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the older answer was kept")
}

func TestStartupSettingsOpenOnlyWhereThereAreSome(t *testing.T) {
	if c := (&Controller{}); c.OffersStartupSettings() || c.LookAtStartup() != nil || c.OpenStartupSettings(context.Background()) == nil {
		t.Error("Linux has no such page")
	}
	opened := 0
	c := &Controller{Startup: &Startup{Off: func() *bool { return nil }, Open: func() error { opened++; return nil }}}
	if !c.OffersStartupSettings() || c.OpenStartupSettings(context.Background()) != nil || opened != 1 {
		t.Errorf("opened %d times", opened)
	}
	c.Startup.Open = func() error { return errors.New("no screen") }
	if err := c.OpenStartupSettings(context.Background()); err == nil || err.Error() != "no screen" {
		t.Errorf("a refusal is passed on: %v", err)
	}
}

func TestWindowsNoteOfTheSwitch(t *testing.T) {
	since := []byte{0, 0, 0, 0x5a, 0x12, 0x3b, 0x4c, 0x11, 0x5d, 0xdc, 1}
	note := func(first byte) []byte { return append([]byte{first}, since...) }
	for _, one := range []struct {
		name  string
		note  []byte
		found bool
		off   *bool
	}{
		{"never turned", nil, false, said(false)},
		{"on", note(2), true, said(false)},
		{"on again", note(6), true, said(false)},
		{"off", note(3), true, said(true)},
		{"off, as the other tool writes it", note(7), true, said(true)},
		{"something else", note(9), true, nil},
		{"empty", nil, true, nil},
	} {
		got := startupApproval(one.note, one.found)
		if (got == nil) != (one.off == nil) || (got != nil && *got != *one.off) {
			t.Errorf("%s: %v", one.name, got)
		}
	}
}
