package browserrunner

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pagesServer serves the kinds of page a step can lead to: plain ones, ones
// that draw themselves after a request, ones that never stop asking or
// changing, and forms after which a check comes up. It counts what was sent.
func pagesServer(t *testing.T) (base string, sent *atomic.Int32, shown chan int64) {
	t.Helper()
	sent, shown = &atomic.Int32{}, make(chan int64, 1)
	// Each page notes when it last changed, and the longest time in which it did
	// nothing at all, not even its own clock.
	const diary = `<script>(()=>{const at=()=>performance.now();let last=at();window.diary={changed:0,gap:0,still:0,until:0};
new MutationObserver(()=>{const now=at();Object.assign(diary,{changed:now,gap:Math.max(diary.gap,now-diary.changed)})}).observe(document,{subtree:true,childList:true,characterData:true});
setInterval(()=>{const now=at();if(now-last>diary.still)Object.assign(diary,{still:now-last,until:now});last=now},50)})()</script>`
	page := func(title, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<!doctype html><html><head><title>%s</title>%s</head><body><h1>%s</h1>%s</body></html>", title, diary, title, body)
		}
	}
	answer := func(after time.Duration, kind, text string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(after)
			w.Header().Set("Content-Type", kind)
			fmt.Fprint(w, text)
		}
	}
	const load = `<main id="m">Loading</main><script>fetch('%s').then(r=>r.text()).then(t=>{document.getElementById('m').textContent=t})</script>`
	// Some pages ask for their data only a while after they have loaded.
	const loadLater = `<main id="m">Loading</main><script>addEventListener('load',()=>setTimeout(()=>fetch('/api/quick').then(r=>r.text()).then(t=>{document.getElementById('m').textContent=t}),%d))</script>`
	const poll = `<p id="n"></p><script>let n=0;const ask=()=>fetch('/api/poll').then(()=>{document.getElementById('n').textContent='Checked '+(++n)});setInterval(ask,%d);ask()</script>`
	// What a form's button does. show(kind) brings up the check. An address with
	// "captcha" in it would count as one, so the pages call theirs a puzzle. With
	// tell=1 in its address, the page tells the server how long after the submit
	// it showed the check.
	const form = `<form><label>Name <input name="name"></label><button type="button" id="b">Send form</button><button type="button" id="other" onclick="document.getElementById('s').textContent='Other done'">Other step</button></form><p id="s"></p><div id="c"></div>
<script>const show=(kind)=>{top.shownAt=Date.now();document.getElementById('c').innerHTML={puzzle:'<iframe src="/captcha#frame=challenge" width="400" height="400"></iframe>',password:'<label>Password <input type="password"></label>',code:'<label>Code <input autocomplete="one-time-code"></label>'}[kind];if(q.get('tell'))fetch('/api/shown?after='+(top.shownAt-top.sentAt))};
const q=new URLSearchParams(location.search),kind=q.get('check');
document.getElementById('b').onclick=()=>{top.sentAt=Date.now();%s;if(kind)setTimeout(()=>show(kind),q.get('after')||1500)}</script>`
	mux := http.NewServeMux()
	mux.HandleFunc("/api/quick", answer(200*time.Millisecond, "text/plain", "Quick answer"))
	mux.HandleFunc("/api/slow", answer(1800*time.Millisecond, "text/plain", "Slow answer"))
	mux.HandleFunc("/api/poll", answer(20*time.Millisecond, "text/plain", "ok"))
	mux.HandleFunc("/api/shown", func(w http.ResponseWriter, r *http.Request) {
		if after, e := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64); e == nil {
			select {
			case shown <- after:
			default:
			}
		}
	})
	mux.HandleFunc("/api/send", func(w http.ResponseWriter, _ *http.Request) { sent.Add(1); fmt.Fprint(w, "ok") })
	mux.HandleFunc("/view.js", answer(1500*time.Millisecond, "text/javascript", "document.getElementById('m').textContent='View drawn'"))
	mux.HandleFunc("/start", page("Start", `<a href="/static">Static page</a> <a href="/slow">Slow page</a> <a href="/polling">Polling page</a> <a href="/counting">Counting page</a> <a href="/after-600">Soon page</a> <a href="/after-1500">Later page</a> <a href="/restless">Restless page</a>
<button type="button" id="spa">Next view</button><button type="button" id="code">Code view</button><main id="m">First view</main>
<script>document.getElementById('spa').onclick=()=>{history.pushState({},'','/view-2');fetch('/api/quick').then(r=>r.text()).then(t=>{document.getElementById('m').textContent=t})};
document.getElementById('code').onclick=()=>{history.pushState({},'','/view-3');document.head.append(Object.assign(document.createElement('script'),{src:'/view.js'}))}</script>`))
	mux.HandleFunc("/static", page("Static", "<p>Plain text</p>"))
	mux.HandleFunc("/slow", page("Slow", fmt.Sprintf(load, "/api/slow")))
	mux.HandleFunc("/after-600", page("Soon", fmt.Sprintf(loadLater, 600)))
	mux.HandleFunc("/after-1500", page("Later", fmt.Sprintf(loadLater, 1500)))
	mux.HandleFunc("/polling", page("Polling", "<p>Ready</p><script>setInterval(()=>fetch('/api/poll'),700);fetch('/api/poll')</script>"))
	mux.HandleFunc("/counting", page("Counting", "<p>Ready</p>"+fmt.Sprintf(poll, 700)))
	mux.HandleFunc("/restless", page("Restless", `<p>Ready</p><p id="n"></p><script>let n=0;setInterval(()=>{document.getElementById('n').textContent=++n},50)</script>`))
	mux.HandleFunc("/form", page("Form", `<form method="post" action="/sent"><label>Name <input name="name"></label><button>Send form</button></form>`))
	mux.HandleFunc("/sent", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/thanks", http.StatusSeeOther) })
	mux.HandleFunc("/thanks", page("Thanks", "<p>Reference 1234</p>"))
	mux.HandleFunc("/captcha", answer(0, "text/plain", "Synthetic human verification"))
	// The challenge's frame is on the page from the start, as the big vendors'
	// are, and shows itself 1.5 s after a submit that was already answered.
	mux.HandleFunc("/mounted", page("Mounted", `<form><label>Name <input name="name"></label><button type="button" onclick="top.sentAt=Date.now();fetch('/api/send',{method:'POST'}).then(()=>{document.getElementById('s').textContent='Received'});setTimeout(()=>{top.shownAt=Date.now();document.getElementById('c').style.display='block'},1500)">Send form</button></form><p id="s"></p>
<iframe id="c" src="/captcha#frame=challenge" style="display:none;width:400px;height:400px"></iframe>`))
	// Nothing on these pages says beforehand that a check may come up.
	mux.HandleFunc("/silent", page("Silent", fmt.Sprintf(form, `document.getElementById('b').disabled=true`)))
	mux.HandleFunc("/tracked", page("Tracked", fmt.Sprintf(form, `document.body.append(Object.assign(new Image(),{src:'/pixel'}),document.createElement('script'));navigator.sendBeacon('/beacon')`)))
	mux.HandleFunc("/polled", page("Polled", fmt.Sprintf(form, "")+fmt.Sprintf(poll, 600)))
	mux.HandleFunc("/answered", page("Answered", fmt.Sprintf(form, `fetch('/api/send',{method:'POST'}).then(()=>{document.getElementById('s').textContent='Received, checking'})`)))
	mux.HandleFunc("/framed", func(w http.ResponseWriter, r *http.Request) {
		page("Framed", `<iframe src="/answered?`+r.URL.RawQuery+`" width="800" height="700"></iframe>`)(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL, sent, shown
}

// pagesTask drives one task over the pages.
type pagesTask struct {
	*harness
	base  string
	sent  *atomic.Int32
	shown chan int64
	s     *session
	keys  int
}

func newPagesTask(t *testing.T) *pagesTask {
	t.Helper()
	h, _, _, _ := newHarness(t)
	base, sent, shown := pagesServer(t)
	h.call("browser_runner_start", map[string]any{"task_id": "pages", "allowed_origins": []any{base}, "start_url": base + "/start"})
	s, e := h.m.get("pages")
	if e != nil {
		t.Fatal(e)
	}
	return &pagesTask{harness: h, base: base, sent: sent, shown: shown, s: s}
}

func (p *pagesTask) act(args map[string]any) (map[string]any, time.Duration) {
	p.t.Helper()
	return p.timed("browser_runner_act", merge(map[string]any{"session_id": "pages"}, args))
}

func (p *pagesTask) snapshot() map[string]any {
	p.t.Helper()
	return p.call("browser_runner_snapshot", map[string]any{"session_id": "pages"})
}

// click opens a page and clicks one control on it.
func (p *pagesTask) click(from, role, control, effect string) (out map[string]any, took time.Duration) {
	p.t.Helper()
	p.act(map[string]any{"action": "navigate", "url": p.base + from})
	return p.clickHere(role, control, effect)
}

func (p *pagesTask) clickHere(role, control, effect string) (map[string]any, time.Duration) {
	p.t.Helper()
	snap := p.snapshot()
	if snap["session_state"] != StateActive {
		p.t.Fatalf("the page needs the user before the step: %v", snap["blockers"])
	}
	args := map[string]any{"snapshot_id": snap["snapshot_id"], "ref": ref(p.t, snap, role, control), "action": "click", "effect": effect}
	if effect == "submit" {
		p.keys++
		args["idempotency_key"] = p.key()
	}
	return p.act(args)
}

func (p *pagesTask) key() string { return fmt.Sprintf("send-%d", p.keys) }

// leftEarly reports whether the last step returned as soon as the page was
// still, with the look-out going on behind it.
func (p *pagesTask) leftEarly() bool {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return !p.s.late.until.IsZero()
}

// run changes the page as the site or the user would, not the task, or asks it
// something. It returns what the script does, as JSON.
func (p *pagesTask) run(script string) string {
	p.t.Helper()
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	out, e := p.s.evaluateMain(p.ctx, script)
	if e != nil {
		p.t.Fatal(e)
	}
	return string(out)
}

// lastNews is how long ago the page last had something it asked for, changed or
// came back from standing still, by its own clock, and all of its times in words.
// A page can be late by itself: on one of GitHub's Macs an answer took seconds
// longer than the site did, and a page did nothing at all for seconds. It must
// not be mistaken for a step that ends late. A page that polls has something new
// all the time, and no step waits for that.
//
// unchanged is the longest it went without a change. It counts for a page that
// should never be still: when that page stands still, a step may end.
func (p *pagesTask) lastNews() (ago, unchanged time.Duration, times string) {
	p.t.Helper()
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	out, e := p.s.evaluateMain(p.ctx, `(()=>{const now=performance.now(),d=window.diary||{changed:0,gap:0,still:0,until:0},had=[...performance.getEntriesByType('navigation').map(e=>['the page',e.requestStart,e.loadEventEnd||now]),
...performance.getEntriesByType('resource').map(e=>[new URL(e.name).pathname,e.startTime,e.responseEnd])];
const gap=Math.max(d.gap,now-d.changed),last=Math.max(d.changed,d.still>500?d.until:0,...had.filter(h=>h[0]!='/api/poll').map(h=>h[2]));
return {ago:Math.round(now-last),gap:Math.round(gap),times:had.map(h=>h[0]+' '+Math.round(h[1])+' to '+Math.round(h[2])).join(', ')+', last changed '+Math.round(d.changed)+', without a change for '+Math.round(gap)+', did nothing for '+Math.round(d.still)+' until '+Math.round(d.until)+', now '+Math.round(now)}})()`)
	if e != nil {
		p.t.Fatal(e)
	}
	var said struct {
		Ago, Gap int
		Times    string
	}
	if e := json.Unmarshal(out, &said); e != nil {
		p.t.Fatal(e, string(out))
	}
	return time.Duration(said.Ago) * time.Millisecond, time.Duration(said.Gap) * time.Millisecond, said.Times
}

func (p *pagesTask) confirm(evidence string) map[string]any {
	p.t.Helper()
	return p.call("browser_runner_confirm", map[string]any{"session_id": "pages", "idempotency_key": p.key(), "outcome": "confirmed", "evidence": evidence})
}

func effectStatus(out map[string]any) any {
	eff, _ := out["effect"].(map[string]any)
	return eff["status"]
}

// A step goes on as soon as the page has taken it in, not before what it asked
// for has arrived, and never later than the fixed time it used to take.
func TestE2EStepsEndWhenThePageIsStill(t *testing.T) {
	p := newPagesTask(t)
	for _, c := range []struct {
		name, from, role, control, effect, shows string
		early                                    bool
	}{
		{"static page", "/start", "link", "static page", "navigation", "Plain text", true},
		{"single-page view", "/start", "button", "next view", "navigation", "Quick answer", true},
		{"view whose code loads", "/start", "button", "code view", "navigation", "View drawn", true},
		{"slow request", "/start", "link", "slow page", "navigation", "Slow answer", true},
		{"asks 0.6 s after loading", "/start", "link", "soon page", "navigation", "Quick answer", true},
		{"page that polls", "/start", "link", "polling page", "navigation", "Ready", true},
		// Its text changes with every answer, 0.7 s apart.
		{"polls and changes", "/start", "link", "counting page", "navigation", "Ready", false},
		{"page never still", "/start", "link", "restless page", "navigation", "Ready", false},
		{"submit, then a new page", "/form", "button", "send form", "submit", "Reference 1234", true},
		{"submit answered in place", "/answered", "button", "send form", "submit", "Received", true},
	} {
		// A computer that stands still can end one step late. A step that waits
		// for nothing is late each time, so it is done three times before it counts.
		for try, again := 1, true; again; try++ {
			again = false
			out, took := p.click(c.from, c.role, c.control, c.effect)
			early := p.leftEarly()
			since, unchanged, times := p.lastNews()
			text := fmt.Sprint(p.snapshot()["text"])
			t.Logf("%-26s %5d ms, state %v", c.name, took.Milliseconds(), out["session_state"])
			if out["session_state"] != StateActive || !strings.Contains(text, c.shows) {
				t.Errorf("%s: state %v, page %q", c.name, out["session_state"], text)
			}
			if early != c.early {
				// So soon after the page's last answer, the step had to wait for it.
				if c.early && since < newPageQuietFor+lookEvery || !c.early && unchanged >= newPageQuietFor {
					t.Logf("%s: the page itself was late, in ms: %s", c.name, times)
				} else if c.early && try < 3 {
					again = true
					t.Logf("%s: once more, it ended late after %v; the page's times in ms: %s", c.name, took, times)
				} else {
					t.Errorf("%s: left early %v after %v; the page's times in ms: %s", c.name, early, took, times)
				}
			}
			// The most a step waited before: settling, then 3.5 s.
			if limit := settleNav.navWindow + lookFor + 2*time.Second; !raceBuild && took > limit {
				t.Errorf("%s took %v", c.name, took)
			}
			if c.effect == "submit" {
				p.confirm(c.shows)
			}
		}
	}
}

// A page that asks for its data 1.5 s after it has loaded is not waited for: it
// looks finished until then. The first snapshot after the data shows it.
//
// When the data comes is up to the browser, which this Agent does not hold up:
// it took less than a second on a real Mac and more than ten on one of GitHub's.
// Should it ever take a minute, the page's own times say what was late.
func TestE2EDataAskedForMuchLaterIsInALaterSnapshot(t *testing.T) {
	p := newPagesTask(t)
	out, took := p.click("/start", "link", "later page", "navigation")
	t.Logf("%d ms, page %q", took.Milliseconds(), p.snapshot()["text"])
	if out["title"] != "Later" || out["session_state"] != StateActive {
		t.Fatalf("the page did not open: %v", out)
	}
	looks, slowest := 0, time.Duration(0)
	times := func() string {
		var c struct{ Loaded, Asked, Answered, Now int }
		text := p.run(`(()=>{const at=(e,k)=>e?Math.round(e[k]):-1,n=performance.getEntriesByType('navigation')[0],
r=performance.getEntriesByType('resource').find(e=>e.name.endsWith('/api/quick'));
return {loaded:at(n,'loadEventEnd'),asked:at(r,'startTime'),answered:at(r,'responseEnd'),now:Math.round(performance.now())}})()`)
		if e := json.Unmarshal([]byte(text), &c); e != nil {
			t.Fatal(e, text)
		}
		return fmt.Sprintf("the page's times in ms, -1 is never: loaded %d, asked %d (due %d), answered %d, now %d; %d snapshots, the slowest %d ms",
			c.Loaded, c.Asked, c.Loaded+1500, c.Answered, c.Now, looks, slowest.Milliseconds())
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		arrived := p.run("document.getElementById('m').textContent") == `"Quick answer"`
		at := time.Now()
		text := fmt.Sprint(p.snapshot()["text"])
		looks, slowest = looks+1, max(slowest, time.Since(at))
		if strings.Contains(text, "Quick answer") {
			break
		}
		if arrived {
			t.Fatalf("the page had its data and the snapshot after it shows %q; %s", text, times())
		}
		if time.Now().After(deadline) {
			t.Fatalf("the page has had no data for a minute; %s", times())
		}
	}
	t.Log(times())
}

// A check that comes up a second or two after a submit stops the submit itself when the
// page showed no result before it, whatever else the page was doing.
func TestE2ELateCheckStopsTheSubmit(t *testing.T) {
	for _, c := range []struct{ page, check, kind string }{
		{"/mounted", "", "captcha"},
		{"/silent", "puzzle", "captcha"},
		{"/silent", "password", "sign_in"},
		{"/silent", "code", "otp"},
		{"/tracked", "puzzle", "captcha"},
		// Late enough that the page has been still for a moment before it.
		{"/polled", "puzzle&after=2500", "captcha"},
		{"/polled", "password&after=2500", "sign_in"},
		{"/polled", "code&after=2500", "otp"},
		{"/framed", "puzzle&after=2500", "captcha"},
	} {
		t.Run(strings.Trim(c.page+" "+c.check, "/ "), func(t *testing.T) {
			p, out := submitUntilCheckIsInTime(t, c.page+"?check="+c.check, c.kind)
			if out["session_state"] != StateNeedsUser || out["next_action"] != "browser_runner_wait until=user_done" || effectStatus(out) != EffectUnverified {
				t.Fatalf("the check was missed: %v", out)
			}
			if events := p.m.PendingAttention(); len(events) != 1 || events[0].Kind != c.kind {
				t.Fatalf("notice %+v", events)
			}
		})
	}
}

// submitUntilCheckIsInTime submits the form of a page. When the check is missed
// although the page showed it well before the step ended, that is the answer.
// It is done again, three times at most, when the computer was too slow for
// the step to see the check:
//   - the page was late with its check (by seconds, on one of GitHub's Macs);
//   - or the browser stood still so long that, after the step's whole time, no
//     look at the end saw the whole page, and the step handed the look-out on
//     (keepLooking). The check
//     must then reach the person in that time, once and of its kind, or it was
//     missed after all.
//
// A step that saw the whole page and did not know the check is never done again.
func submitUntilCheckIsInTime(t *testing.T, page, kind string) (p *pagesTask, out map[string]any) {
	t.Helper()
	for try := 1; ; try++ {
		p = newPagesTask(t)
		var took time.Duration
		out, took = p.click(page, "button", "send form", "submit")
		ended := time.Now().UnixMilli()
		t.Logf("%d ms, state %v", took.Milliseconds(), out["session_state"])
		if out["session_state"] == StateNeedsUser {
			return p, out
		}
		var seen struct{ Sent, Shown int64 }
		if e := json.Unmarshal([]byte(p.run("({sent:top.sentAt||0,shown:top.shownAt||0})")), &seen); e != nil {
			t.Fatal(e)
		}
		t.Logf("the step ended %d ms after the page saw the submit", ended-seen.Sent)
		if seen.Shown > 0 {
			t.Logf("the page showed its check %d ms after the submit", seen.Shown-seen.Sent)
		}
		// Only a step that used all of its time can have been held up; one that
		// left early took the page's answer for the end of it.
		if until, handedOn := lookOutHandedOn(p); handedOn && took >= lookFor {
			told := waitForNotice(p, until.Add(CallBudget+time.Second))
			if len(told) != 1 || told[0].Kind != kind {
				t.Fatalf("the step handed the look-out on and the person was told %+v, not once of a %s", told, kind)
			}
			t.Logf("the browser stood still past the step: the check reached the person %v after the step", time.Since(time.UnixMilli(ended)).Round(time.Millisecond))
			if try == 3 {
				t.Fatalf("the browser stood still past the step three times in a row")
			}
			continue
		}
		inTime := seen.Shown > 0 && ended-seen.Shown > 2*lookEvery.Milliseconds()
		if inTime || try == 3 {
			return p, out
		}
	}
}

// lookOutHandedOn says whether the last step ended without a whole look at the
// page and left keepLooking to go on, and until when.
func lookOutHandedOn(p *pagesTask) (time.Time, bool) {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.late.until, !p.s.late.until.IsZero()
}

// waitForNotice waits until the person has been told something, or the deadline.
func waitForNotice(p *pagesTask, deadline time.Time) []Attention {
	for {
		if told := p.m.PendingAttention(); len(told) > 0 || time.Now().After(deadline) {
			return told
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Without a check, a submit that shows no result keeps its full wait.
func TestE2ESubmitWithoutAResultWaitsInFull(t *testing.T) {
	p := newPagesTask(t)
	for _, page := range []string{"/silent", "/polled"} {
		out, took := p.click(page, "button", "send form", "submit")
		if p.leftEarly() || took < lookFor || out["session_state"] != StateActive {
			t.Fatalf("%s: returned after %v: %v", page, took, out)
		}
		p.confirm("Send form")
	}
}

// Once a submit was answered, the step returns and the look-out goes on: the
// person is told without another call, and the AI cannot go past the check.
func TestE2ECheckAfterAnAnsweredSubmit(t *testing.T) {
	for _, c := range []struct{ check, kind string }{{"puzzle", "captcha"}, {"password", "sign_in"}, {"code", "otp"}} {
		t.Run(c.check, func(t *testing.T) {
			var p *pagesTask
			var snap map[string]any
			// A computer that stood still in between shows the check once the
			// look-out is over. That proves nothing, so it is done again.
			for try, inTime := 1, false; !inTime && try <= 3; try++ {
				p = newPagesTask(t)
				out, _ := p.click("/answered", "button", "send form", "submit")
				if !p.leftEarly() || out["session_state"] != StateActive {
					t.Fatalf("the answered submit did not return early: %v", out)
				}
				snap = p.snapshot()
				p.run(`show('` + c.check + `')`)
				left := time.Until(p.s.late.until)
				inTime = left > lookEvery
				t.Logf("the check was shown with %v of the look-out left", left)
			}
			for deadline := time.Now().Add(lookFor + time.Second); len(p.m.PendingAttention()) == 0 && time.Now().Before(deadline); {
				time.Sleep(50 * time.Millisecond)
			}
			if events := p.m.PendingAttention(); len(events) != 1 || events[0].Kind != c.kind {
				t.Fatalf("no notice without a call: %+v", events)
			}
			// "It says received": the result is not taken as confirmed.
			told := p.confirm("Received, checking")
			if told["session_state"] != StateNeedsUser || told["needs_user"] == nil || told["effect"] != nil {
				t.Fatalf("the submit was confirmed past the check: %v", told)
			}
			if eff := p.s.cp.effect(p.key()); eff.Status != EffectUnverified {
				t.Fatalf("effect %+v", eff)
			}
			// Told once, the task goes on as it always could.
			other, _ := p.act(map[string]any{"snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "button", "other step"), "action": "click"})
			if other["note"] != nil || !strings.Contains(fmt.Sprint(p.snapshot()["text"]), "Other done") {
				t.Fatalf("a task that was told is blocked: %v", other)
			}
			if len(p.m.PendingAttention()) != 1 {
				t.Fatal("the person was told twice")
			}
		})
	}
}

// A wait for text ends when the check comes up, instead of holding the notice
// back until its own time is over.
func TestE2EWaitForTextEndsAtALateCheck(t *testing.T) {
	p := newPagesTask(t)
	p.click("/answered", "button", "send form", "submit")
	p.run(`setTimeout(()=>show('puzzle'),500)`)
	out, took := p.act(map[string]any{"action": "wait", "text": "Never shown", "timeout_ms": 20000})
	if out["session_state"] != StateNeedsUser || out["matched"] != false || took > 15*time.Second {
		t.Fatalf("after %v: %v", took, out)
	}
	if len(p.m.PendingAttention()) != 1 {
		t.Fatal("no notice")
	}
}

// A check that comes up between two steps, however late, stops the next one:
// nothing is done and no submit is recorded.
func TestE2ECheckBeforeAStep(t *testing.T) {
	for _, check := range []string{"puzzle", "password", "code"} {
		t.Run(check, func(t *testing.T) {
			p := newPagesTask(t)
			p.act(map[string]any{"action": "navigate", "url": p.base + "/answered"})
			snap := p.snapshot()
			sid, name, send := snap["snapshot_id"], ref(t, snap, "textbox", "name"), ref(t, snap, "button", "send form")
			for step, args := range map[string]map[string]any{
				"submit":    {"snapshot_id": sid, "ref": send, "action": "click", "effect": "submit", "idempotency_key": "early-" + check},
				"fill":      {"snapshot_id": sid, "ref": name, "action": "fill", "value": "Ada"},
				"fill_form": {"snapshot_id": sid, "action": "fill_form", "fields": []any{map[string]any{"ref": name, "action": "fill", "value": "Ada"}}},
			} {
				p.run(`show('` + check + `')`)
				sent := p.sent.Load()
				out, _ := p.act(args)
				if out["session_state"] != StateNeedsUser || out["needs_user"] == nil || !strings.Contains(fmt.Sprint(out["note"]), "was not done") || out["effect"] != nil {
					t.Fatalf("%s before a %s was not stopped: %v", check, step, out)
				}
				if p.sent.Load() != sent || p.s.cp.effect("early-"+check) != nil {
					t.Fatalf("a stopped %s was sent or recorded", step)
				}
				if value, e := p.s.evaluateMain(p.ctx, `location.pathname+document.querySelector('[name=name]').value`); e != nil || string(value) != `"/answered"` {
					t.Fatalf("a stopped %s changed the page: %s %v", step, value, e)
				}
				p.run(`document.getElementById('c').innerHTML=''`)
				if done := p.call("browser_runner_wait", map[string]any{"session_id": "pages", "until": "user_done", "timeout_ms": 5000}); done["state"] != "met" {
					t.Fatal(done)
				}
			}
			// After the user has finished, the same submit goes out, once.
			sent := p.sent.Load()
			out, _ := p.act(map[string]any{"snapshot_id": sid, "ref": send, "action": "click", "effect": "submit", "idempotency_key": "early-" + check})
			if effectStatus(out) != EffectUnverified || p.sent.Load() != sent+1 {
				t.Fatalf("the submit did not go out after the check: %v", out)
			}
			p.call("browser_runner_confirm", map[string]any{"session_id": "pages", "idempotency_key": "early-" + check, "outcome": "confirmed", "evidence": "Received, checking"})
		})
	}
}

// A page that asks for a password can be left for another address, unless it
// may still hold up a submit.
func TestE2ELeavingAPageWithACheck(t *testing.T) {
	p := newPagesTask(t)
	leave := map[string]any{"action": "navigate", "url": p.base + "/static"}
	p.act(map[string]any{"action": "navigate", "url": p.base + "/answered"})
	p.run(`show('password')`)
	if out, _ := p.act(leave); out["session_state"] != StateActive || out["title"] != "Static" || len(p.m.PendingAttention()) != 0 {
		t.Fatalf("could not leave the page: %v", out)
	}

	p.click("/answered", "button", "send form", "submit")
	p.s.mu.Lock()
	p.s.late = lateWatch{} // Long after the submit, when nothing looks any more.
	p.s.mu.Unlock()
	p.run(`show('puzzle')`)
	if out, _ := p.act(leave); out["session_state"] != StateNeedsUser || out["title"] != "Answered" || len(p.m.PendingAttention()) != 1 {
		t.Fatalf("left a submit behind: %v", out)
	}
	if eff := p.s.cp.effect(p.key()); eff.Status != EffectUnverified {
		t.Fatalf("effect %+v", eff)
	}
}
