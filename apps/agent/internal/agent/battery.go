package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A laptop's battery: how full it is and whether it runs on mains power. A
// computer with no battery reports none.
type batteryState struct {
	Percent   int
	PluggedIn bool
}

func (b *batteryState) value() map[string]any {
	if b == nil || b.Percent < 0 || b.Percent > 100 {
		return nil
	}
	return map[string]any{"percent": b.Percent, "pluggedIn": b.PluggedIn}
}

// parseLinuxBattery reads /sys/class/power_supply, given as each supply's
// files (type, capacity, status, online, scope). A mouse or keyboard battery
// (scope Device) is not the computer's.
func parseLinuxBattery(supplies map[string]map[string]string) *batteryState {
	var battery *batteryState
	mains := false
	for _, files := range supplies {
		switch files["type"] {
		case "Mains", "USB":
			if files["online"] == "1" {
				mains = true
			}
		case "Battery":
			if files["scope"] == "Device" || battery != nil {
				continue
			}
			percent, err := strconv.Atoi(files["capacity"])
			if err != nil || percent < 0 || percent > 100 {
				continue
			}
			status := files["status"]
			battery = &batteryState{Percent: percent, PluggedIn: status == "Charging" || status == "Full" || status == "Not charging"}
		}
	}
	if battery != nil && mains {
		battery.PluggedIn = true
	}
	return battery
}

var pmsetBattery = regexp.MustCompile(`InternalBattery[^\n]*?\s([0-9]{1,3})%`)

// parseDarwinBattery reads `pmset -g batt`. A Mac without a battery lists no InternalBattery.
func parseDarwinBattery(raw string) *batteryState {
	match := pmsetBattery.FindStringSubmatch(raw)
	if match == nil {
		return nil
	}
	percent, err := strconv.Atoi(match[1])
	if err != nil || percent > 100 {
		return nil
	}
	return &batteryState{Percent: percent, PluggedIn: strings.Contains(raw, "'AC Power'")}
}

// windowsBattery reads GetSystemPowerStatus: flag 128 means no system battery,
// and 255 is unknown for the line status and the percentage.
func windowsBattery(acLine, flag, percent byte) *batteryState {
	if flag&128 != 0 || flag == 255 || percent > 100 {
		return nil
	}
	return &batteryState{Percent: int(percent), PluggedIn: acLine == 1}
}

// linuxPowerSupplies reads each supply's files under /sys/class/power_supply.
func linuxPowerSupplies(dir string) map[string]map[string]string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	supplies := map[string]map[string]string{}
	for _, entry := range entries {
		files := map[string]string{}
		for _, name := range []string{"type", "capacity", "status", "online", "scope"} {
			if raw, err := os.ReadFile(filepath.Join(dir, entry.Name(), name)); err == nil {
				files[name] = strings.TrimSpace(string(raw))
			}
		}
		supplies[entry.Name()] = files
	}
	return supplies
}
