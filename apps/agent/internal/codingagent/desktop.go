package codingagent

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The Relay's desktop server for one Agent Orchestration run
// (apps/relay/src/mcp/agent-desktop-mcp.ts). A coding agent reaches this
// computer's desktop through it rather than directly, so the owner's consent,
// one AI at a time and Live Desktop apply to it as to every other AI.

// desktopServerName is the server's name in the coding agent, and so in its
// permission rules; the Relay uses the same (AGENT_DESKTOP_MCP_NAME).
const desktopServerName = "remote_arc_desktop"

// desktopLook looks at the screen, which Claude Code may do without asking;
// acting on it follows the session's permission mode, as any other tool does.
const (
	desktopLook = "desktop_snapshot"
	desktopAct  = "desktop_act"
)

// serverFileAge outlasts the tokens (seven days): an older file left by an
// Agent that stopped abruptly is useless and removed.
const serverFileAge = 8 * 24 * time.Hour

// desktopSessionFile is the name of a file the Agent writes for one session (newID).
var desktopSessionFile = regexp.MustCompile(`^as_[0-9a-f]{16}\.json$`)

// sweepServerFiles removes configuration files older than any token in them.
func sweepServerFiles(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && now.Sub(info.ModTime()) > serverFileAge {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

// clearLegacyDesktopFiles removes the session files earlier releases kept in
// ~/agent-desktop, outside the Agent's data folder, then the folder once it is
// empty. Anything else there is left alone.
func clearLegacyDesktopFiles(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && desktopSessionFile.MatchString(entry.Name()) {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
	_ = os.Remove(dir)
}
