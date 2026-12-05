package agent

import (
	"context"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What the computer is, read once per Agent start: its operating system and
// version, processor, number of logical cores and when it last started. No
// serial numbers, user names or network details.
type machineFacts struct {
	OS     string
	CPU    string
	Cores  int
	Booted time.Time
}

func (m machineFacts) value() map[string]any {
	value := map[string]any{}
	if m.OS != "" {
		value["os"] = m.OS
	}
	if m.CPU != "" {
		value["cpu"] = m.CPU
	}
	if m.Cores > 0 {
		value["cpuCores"] = m.Cores
	}
	if !m.Booted.IsZero() {
		value["bootedAt"] = m.Booted.UTC().Format(time.RFC3339)
	}
	if len(value) == 0 {
		return nil
	}
	return value
}

// systemFacts is sent with every hello; the facts are read the first time.
var systemFacts = sync.OnceValue(func() map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	facts := readMachineFacts(ctx)
	facts.Cores = runtime.NumCPU()
	return facts.value()
})

var spaces = regexp.MustCompile(`\s+`)

// tidyName drops trademark marks and extra spaces: "Intel(R) Core(TM) i7" is "Intel Core i7".
func tidyName(name string) string {
	for _, mark := range []string{"(R)", "(r)", "(TM)", "(tm)", "®", "™"} {
		name = strings.ReplaceAll(name, mark, "")
	}
	name = strings.TrimSpace(spaces.ReplaceAllString(name, " "))
	if len(name) > 100 {
		name = strings.TrimSpace(name[:100])
	}
	return name
}

// parseOSRelease reads /etc/os-release: "Ubuntu 24.04.1 LTS".
func parseOSRelease(raw string) string {
	values := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	if name := values["PRETTY_NAME"]; name != "" {
		return tidyName(name)
	}
	return tidyName(strings.TrimSpace(values["NAME"] + " " + values["VERSION_ID"]))
}

// parseCPUInfo reads /proc/cpuinfo: the model name on a PC, the board on a Raspberry Pi.
func parseCPUInfo(raw string) string {
	found := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		key = strings.TrimSpace(key)
		if ok && found[key] == "" {
			found[key] = strings.TrimSpace(value)
		}
	}
	for _, key := range []string{"model name", "Model", "Hardware", "cpu model"} {
		if found[key] != "" {
			return tidyName(found[key])
		}
	}
	return ""
}

// parseLinuxBootTime reads the btime line of /proc/stat.
func parseLinuxBootTime(raw string) time.Time {
	for _, line := range strings.Split(raw, "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "btime" {
			if seconds, err := strconv.ParseInt(fields[1], 10, 64); err == nil && seconds > 0 {
				return time.Unix(seconds, 0)
			}
		}
	}
	return time.Time{}
}

var darwinBoot = regexp.MustCompile(`sec = ([0-9]+)`)

// parseDarwinBootTime reads `sysctl -n kern.boottime`: "{ sec = 1764800000, usec = 0 } ...".
func parseDarwinBootTime(raw string) time.Time {
	match := darwinBoot.FindStringSubmatch(raw)
	if match == nil {
		return time.Time{}
	}
	seconds, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

// windowsOSName names Windows from its registry values. Windows 11 still says
// "Windows 10" in ProductName; its build numbers start at 22000.
func windowsOSName(product, display, build string) string {
	name := strings.TrimPrefix(strings.TrimSpace(product), "Microsoft ")
	if number, err := strconv.Atoi(build); err == nil && number >= 22000 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	if display != "" {
		name += " " + display
	}
	return tidyName(name)
}
