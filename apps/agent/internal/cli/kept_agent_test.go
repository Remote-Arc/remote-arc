package cli

import (
	"strings"
	"testing"
)

func TestKeptAgentMessageLeadsWithLatestForOlderCommands(t *testing.T) {
	if got := keptAgentMessage("0.6.3", "0.6.3"); !strings.Contains(got, "already running") || !strings.Contains(got, "npx remotelink@0.6.3 --force-update") {
		t.Fatal(got)
	}
	got := keptAgentMessage("0.6.2-rc.7", "0.6.2-rc.6")
	latest, rollback := strings.Index(got, "npx remotearc@latest"), strings.Index(got, "--force-update")
	if latest < 0 || rollback < latest || !strings.Contains(got, "npm uninstall -g remotelink") || !strings.Contains(got, "roll back on purpose") {
		t.Fatal(got)
	}
	// An exact release from 0.9.1 on is named by the remotearc package.
	if got := keptAgentMessage("0.9.1", "0.9.1"); !strings.Contains(got, "npx remotearc@0.9.1 --force-update") {
		t.Fatal(got)
	}
	if got := keptAgentMessage("0.9.3", "0.9.2"); !strings.Contains(got, "npx remotearc@0.9.2 --force-update") {
		t.Fatal(got)
	}
}
