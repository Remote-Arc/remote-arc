package service

import "strings"

// WindowsLookup is what Status asks Windows. The Agent reports its status
// every 30 seconds, so these ask the system itself: they used to start reg.exe
// and two PowerShells each time, which took tens of seconds on a slow computer.
type WindowsLookup struct {
	// StartupEntry is what Windows runs for the Agent at sign-in; "" when nothing.
	StartupEntry func() string
	// FindProcess is the id of a running process whose program is binary and
	// whose first argument is role; nil when there is none.
	FindProcess func(binary, role string) *int
}

// ownsStartupEntry reports whether Windows starts binary silently at sign-in.
func (c *Controller) ownsStartupEntry(entry, binary string) bool {
	return strings.Contains(strings.ToLower(entry), strings.ToLower(c.windowsRunValue())) &&
		c.installedWindowsStartupScript(binary)
}
