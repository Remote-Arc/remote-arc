//go:build !windows

package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A Mac's facts and battery come from sw_vers, sysctl and pmset; this feeds
// in what those tools print, so the reading is checked on any computer.
func TestMacFactsAndBatteryAreReadFromItsTools(t *testing.T) {
	printed := map[string]string{
		"/usr/bin/sw_vers -productVersion":             "15.2\n",
		"/usr/sbin/sysctl -n machdep.cpu.brand_string": "Apple M3 Pro\n",
		"/usr/sbin/sysctl -n kern.boottime":            "{ sec = 1764800000, usec = 0 } Thu Dec  4 10:13:20 2026\n",
		"/usr/bin/pmset -g batt":                       "Now drawing from 'AC Power'\n -InternalBattery-0 (id=4653155)\t64%; charging; present: true\n",
	}
	run := func(_ context.Context, name string, args ...string) ([]byte, error) {
		out, ok := printed[strings.Join(append([]string{name}, args...), " ")]
		if !ok {
			return nil, errors.New("not on this Mac")
		}
		return []byte(out), nil
	}
	ctx := context.Background()
	facts := readMachineFactsOn(ctx, "darwin", run)
	if facts.OS != "macOS 15.2" || facts.CPU != "Apple M3 Pro" || !facts.Booted.Equal(time.Unix(1764800000, 0)) {
		t.Fatalf("mac facts = %+v", facts)
	}
	if got := readBatteryOn(ctx, "darwin", run); got == nil || got.Percent != 64 || !got.PluggedIn {
		t.Fatalf("mac battery = %+v", got)
	}

	printed["/usr/bin/sw_vers -productVersion"] = "  \n"
	if facts := readMachineFactsOn(ctx, "darwin", run); facts.OS != "" {
		t.Fatalf("an empty version names no system: %q", facts.OS)
	}
	missing := func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("missing") }
	if facts := readMachineFactsOn(ctx, "darwin", missing); facts.OS != "" || facts.CPU != "" || !facts.Booted.IsZero() {
		t.Fatalf("tools that fail tell nothing: %+v", facts)
	}
	if readBatteryOn(ctx, "darwin", missing) != nil || readBatteryOn(ctx, "freebsd", run) != nil {
		t.Fatal("no reading is no battery")
	}
	if facts := readMachineFactsOn(ctx, "freebsd", run); facts.OS != "" || facts.CPU != "" {
		t.Fatalf("an unknown system reads nothing: %+v", facts)
	}
}
