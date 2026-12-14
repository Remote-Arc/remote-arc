package agent

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// plainDesktopAgent is a terminal-mode Agent on a desktop that cannot lock
// or unlock its screen from Remote Arc, as on Windows and Linux.
func plainDesktopAgent(t *testing.T) *Agent {
	t.Helper()
	a := secretAgent(t, "managed")
	a.Desktop = desktop.NewOn(struct{ desktop.Platform }{&ownerScreen{}})
	return a
}

// Restart and Shut down do not wait for locking and unlocking: the hello
// lists the owner's desktop_unlock route wherever either is offered, says
// when the owner only confirms and when a restart leaves the computer
// offline (in place of desktop_restart_v1, which a Relay that cannot say so
// takes as coming back), and offers neither where the computer cannot, or
// where it needs a password and there is no way to carry one.
func TestHelloOffersPowerWhereTheComputerDoes(t *testing.T) {
	a := plainDesktopAgent(t)
	cases := []struct {
		offer systempower.Offer
		want  []string
	}{
		{systempower.Offer{}, nil},
		{systempower.Offer{NoPassword: true}, nil},
		{systempower.Offer{ShutDown: true}, []string{"desktop_shutdown_v1"}},
		{systempower.Offer{Restart: true, ShutDown: true, NoPassword: true}, []string{"desktop_restart_v1", "desktop_shutdown_v1", "desktop_power_confirm_v1"}},
		{systempower.Offer{Restart: true, ShutDown: true, StaysOffline: true}, []string{"desktop_restart_offline_v1", "desktop_shutdown_v1"}},
		{systempower.Offer{Restart: true, NoPassword: true, StaysOffline: true}, []string{"desktop_restart_offline_v1", "desktop_power_confirm_v1"}},
		{systempower.Offer{Restart: true, ShutDown: true, StaysOffline: true, SetUp: true}, []string{"desktop_restart_offline_v1", "desktop_restart_setup_v1", "desktop_shutdown_v1"}},
		{systempower.Offer{Restart: true, SetUp: true}, []string{"desktop_restart_v1"}},
	}
	for _, c := range cases {
		usePower(t, c.offer)
		hello := a.hello(context.Background())
		tools, capabilities := hello["tools"].([]string), hello["capabilities"].([]string)
		var power []string
		for _, capability := range capabilities {
			if strings.HasPrefix(capability, "desktop_restart") || strings.HasPrefix(capability, "desktop_shutdown") || strings.HasPrefix(capability, "desktop_power") {
				power = append(power, capability)
			}
		}
		if !slices.Equal(power, c.want) {
			t.Fatalf("%+v: got %v", c.offer, power)
		}
		if slices.Contains(tools, desktop.UnlockUse) != (c.want != nil) || slices.Contains(capabilities, "desktop_unlock_v1") {
			t.Fatalf("%+v: tools %v, capabilities %v", c.offer, tools, capabilities)
		}
	}
	saved := a.Core.Secrets
	a.Core.Secrets = nil
	defer func() { a.Core.Secrets = saved }()
	usePower(t, systempower.Offer{Restart: true, ShutDown: true})
	if a.powerOffer() != (systempower.Offer{}) {
		t.Fatal("a password needs one-time secrets to carry it")
	}
	usePower(t, systempower.Offer{ShutDown: true, NoPassword: true})
	if a.powerOffer() != (systempower.Offer{ShutDown: true, NoPassword: true}) {
		t.Fatal("confirming needs no secrets")
	}
}

// Where the owner only confirms, Restart computer and Shut down computer
// come without a password or handle, from the owner alone; anything that
// would carry a password is refused before the computer is asked.
func TestOwnerConfirmsPowerWithoutAPassword(t *testing.T) {
	a := plainDesktopAgent(t)
	f := usePower(t, systempower.Offer{Restart: true, ShutDown: true, NoPassword: true})
	ctx := context.Background()
	call := func(args map[string]any, policy protocol.Policy) (map[string]any, error) {
		out, err := a.dispatch(ctx, protocol.Call{Tool: desktop.UnlockUse, Arguments: args, Policy: policy}, nil)
		got, _ := out.(map[string]any)
		return got, err
	}
	for _, args := range []map[string]any{
		{"action": "prepare_restart", "handle": "sec_uuuuuuuuuuuuuuuuuuuuuuuu"},
		{"action": "prepare_shutdown"},
		{"action": "shutdown", "handle": "sec_vvvvvvvvvvvvvvvvvvvvvvvv"},
	} {
		if _, err := call(args, ownerPolicy); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_INVALID_REQUEST") {
			t.Fatalf("%v: got %v", args, err)
		}
	}
	if _, err := call(map[string]any{"action": "restart"}, protocol.Policy{DesktopControlEnabled: true, AllowPowerCommands: true}); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
		t.Fatalf("an AI's call must be refused, got %v", err)
	}
	if len(f.done) != 0 {
		t.Fatalf("nothing may have run: %v", f.done)
	}
	for _, kind := range []string{"restart", "shutdown"} {
		got, err := call(map[string]any{"action": kind}, ownerPolicy)
		if err != nil || got["action"] != kind || got["in_seconds"] != 60 {
			t.Fatalf("%s: %v %v", kind, got, err)
		}
	}
	if !slices.Equal(f.done, []string{"restart", "shutdown"}) || f.password != "" {
		t.Fatalf("got %v %q", f.done, f.password)
	}
	// This computer cannot lock or unlock from here, whatever it can do.
	if _, err := call(map[string]any{"action": "lock"}, ownerPolicy); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNSUPPORTED") {
		t.Fatalf("got %v", err)
	}
}
