//go:build !windows

package agent

import (
	"context"
	"runtime"
)

func readBattery(ctx context.Context) *batteryState {
	return readBatteryOn(ctx, runtime.GOOS, runCommand)
}

func readBatteryOn(ctx context.Context, goos string, run commandRunner) *batteryState {
	switch goos {
	case "linux":
		return parseLinuxBattery(linuxPowerSupplies("/sys/class/power_supply"))
	case "darwin":
		raw, err := run(ctx, "/usr/bin/pmset", "-g", "batt")
		if err != nil {
			return nil
		}
		return parseDarwinBattery(string(raw))
	}
	return nil
}
