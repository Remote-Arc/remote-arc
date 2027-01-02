package agent

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// loginItem is a running background service on a system with a switch of its own.
type loginItem struct {
	fakeBackground
	off    atomic.Pointer[bool]
	opened atomic.Int32
	refuse error
}

func (b *loginItem) Status(context.Context) service.Status {
	return service.Status{Supported: true, Enabled: true, Active: true, Service: "launchd", Engine: "go", StartupOff: b.off.Load()}
}
func (b *loginItem) turned(off bool)             { b.off.Store(&off) }
func (b *loginItem) OffersStartupSettings() bool { return true }
func (b *loginItem) LookAtStartup() *bool        { return b.off.Load() }
func (b *loginItem) OpenStartupSettings(context.Context) error {
	b.opened.Add(1)
	return b.refuse
}

func startupOffOf(hello map[string]any) any { return hello["device"].(map[string]any)["startupOff"] }

func openSettings(a *Agent) (any, error) {
	return a.dispatch(context.Background(), protocol.Call{Tool: startupSettingsTool})
}

func TestAHelloSaysWhetherTheSystemLetsItStart(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	background := &loginItem{}
	a.Background = background
	// A hello waits no longer than computerStateWait for what the system says. Here that
	// time passes only when nothing is under way.
	synctest.Test(t, func(t *testing.T) {
		if got := startupOffOf(a.hello(context.Background())); got != nil {
			t.Errorf("not known: %v", got)
		}
		for _, off := range []bool{true, false} {
			background.turned(off)
			if got := startupOffOf(a.hello(context.Background())); got != off {
				t.Errorf("off is %v: %v", off, got)
			}
		}
	})
}

func TestOnlyASystemWithSuchAPageOffersIt(t *testing.T) {
	for _, name := range []string{"running", "paused"} {
		a, _ := ownerDesktopAgent(t)
		if name == "paused" {
			a, _ = pausedAgent(t, "managed")
		}
		for _, offered := range []bool{false, true} {
			a.Background = fakeBackground{}
			if offered {
				a.Background = &loginItem{}
			}
			hello := a.hello(context.Background())
			if slices.Contains(hello["tools"].([]string), startupSettingsTool) != offered ||
				slices.Contains(hello["capabilities"].([]string), startupSettingsCapability) != offered {
				t.Errorf("%s, with a page %v: %v %v", name, offered, hello["tools"], hello["capabilities"])
			}
			if _, err := openSettings(a); (err == nil) != offered {
				t.Errorf("%s, with a page %v: %v", name, offered, err)
			}
		}
	}
}

// The owner opens the page from the Dashboard, turns the switch, and the next word of this
// computer says so, long before its next report would.
func TestTurningTheSwitchShowsByItself(t *testing.T) {
	every, looks := startupLookEvery, startupLooks
	startupLookEvery, startupLooks = 5*time.Millisecond, 1000
	defer func() { startupLookEvery, startupLooks = every, looks }()
	a, _ := ownerDesktopAgent(t)
	background := &loginItem{}
	a.Background = background
	background.turned(true)
	a.hello(context.Background())
	for range 2 { // pressed twice: one page after the other, and one look
		if answer, err := openSettings(a); err != nil || answer.(map[string]any)["opened"] != true {
			t.Fatalf("%v %v", answer, err)
		}
	}
	if background.opened.Load() != 2 {
		t.Fatalf("opened %d times", background.opened.Load())
	}
	select {
	case <-a.state.ready():
		t.Fatal("it says something before the switch is turned")
	case <-time.After(50 * time.Millisecond):
	}
	background.turned(false)
	select {
	case <-a.state.ready():
	case <-time.After(10 * time.Second):
		t.Fatal("the switch was turned and nothing was said")
	}
	if got := startupOffOf(a.helloWith(a.state.latest())); got != false {
		t.Errorf("the hello says %v", got)
	}
	for a.lookingAtStartup.Load() {
		time.Sleep(time.Millisecond)
	}
}

func TestAPageThatDoesNotOpenIsNotFollowed(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	a.Background = &loginItem{refuse: errors.New("no screen")}
	if _, err := openSettings(a); err == nil || err.Error() != "no screen" {
		t.Errorf("%v", err)
	}
	if a.lookingAtStartup.Load() {
		t.Error("it looks for a change nobody can make")
	}
}
