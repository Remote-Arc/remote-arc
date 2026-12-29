package codingagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The MCP servers the Relay gives one session, beside the person's
// own: the computer's desktop (desktop.go), and the one through which agents
// start and write to each other (apps/relay/src/agents/manager/contract.ts).
// Each comes with a token bound to the run, which never goes on a command line
// that other users of the computer could see. Codex is told over its stdin
// (codex.go). For Claude Code the Agent writes an MCP configuration file only
// this user can read, in its own data folder that file tools do not open, and
// removes it when the session ends.

// ServersCapability tells the Relay this Agent takes `servers` in
// agent_session_start.
const ServersCapability = "agent_session_servers_v1"

// relayServer is one of the Relay's own servers. The Agent knows each by name:
// it never points a coding agent, and a token with it, anywhere else.
type relayServer struct {
	path  string
	token *regexp.Regexp
}

const agentsServerName = "remote_arc_agents" // AgentToolsServer in contract.ts

var relayServers = map[string]relayServer{
	desktopServerName: {"/mcp/agent-desktop", regexp.MustCompile(`^radt\.[A-Za-z0-9_-]{1,800}\.[A-Za-z0-9_-]{43}$`)},
	agentsServerName:  {"/mcp/agents", regexp.MustCompile(`^rata\.[A-Za-z0-9_-]{1,800}\.[A-Za-z0-9_-]{43}$`)},
}

var serverTool = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// checked returns the server's address and token, when the offer is really one
// of it.
func (r relayServer) checked(offer map[string]any) (address, token string, ok bool) {
	token = str(offer, "token")
	u, err := url.Parse(str(offer, "url"))
	if err != nil || !r.token.MatchString(token) || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Path != r.path || !(u.Scheme == "https" || (u.Scheme == "http" && loopback(u.Hostname()))) {
		return "", "", false
	}
	return u.String(), token, true
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// offeredServer is one of the Relay's servers for one session, and those of its
// tools that need no question.
type offeredServer struct {
	name, address, token string
	allow                []string
	// as is what a program that speaks ACP is told it is called. It reads servers of the
	// person's and the project's too, and one of those with our name would pass for ours.
	as string
}

var serverAs = regexp.MustCompile(`^` + agentsServerName + `_[0-9a-f]{8}$`)

func (o offeredServer) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + o.token}
}

// offeredServers reads the servers in a call.
func offeredServers(args map[string]any) (out []offeredServer, err error) {
	if offer, ok := args["desktop"].(map[string]any); ok {
		address, token, ok := relayServers[desktopServerName].checked(offer)
		if !ok {
			return nil, errors.New("agent_session_start needs the desktop server's https address and its token")
		}
		out = append(out, offeredServer{name: desktopServerName, address: address, token: token, allow: []string{desktopLook}, as: desktopServerName})
	}
	offers, ok := args["servers"].([]any)
	if _, present := args["servers"]; present && !ok {
		return nil, errors.New("servers must be a list")
	}
	if len(offers) > 1 {
		return nil, errors.New("agent_session_start takes one server named " + agentsServerName)
	}
	for _, value := range offers {
		offer, _ := value.(map[string]any)
		if str(offer, "name") != agentsServerName {
			return nil, errors.New("agent_session_start takes one server named " + agentsServerName)
		}
		address, token, ok := relayServers[agentsServerName].checked(offer)
		if !ok {
			return nil, errors.New("agent_session_start needs the server's https address and its token")
		}
		allow, err := serverTools(offer["allow"])
		if err != nil {
			return nil, err
		}
		as := agentsServerName
		if asked, there := offer["as"]; there {
			if as, _ = asked.(string); !serverAs.MatchString(as) {
				return nil, errors.New("the server's other name is " + agentsServerName + "_ and 8 hex digits")
			}
		}
		out = append(out, offeredServer{agentsServerName, address, token, allow, as})
	}
	return out, nil
}

// serverTools are the tools of a server that need no question. Each is named: a
// rule for all of them would also cover one that a session which asks before
// every command must ask about.
func serverTools(allow any) ([]string, error) {
	tools, ok := allow.([]any)
	if !ok || len(tools) > 100 {
		return nil, errors.New("allow must be a list of the server's tools")
	}
	out := []string{}
	for _, value := range tools {
		tool, _ := value.(string)
		if !serverTool.MatchString(tool) {
			return nil, fmt.Errorf("%q is not a tool of the server", tool)
		}
		out = append(out, tool)
	}
	return out, nil
}

// sessionServers is what one Claude Code session was given: the file with the
// servers and the rules for what they may do without asking.
type sessionServers struct {
	file  string
	allow []string
}

// serversFor writes the session's file, or no file when there are no servers.
func serversFor(args map[string]any, session string) (*sessionServers, error) {
	offered, err := offeredServers(args)
	if err != nil {
		return nil, err
	}
	out := &sessionServers{}
	entries := map[string]any{}
	for _, server := range offered {
		entry := map[string]any{"type": "http", "url": server.address, "headers": server.headers()}
		if server.name == agentsServerName {
			// Claude Code otherwise shows an agent only its own way to start others,
			// and these once it searches for them. It also waits up to 5 seconds
			// for the server, so that the first message has them.
			entry["alwaysLoad"] = true
		}
		entries[server.name] = entry
		for _, tool := range server.allow {
			out.allow = append(out.allow, "mcp__"+server.name+"__"+tool)
		}
	}
	if len(entries) == 0 {
		return out, nil
	}
	return out, out.write(session, entries)
}

func (s *sessionServers) write(session string, entries map[string]any) error {
	dir := filepath.Join(config.Dir(), "agent-desktop")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sweepServerFiles(dir, time.Now())
	clearLegacyDesktopFiles(filepath.Join(config.Home(), "agent-desktop"))
	body, err := json.Marshal(map[string]any{"mcpServers": entries})
	if err != nil {
		return err
	}
	file := filepath.Join(dir, session+".json")
	if err := os.WriteFile(file, body, 0o600); err != nil {
		return err
	}
	s.file = file
	return nil
}

// flags adds the servers to the person's own for this session.
func (s *sessionServers) flags() []string {
	if s.file == "" {
		return nil
	}
	return []string{"--mcp-config", s.file}
}

func (s *sessionServers) remove() {
	if s != nil && s.file != "" {
		_ = os.Remove(s.file)
	}
}
