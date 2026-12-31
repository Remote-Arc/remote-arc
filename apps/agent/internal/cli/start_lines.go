package cli

import (
	"fmt"
	"os"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// What the Agent writes to its log as it starts.

func logRuntime(log *journal.Journal, version string, core *execution.Core) {
	log.Log("info", "Go device runtime "+version+" · local mode "+core.Mode)
	log.Log("info", fmt.Sprintf("File writes: %s · Undo: %s · device state: durable", config.FileDurability(), config.UndoDurability()))
	log.Log("info", fmt.Sprintf("Local tools ready: %d execution tools and 5 device tools.", len(core.ListTools())))
}

// appPermissionsEnv is set by the desktop app on a Mac when it could not start
// this Agent as a program that answers for itself, to why
// (apps/desktop/src-tauri/agent-process/src/mac.rs).
const appPermissionsEnv = "REMOTEARC_APP_PERMISSIONS"

// logAppPermissions says when macOS checks this Agent against the desktop app's
// permissions, so that a permission given to the Agent does not count.
func logAppPermissions(log *journal.Journal) {
	if why := os.Getenv(appPermissionsEnv); why != "" {
		log.Log("warn", "The desktop app could not start this Agent under its own macOS permissions ("+why+"). Until the Agent next starts in the background, Screen Recording and Accessibility are checked for the app.")
	}
}
