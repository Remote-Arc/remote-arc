package codingagent

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The Relay's desktop server for one Agent Orchestration run
// (apps/relay/src/mcp/agent-desktop-mcp.ts). Claude Code reaches this
// computer's desktop through it rather than directly, so the owner's consent,
// one AI at a time and Live Desktop apply to it as to every other AI. The
// Relay sends the server's address and a token bound to the run; the Agent
// writes them to an MCP configuration file only this user can read, in its
// own data folder that file tools do not open, never to a command line other
// users of the computer could see, and removes the file when the session ends.

// desktopServerName is the server's name in Claude Code, and so in its
// permission rules; the Relay uses the same (AGENT_DESKTOP_MCP_NAME).
const desktopServerName = "remote_arc_desktop"

// desktopFileAge outlasts the token (seven days): an older file left by an
// Agent that stopped abruptly is useless and removed.
const desktopFileAge = 8 * 24 * time.Hour

var desktopToken = regexp.MustCompile(`^radt\.[A-Za-z0-9_-]{1,800}\.[A-Za-z0-9_-]{43}$`)

// desktopSessionFile is the name of a file the Agent writes for one session (newID).
var desktopSessionFile = regexp.MustCompile(`^as_[0-9a-f]{16}\.json$`)

type desktopServer struct{ file string }

// desktopServerFor writes the session's MCP configuration when the Relay
// offered the desktop, and returns nil when it did not.
func desktopServerFor(args map[string]any, session string) (*desktopServer, error) {
	offer, ok := args["desktop"].(map[string]any)
	if !ok {
		return nil, nil
	}
	address, token := str(offer, "url"), str(offer, "token")
	u, err := url.Parse(address)
	if err != nil || !desktopToken.MatchString(token) || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Path != "/mcp/agent-desktop" || !(u.Scheme == "https" || (u.Scheme == "http" && loopback(u.Hostname()))) {
		return nil, errors.New("agent_session_start needs the desktop server's https address and its token")
	}
	dir := filepath.Join(config.Dir(), "agent-desktop")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	sweepDesktopFiles(dir, time.Now())
	clearLegacyDesktopFiles(filepath.Join(config.Home(), "agent-desktop"))
	body, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{desktopServerName: map[string]any{
		"type": "http", "url": u.String(), "headers": map[string]string{"Authorization": "Bearer " + token},
	}}})
	file := filepath.Join(dir, session+".json")
	if err := os.WriteFile(file, body, 0o600); err != nil {
		return nil, err
	}
	return &desktopServer{file: file}, nil
}

// rules lets Claude Code look at the screen without asking; acting on it
// follows the session's permission mode, as any other tool does.
func (d *desktopServer) rules() []string {
	if d == nil {
		return nil
	}
	return []string{"mcp__" + desktopServerName + "__desktop_snapshot"}
}

// flags adds the server to the person's own MCP servers for this session.
func (d *desktopServer) flags() []string {
	if d == nil {
		return nil
	}
	return []string{"--mcp-config", d.file}
}

func (d *desktopServer) remove() {
	if d != nil {
		_ = os.Remove(d.file)
	}
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// sweepDesktopFiles removes configuration files older than any token in them.
func sweepDesktopFiles(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") && now.Sub(info.ModTime()) > desktopFileAge {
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
