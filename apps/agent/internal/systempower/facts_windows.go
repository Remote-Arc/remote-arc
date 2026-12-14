//go:build windows

package systempower

import (
	"os"
	"os/user"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows/registry"
)

// New is this computer's Controller. Its facts are read the first time they
// are needed and kept for the Agent's life.
func New() Controller {
	account, err := user.Current()
	if err != nil {
		return unsupported{}
	}
	read := sync.OnceValue(func() windowsFacts { return readWindowsFacts(account.Username) })
	return &windowsPower{run: runCommand, facts: read}
}

func readWindowsFacts(account string) windowsFacts {
	f := windowsFacts{}
	if root := os.Getenv("SystemRoot"); root != "" {
		path := filepath.Join(root, "System32", "shutdown.exe")
		if _, err := os.Stat(path); err == nil {
			f.shutdown = path
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, registry.QUERY_VALUE); err == nil {
		auto, _, _ := k.GetStringValue("AutoAdminLogon")
		name, _, _ := k.GetStringValue("DefaultUserName")
		k.Close()
		f.autoSignIn = auto == "1" && sameAccount(name, account)
	}
	// The Agent starts at sign-in from this value (internal/service).
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE); err == nil {
		_, _, err := k.GetStringValue("Remote Arc Agent")
		k.Close()
		f.atSignIn = err == nil
	}
	return f
}
