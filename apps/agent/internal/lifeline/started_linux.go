package lifeline

import (
	"os"
	"strconv"
	"strings"
)

// StartedAt is when a process started, counted from when this computer did, with
// what tells one start of the computer from another. It is empty for a process
// that is gone, also while nobody has asked how it ended.
func StartedAt(pid int) string {
	body, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	// The name comes second, in brackets, and may hold anything (proc(5)).
	fields := strings.Fields(string(body[strings.LastIndexByte(string(body), ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" {
		return ""
	}
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(boot)) + " " + fields[19]
}
