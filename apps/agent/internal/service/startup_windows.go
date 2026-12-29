package service

import (
	"errors"
	"runtime"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Windows notes here what the person chose in Settings > Apps > Startup or Task Manager
// for the programs of the Run key. It is read and never written: it is theirs.
const startupApproved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`

func nativeStartup(string) *Startup {
	return &Startup{Off: func() *bool { return startupTurnedOff(startupApproved) }, Open: openStartupApps}
}

func startupTurnedOff(path string) *bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return noStartupNote(err)
	}
	defer key.Close()
	note, _, err := key.GetBinaryValue(startupName)
	if err != nil {
		return noStartupNote(err)
	}
	return startupApproval(note, true)
}

// noStartupNote is for a note that is not there; one that cannot be read says nothing.
func noStartupNote(err error) *bool {
	if errors.Is(err, registry.ErrNotExist) {
		return startupApproval(nil, false)
	}
	return nil
}

func openStartupApps() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// The shell opens addresses through COM, which this thread may not have started yet.
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	verb, address := windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr("ms-settings:startupapps")
	return windows.ShellExecute(0, verb, address, nil, nil, windows.SW_SHOWNORMAL)
}
