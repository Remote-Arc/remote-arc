package browserrunner

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// sessionItemsLocked lists the tasks open in this Agent run, sorted by id.
// The caller holds m.mu.
func (m *Manager) sessionItemsLocked() []map[string]any {
	items := []map[string]any{}
	for id, s := range m.sessions {
		state := s.cp.State
		if s.starting.Load() {
			state = "starting"
		}
		items = append(items, map[string]any{"session_id": id, "state": state, "last_url": s.cp.LastURL, "browser_running": s.live()})
	}
	sort.Slice(items, func(i, j int) bool { return fmt.Sprint(items[i]["session_id"]) < fmt.Sprint(items[j]["session_id"]) })
	return items
}

// InventoryFingerprint changes exactly when what the Dashboard shows about
// this computer's browser tasks changes: a task appears or goes, its state,
// whether its browser runs, or its site. It stays on this computer; the Agent
// compares it to tell the Relay that those lists need reloading (runner_state_v1).
// Page paths, titles and the AI's individual steps are left out on purpose.
func (m *Manager) InventoryFingerprint() string {
	m.mu.Lock()
	items := m.sessionItemsLocked()
	m.mu.Unlock()
	var b strings.Builder
	for _, item := range items {
		host := ""
		if parsed, e := url.Parse(fmt.Sprint(item["last_url"])); e == nil {
			host = parsed.Hostname()
		}
		fmt.Fprintf(&b, "%s\x00%s\x00%t\x00%s\n", item["session_id"], item["state"], item["browser_running"], host)
	}
	return b.String()
}
