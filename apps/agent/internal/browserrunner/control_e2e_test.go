package browserrunner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// One button that says "Continue" until the name is filled in, and then, in
// its place, "Pay $50.00"; another counts down meanwhile. Both as a page of
// their own and as a form embedded in one. Nothing here moves by a timer: after
// every act the Runner waits for the page to come to rest.
func reusedButton(paid, resent *atomic.Int32) http.Handler {
	mux := http.NewServeMux()
	const form = `<label>Name <input id="name"></label>
<button type="button" id="go">Continue</button>
<button type="button" id="resend">Resend in 900s</button>
<script>
const go = document.getElementById("go"), resend = document.getElementById("resend");
document.getElementById("name").oninput = () => { go.textContent = "Pay $50.00"; resend.textContent = "Resend in 899s"; };
go.onclick = () => { if (go.textContent !== "Continue") fetch("/paid", { method: "POST" }).then(() => { document.title = "Paid"; }); };
resend.onclick = () => fetch("/resent", { method: "POST" });
</script>`
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, "<!doctype html><html><body>"+body+"</body></html>")
		}
	}
	mux.HandleFunc("/plain", page("<h1>Tickets</h1>"+form))
	mux.HandleFunc("/embedded", page(`<h1>Tickets</h1><iframe src="/plain" width="600" height="400"></iframe>`))
	mux.HandleFunc("/paid", func(w http.ResponseWriter, _ *http.Request) { paid.Add(1) })
	mux.HandleFunc("/resent", func(w http.ResponseWriter, _ *http.Request) { resent.Add(1) })
	return mux
}

func TestE2EAButtonThatSaysSomethingElseIsNotPressed(t *testing.T) {
	for _, path := range []string{"/plain", "/embedded"} {
		t.Run(path[1:], func(t *testing.T) {
			h, _, _, _ := newHarness(t)
			var paid, resent atomic.Int32
			srv := httptest.NewServer(reusedButton(&paid, &resent))
			t.Cleanup(srv.Close)
			eventually := func(what string, done func() bool) {
				t.Helper()
				for end := time.Now().Add(5 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
					if time.Now().After(end) {
						t.Fatal(what)
					}
				}
			}
			act := func(args map[string]any) map[string]any {
				return merge(map[string]any{"session_id": "reused", "action": "click"}, args)
			}
			h.call("browser_runner_start", map[string]any{"task_id": "reused", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + path})
			snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "reused"})
			on := func(name string) map[string]any {
				return map[string]any{"snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "", name)}
			}
			button, submit := on("continue"), map[string]any{"effect": "submit", "idempotency_key": "tickets-1"}

			// Filling a field moves both on. The one that counted down is still the
			// same button.
			h.call("browser_runner_act", act(merge(on("name"), map[string]any{"action": "fill", "value": "Sam"})))
			h.call("browser_runner_act", act(on("resend")))
			eventually("the button that counts down was not pressed", func() bool { return resent.Load() == 1 })

			// The other does something else now. No way in presses it.
			for _, press := range []map[string]any{
				{},
				{"effect": "navigation"},
				submit,
				{"action": "press", "key": "Space"},
				merge(map[string]any{"action": "press", "key": "Enter"}, submit),
			} {
				h.fail("browser_runner_act", act(merge(button, press)), "STALE_REF")
			}
			status := h.call("browser_runner_status", map[string]any{"session_id": "reused"})
			if effects := fmt.Sprint(status["submit_effects"]); effects != "[]" && effects != "<nil>" {
				t.Fatalf("a press that was refused is on record as sent: %s", effects)
			}

			// Read again, it is pressed as what it is now, under the same key.
			snap = h.call("browser_runner_snapshot", map[string]any{"session_id": "reused"})
			if n := paid.Load(); n != 0 {
				t.Fatalf("paid %d times before the page was read again", n)
			}
			h.call("browser_runner_act", act(merge(on("pay $50.00"), submit)))
			eventually("the payment was not sent", func() bool { return paid.Load() == 1 })
		})
	}
}

// Places to type in, which often have no name but the words in them, and links
// that move on while an AI types.
var livelyPage = `<h1>Market</h1>
<div class="box" contenteditable>one </div>
<div class="box" contenteditable role="textbox">two </div>
<div class="box" contenteditable>three Write a message</div>
<div class="box" contenteditable data-placeholder="Message four"><p>four <br></p></div>
<div class="box" contenteditable aria-label="five box"></div>
<input class="box" placeholder="six box">
<textarea class="box" placeholder="seven box"></textarea>
<ul id="log"></ul>
<p><a id="row" href="/coin">BTC $50,000</a></p>
<p><a id="here" href="#order">Sell at $50,000</a></p>
<p><a id="same" href="/#swap">Swap at $50,000</a></p>
<p><a id="script" href="javascript:void 0">Buy at $50,000</a></p>
<p><a id="step" href="/coin">Continue</a></p>
<p><a id="total" href="/coin">Pay $50.00</a></p>
<p><a id="long" href="/coin?` + strings.Repeat("x", 400) + `=1">Offer $50</a></p>
<script>
const say = (words) => { document.getElementById("log").insertAdjacentHTML("beforeend", "<li>" + words + "</li>"); };
document.querySelectorAll(".box").forEach((box, n) => {
  box.onclick = () => say("clicked-" + (n + 1));
  box.onkeydown = (e) => { e.preventDefault(); say("pressed-" + e.key.trim() + (n + 1)); };
});
for (const id of ["here", "same", "script"]) document.getElementById(id).onclick = () => say("pressed-" + id);
// Typing in the sixth box moves every link on. The long one goes to another
// address, which differs only after the first 300 letters.
document.querySelectorAll(".box")[5].oninput = () => {
  const now = {
    row: "BTC $50,017", here: "Sell at $50,017", same: "Swap at $50,017", script: "Buy at $50,017",
    step: "Pay $50.00", total: "Pay $100.00", long: "Offer $90",
  };
  for (const id in now) document.getElementById(id).textContent = now[id];
  const long = document.getElementById("long");
  long.href = long.href.replace("=1", "=2");
};
</script>`

func lively(t *testing.T) (*harness, map[string]any) {
	h, _, _, _ := newHarness(t)
	mux := http.NewServeMux()
	page := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, "<!doctype html><html><body>"+body+"</body></html>")
		}
	}
	mux.HandleFunc("/", page(livelyPage))
	mux.HandleFunc("/coin", page("<h1>One coin</h1>"))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	h.call("browser_runner_start", map[string]any{"task_id": "lively", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + "/"})
	return h, h.call("browser_runner_snapshot", map[string]any{"session_id": "lively"})
}

func TestE2EWhatIsTypedInABoxDoesNotMakeItAnother(t *testing.T) {
	h, snap := lively(t)
	names := []string{"one", "two", "three", "four", "five", "six", "seven"}
	// All of it with one snapshot, as an AI writes in a chat.
	for i, name := range names {
		on := func(args map[string]any) map[string]any {
			return merge(map[string]any{"session_id": "lively", "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "textbox", name)}, args)
		}
		h.call("browser_runner_act", on(map[string]any{"action": "fill", "value": "Pay 9 to Maya " + name}))
		h.call("browser_runner_act", on(map[string]any{"action": "click"}))
		// Every key is compared the same way. The Runner looks at the page for
		// some seconds after an Enter, so only the ones without a name get it.
		key := map[string]any{"action": "press", "key": "Space"}
		if i < 4 {
			key = map[string]any{"action": "press", "key": "Enter", "effect": "submit", "idempotency_key": "box-" + name}
		}
		h.call("browser_runner_act", on(key))
	}
	text := fmt.Sprint(h.call("browser_runner_snapshot", map[string]any{"session_id": "lively"})["text"])
	for i, name := range names {
		pressed := "pressed-"
		if i < 4 {
			pressed += "Enter"
		}
		for _, done := range []string{"clicked-", pressed} {
			if want := fmt.Sprint(done, i+1); !strings.Contains(text, want) {
				t.Errorf("box %s: %q is not on the page: %s", name, want, text)
			}
		}
	}
}

func TestE2EALinkIsKnownByItsAddressWhileItsWordsMoveOn(t *testing.T) {
	h, snap := lively(t)
	on := func(role, name string) map[string]any {
		return map[string]any{"session_id": "lively", "action": "click", "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, role, name)}
	}
	h.call("browser_runner_act", merge(on("textbox", "six box"), map[string]any{"action": "fill", "value": "Sam"}))
	// The first three act on this page, so what they say is all there is to go by.
	for _, name := range []string{"sell at", "swap at", "buy at", "continue", "pay $50", "offer"} {
		h.fail("browser_runner_act", on("link", name), "ask them to press it themselves")
	}
	if out := h.call("browser_runner_act", on("link", "btc")); !strings.HasSuffix(fmt.Sprint(out["url"]), "/coin") {
		t.Fatalf("the row with the new price did not open: %v", out)
	}
}

// A chart: a link and two shapes, all under a banner that takes the mouse, so
// the Agent clicks them directly, as it does in a window that is put away.
const chartPage = `<h1>Chart</h1>
<svg width="300" height="60">
<a href="/coin"><text x="10" y="30">Open the coin</text></a>
<g role="button" aria-label="Show March"><rect x="110" y="5" width="60" height="40"></rect></g>
<g role="checkbox" aria-label="Log scale" aria-checked="false"><rect x="200" y="5" width="60" height="40"></rect></g>
</svg>
<p id="log"></p>
<div style="position:fixed;inset:0;z-index:9">A banner over everything</div>
<script>
document.querySelector("[role=button]").addEventListener("click", () => { document.getElementById("log").textContent = "March is shown"; });
document.querySelector("svg").addEventListener("click", (e) => {
  const box = e.target.closest("[role=checkbox]");
  if (box) box.setAttribute("aria-checked", String(box.getAttribute("aria-checked") !== "true"));
});
</script>`

func TestE2EALinkOrShapeInAChartIsClickedWithoutTheMouse(t *testing.T) {
	h, _, _, _ := newHarness(t)
	mux := http.NewServeMux()
	for path, body := range map[string]string{"/": chartPage, "/coin": "<h1>One coin</h1>"} {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, "<!doctype html><html><body>"+body+"</body></html>")
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	h.call("browser_runner_start", map[string]any{"task_id": "chart", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + "/"})
	act := func(role, name, action string) map[string]any {
		snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "chart"})
		return h.call("browser_runner_act", map[string]any{"session_id": "chart", "action": action, "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, role, name)})
	}
	for _, step := range []struct {
		action string
		want   bool
	}{{"check", true}, {"check", true}, {"uncheck", false}} {
		if out := act("checkbox", "log scale", step.action); out["checked"] != step.want {
			t.Fatalf("%s: %v", step.action, out)
		}
	}
	// The AI reads where a link in a chart goes, as it does for any other link.
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "chart"})
	coin := ref(t, snap, "link", "open the coin")
	for _, raw := range snap["elements"].([]any) {
		if el := raw.(map[string]any); el["ref"] == coin && el["href"] != srv.URL+"/coin" {
			t.Fatalf("the address of the link in the chart reads %q", el["href"])
		}
	}
	if out := act("button", "show march", "click"); !strings.Contains(fmt.Sprint(out["note"]), "direct element click") {
		t.Fatalf("this did not go the way without the mouse: %v", out)
	}
	if snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "chart"}); !strings.Contains(fmt.Sprint(snap["text"]), "March is shown") {
		t.Fatalf("the shape was not pressed: %v", snap["text"])
	}
	if out := act("link", "open the coin", "click"); out["navigated"] != true || !strings.HasSuffix(fmt.Sprint(out["url"]), "/coin") {
		t.Fatalf("the link did not open: %v", out)
	}
}
