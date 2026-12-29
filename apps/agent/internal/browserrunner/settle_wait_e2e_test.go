package browserrunner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// waitPages are pages whose button leads somewhere late, or not at all.
func waitPages() http.Handler {
	const done = `location.assign('/done')`
	ticker := `<div id=t></div><script>setInterval(()=>{document.getElementById('t').textContent=Date.now()},100)</script>`
	// A page that polls by chained timers from its load, as many do.
	poller := `<script>(function p(){setTimeout(p,200)})()</script>`
	// A worker that tells the page to move on 700 ms later: the page shows
	// nothing meanwhile and starts no timer or request of its own.
	worker := `new Worker('/w.js').onmessage=()=>` + done
	pages := map[string]string{
		"timer":  `<button onclick="setTimeout(()=>` + done + `,300)">Go</button>`,
		"chain":  `<button onclick="setTimeout(()=>setTimeout(()=>` + done + `,300),300)">Go</button>`,
		"frame":  `<button onclick="requestAnimationFrame(()=>setTimeout(()=>` + done + `,400))">Go</button>`,
		"fetch":  `<button onclick="fetch('/slow?ms=800').then(()=>` + done + `)">Go</button>`,
		"busy":   ticker + `<div id=o></div><button onclick="document.getElementById('o').textContent='Loading';setTimeout(()=>` + done + `,600)">Go</button>`,
		"worker": ticker + `<button onclick="` + worker + `">Go</button>`,
		// Clicks that only change the page, beside timers that have nothing
		// to do with a navigation.
		"toggle":   ticker + `<div id=o></div><button aria-expanded=false onclick="this.ariaExpanded='true';document.getElementById('o').textContent='Open'">Go</button>`,
		"polls":    poller + `<div id=o></div><button aria-expanded=false onclick="this.ariaExpanded='true';document.getElementById('o').textContent='Open'">Go</button>`,
		"tab":      ticker + `<div role=tablist><button role=tab onclick="this.classList.add('ripple');setTimeout(()=>this.classList.remove('ripple'),250);document.getElementById('o').textContent='Panel'">Go</button></div><div id=o></div>`,
		"later":    `<div id=o></div><button onclick="document.getElementById('o').textContent='Saved';setTimeout(()=>{},1000)">Go</button>`,
		"canceled": `<div id=o></div><button onclick="const t=setTimeout(()=>{},900);clearInterval(t);document.getElementById('o').textContent='Done'">Go</button>`,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		name := strings.TrimPrefix(r.URL.Path, "/")
		switch {
		case name == "done":
			fmt.Fprint(w, `<title>Done</title><h1>Done</h1>`)
		case name == "w.js":
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, "setTimeout(()=>postMessage(1),700)")
		case name == "slow":
			ms, _ := strconv.Atoi(r.URL.Query().Get("ms"))
			time.Sleep(time.Duration(ms) * time.Millisecond)
			fmt.Fprint(w, "ok")
		case pages[name] != "":
			fmt.Fprintf(w, `<title>%[1]s</title><h1>%[1]s</h1>%[2]s`, name, pages[name])
		default:
			http.NotFound(w, r)
		}
	})
}

func waitHarness(t *testing.T) (*harness, string) {
	t.Helper()
	if _, e := FindBrowser(); e != nil {
		t.Skip("no Chromium-family browser on this machine: " + e.Error())
	}
	home := t.TempDir()
	t.Cleanup(func() { letGo(home) })
	t.Setenv("REMOTEARC_HOME", home)
	site := httptest.NewServer(waitPages())
	t.Cleanup(site.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	t.Cleanup(cancel)
	m := New()
	m.userPresent = func() bool { return true }
	t.Cleanup(m.Close)
	h := &harness{t: t, m: m, ctx: ctx, policy: protocol.Policy{}}
	h.call("browser_runner_start", map[string]any{"task_id": "wait", "allowed_origins": []any{site.URL}})
	return h, site.URL
}

// clickGo opens a page, clicks its button and returns the act's result and
// how its wait after the click ended.
func clickGo(h *harness, site, page string) (map[string]any, string) {
	h.t.Helper()
	h.call("browser_runner_act", map[string]any{"session_id": "wait", "action": "navigate", "url": site + "/" + page})
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "wait"})
	var ref any
	for _, raw := range snap["elements"].([]any) {
		if el := raw.(map[string]any); el["name"] == "Go" {
			ref = el["ref"]
		}
	}
	if ref == nil {
		h.t.Fatalf("%s: no button in %v", page, snap["elements"])
	}
	var trace *actTrace
	actTraced = func(_ string, tr *actTrace) { c := *tr; trace = &c }
	defer func() { actTraced = nil }()
	out := h.call("browser_runner_act", map[string]any{"session_id": "wait", "snapshot_id": snap["snapshot_id"], "ref": ref, "action": "click"})
	why := ""
	if trace != nil {
		for _, p := range trace.phases {
			if name, _, _ := strings.Cut(p, "="); strings.HasPrefix(name, "settle_") {
				why = strings.SplitN(strings.TrimPrefix(name, "settle_"), "_", 2)[0]
			}
		}
	}
	return out, why
}

// A click that navigates only a moment later (after a timer, a frame, a
// request, a worker's message, or with a busy page around it) returns the
// new page, never the one it left.
func TestLateNavigationIsWaitedFor(t *testing.T) {
	h, site := waitHarness(t)
	for _, page := range []string{"timer", "chain", "frame", "fetch", "busy", "worker"} {
		out, why := clickGo(h, site, page)
		if out["navigated"] != true || !strings.HasSuffix(fmt.Sprint(out["url"]), "/done") {
			t.Errorf("%s: the click returned before its navigation (ended by %q): navigated=%v url=%v", page, why, out["navigated"], out["url"])
		}
	}
}

// A click on a control that only changes the view (a tab, a toggle) ends its
// wait once the page is still, even when part of the page keeps changing;
// and a click is not held up by timers, the page's or its own.
func TestBusyPageClickEndsWhenStill(t *testing.T) {
	h, site := waitHarness(t)
	for _, page := range []string{"toggle", "polls", "tab", "later", "canceled"} {
		out, why := clickGo(h, site, page)
		if out["navigated"] != false {
			t.Errorf("%s: navigated=%v", page, out["navigated"])
		}
		if why != "still" {
			t.Errorf("%s: the wait ended by %q, not when the page was still", page, why)
		}
	}
}
