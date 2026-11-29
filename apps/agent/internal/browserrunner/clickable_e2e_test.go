package browserrunner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// clickablePage is laid out like App Store Connect's App Privacy page: "Set Up"
// cards that only a script makes clickable (cursor:pointer, no role, no
// tabindex), a card around a real button, and a page-wide click catcher.
const clickablePage = `<!doctype html><html><head><title>Console</title></head><body style="margin:0">
<h1>App Privacy</h1>
<div id="name-card" style="cursor:pointer;padding:12px;width:300px"><span>Set Up Name</span></div>
<div id="email-card" style="cursor:pointer;padding:12px;width:300px"><button type="button">Edit email</button></div>
<div id="catcher" style="cursor:pointer;position:fixed;inset:0;z-index:-1">Background</div>
<p id="opened">nothing opened</p>
<script>
document.getElementById("name-card").addEventListener("click", () => {
  document.getElementById("opened").textContent = "Name dialog open";
});
</script></body></html>`

func TestE2EScriptClickableControlsAreListedAndClicked(t *testing.T) {
	h, _, _, _ := newHarness(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, clickablePage)
	}))
	t.Cleanup(srv.Close)
	h.call("browser_runner_start", map[string]any{"task_id": "console", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + "/privacy"})
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "console"})

	var names []string
	for _, raw := range snap["elements"].([]any) {
		el := raw.(map[string]any)
		names = append(names, fmt.Sprint(el["role"], ":", el["name"]))
	}
	count := func(want string) int {
		n := 0
		for _, name := range names {
			if strings.Contains(name, want) {
				n++
			}
		}
		return n
	}
	if count("clickable:Set Up Name") != 1 {
		t.Fatalf("the script-clickable card is listed once: %v", names)
	}
	if count("Edit email") != 1 {
		t.Fatalf("a card around a real button is that button's, not listed again: %v", names)
	}
	if count("Background") != 0 {
		t.Fatalf("a page-sized click catcher is left out: %v", names)
	}

	h.call("browser_runner_act", map[string]any{"session_id": "console", "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "clickable", "set up name"), "action": "click"})
	h.call("browser_runner_wait", map[string]any{"session_id": "console", "until": "text", "text": "Name dialog open", "timeout_ms": 5000})
}
