package lifeline

import (
	"strconv"

	"golang.org/x/sys/windows"
)

// StartedAt is the moment a process started, or empty for one that is gone.
func StartedAt(pid int) string {
	if at := createdAt(uint32(pid)); at != 0 {
		return strconv.FormatInt(at, 10)
	}
	return ""
}

// createdAt is that moment in nanoseconds, or 0 for one that is gone.
func createdAt(pid uint32) int64 {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	var code uint32
	const stillActive = 259
	if windows.GetExitCodeProcess(process, &code) != nil || code != stillActive {
		return 0
	}
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(process, &created, &exited, &kernel, &user) != nil {
		return 0
	}
	return created.Nanoseconds()
}
