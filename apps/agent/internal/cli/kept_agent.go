package cli

import (
	"fmt"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/release"
)

// keptAgentMessage explains why a launch did not replace the running Agent.
// When this command is older, the usual cause is an old global npm install that
// npx prefers over the registry, so lead with @latest; a rollback stays explicit.
// An exact release is named by the npm package that has it (release.NPMPackage).
func keptAgentMessage(running, invoked string) string {
	rollback := fmt.Sprintf("npx %s@%s --force-update", release.NPMPackage(invoked), invoked)
	if running == invoked {
		return fmt.Sprintf("Agent v%s is already running and was kept. To restart it with this version anyway, run %s.", running, rollback)
	}
	return fmt.Sprintf("This command is Agent v%s, older than the running Agent v%s, so the Agent was kept. An old global install can make npx run an old version: use npx remotearc@latest, or remove an old global install with npm uninstall -g remotelink. To roll back on purpose, run %s.", invoked, running, rollback)
}
