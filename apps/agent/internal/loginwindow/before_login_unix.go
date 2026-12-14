//go:build !windows

package loginwindow

import (
	"os"
	"syscall"
)

// BeforeLoginInstalled reports whether the before-login service and the
// helper serve the account uid: its LaunchDaemon is installed and the
// helper's settings name it, both files root's. A Mac with FileVault is
// offered Restart only then (internal/systempower), because only then does
// it come back to Remote Arc at its login window.
func BeforeLoginInstalled(uid int) bool {
	return beforeLoginInstalled(BeforeLoginPlistPath(uid), ConfigPath, uid, 0)
}

func beforeLoginInstalled(plist, config string, uid int, owner uint32) bool {
	for _, path := range []string{plist, config} {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != owner {
			return false
		}
	}
	data, err := os.ReadFile(config)
	if err != nil {
		return false
	}
	c, err := ParseConfig(data)
	return err == nil && c.Serves(uid)
}
