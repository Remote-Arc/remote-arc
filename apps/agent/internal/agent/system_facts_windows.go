package agent

import (
	"context"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func readMachineFacts(context.Context) machineFacts {
	var facts machineFacts
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		product, _, _ := key.GetStringValue("ProductName")
		display, _, _ := key.GetStringValue("DisplayVersion")
		build, _, _ := key.GetStringValue("CurrentBuildNumber")
		key.Close()
		if product != "" {
			facts.OS = windowsOSName(product, display, build)
		}
	}
	if key, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		name, _, _ := key.GetStringValue("ProcessorNameString")
		key.Close()
		facts.CPU = tidyName(name)
	}
	// Milliseconds since Windows started, sleep included.
	facts.Booted = time.Now().Add(-windows.DurationSinceBoot()).Truncate(time.Minute)
	return facts
}
