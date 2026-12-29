package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// startupSettingsTool shows, on this computer's screen, the page of the system's settings
// where its owner lets RemoteArc start with the computer (service/startup.go). It runs
// from the owner's own press in the Dashboard and the apps alone: like
// set_background_agent, the Relay offers it to no AI, and only a person can turn the
// switch on that page.
const startupSettingsTool = "open_startup_settings"

// startupSettingsCapability also says that a hello without startupOff means "not known",
// where an older Agent's means "never looked".
const startupSettingsCapability = "startup_settings_v1"

// startupSwitch is what a computer's background service knows of that page.
type startupSwitch interface {
	OffersStartupSettings() bool
	OpenStartupSettings(context.Context) error
	LookAtStartup() *bool
}

// After the page was opened, the Agent looks every few seconds for some minutes, so the
// owner sees it change as they turn the switch. Tests shorten it.
var (
	startupLookEvery = 3 * time.Second
	startupLooks     = 100
)

func (a *Agent) startupSwitch() startupSwitch {
	if page, ok := a.Background.(startupSwitch); ok && page.OffersStartupSettings() {
		return page
	}
	return nil
}

// startupOffer adds the page to what a hello says this computer can do, paused or not.
func (a *Agent) startupOffer(tools, capabilities []string) ([]string, []string) {
	if a.startupSwitch() == nil {
		return tools, capabilities
	}
	return append(tools, startupSettingsTool), append(capabilities, startupSettingsCapability)
}

func (a *Agent) openStartupSettings(ctx context.Context) (any, error) {
	page := a.startupSwitch()
	if page == nil {
		return nil, errors.New("STARTUP_SETTINGS_UNSUPPORTED: this system has no such setting")
	}
	if err := page.OpenStartupSettings(ctx); err != nil {
		return nil, err
	}
	if a.lookingAtStartup.CompareAndSwap(false, true) {
		every, looks := startupLookEvery, startupLooks
		go func() {
			defer a.lookingAtStartup.Store(false)
			a.followStartup(page, every, looks)
		}()
	}
	return map[string]any{"opened": true}, nil
}

// followStartup reports the switch once it is on.
func (a *Agent) followStartup(page startupSwitch, every time.Duration, looks int) {
	for range looks {
		time.Sleep(every)
		if off := page.LookAtStartup(); off != nil && !*off {
			a.state.startsAgain()
			return
		}
	}
}

// backgroundCall is what the owner asks of the background connection.
func (a *Agent) backgroundCall(ctx context.Context, call protocol.Call, args map[string]any) (any, error) {
	switch call.Tool {
	case startupSettingsTool:
		return a.openStartupSettings(ctx)
	case "background_agent_status":
		b, _ := json.Marshal(a.Background.Status(ctx))
		m := map[string]any{}
		json.Unmarshal(b, &m)
		m["desired_enabled"] = a.cfg().BackgroundEnabled
		return m, nil
	}
	enabled, ok := args["enabled"].(bool)
	if !ok {
		return nil, errors.New("enabled must be a boolean.")
	}
	return a.setBackground(ctx, enabled, !enabled && protocol.Bool(args, "stop_current"))
}
