package browserrunner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// passwordPages serves sign-in pages whose password boxes do not say so in
// English, and boxes that must stay readable. frame is the address of a page
// on another site, shown in an iframe.
func passwordPages(frame *string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/looks":
			fmt.Fprint(w, `<h1>登录</h1>
<input type=text name=mm placeholder="请输入密码" value="secret-cn">
<label for=p2>密码</label><input id=p2 type=text name=p2 value="secret-label">
<input type=text name=pw value="secret-pw">
<input type=text name=user_pass value="secret-part">
<input type=text placeholder="パスワード" value="secret-ja">
<input type=text aria-label="비밀번호" value="secret-ko">
<label>Contraseña <input type=text name=c value="secret-es"></label>
<label>Mot de passe <input type=text name=f value="secret-fr"></label>
<label>Пароль <input type=text name=r value="secret-ru"></label>`)
		case "/remembered":
			fmt.Fprint(w, `<h1>Sign in</h1>
<input type=password id=early name=field1 value="secret-early">
<script>document.getElementById("early").type = "text"</script>
<input type=password id=later name=field2>
<button onclick="var b=document.getElementById('later'); b.type='text'; b.value='secret-typed'">Show</button>
<div id=slot></div>
<script>
var made = document.createElement("input");
made.type = "password";
made.name = "field3";
document.getElementById("slot").appendChild(made);
made.type = "text";
made.value = "secret-made";
</script>
<a href="/remembered?again=1">Again</a>`)
			if *frame != "" {
				fmt.Fprintf(w, `<iframe src="%s/framed" width=400 height=200></iframe>`, *frame)
			}
		case "/framed":
			fmt.Fprint(w, `<input type=password id=inner name=field4 value="secret-frame">
<script>document.getElementById("inner").type = "text"</script>`)
		case "/plain":
			fmt.Fprint(w, `<h1>Flights</h1>
<input type=search name=q placeholder="搜索" value="visible-search">
<label>Boarding pass number <input type=text name=booking value="visible-boarding"></label>
<input type=text name=email_check placeholder="验证邮箱" value="visible-check">
<label>Passenger <input type=text name=passenger value="visible-passenger"></label>`)
		default:
			http.NotFound(w, r)
		}
	})
}

func passwordHarness(t *testing.T) (*harness, string, string) {
	t.Helper()
	if _, e := FindBrowser(); e != nil {
		t.Skip("no Chromium-family browser on this machine: " + e.Error())
	}
	home := t.TempDir()
	t.Cleanup(func() { letGo(home) })
	t.Setenv("REMOTEARC_HOME", home)
	var frame string
	site := httptest.NewServer(passwordPages(&frame))
	t.Cleanup(site.Close)
	// The same pages on another site (localhost, not 127.0.0.1), so the
	// iframe runs in its own process.
	other := httptest.NewServer(passwordPages(new(string)))
	t.Cleanup(other.Close)
	frame = strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	m := New()
	m.userPresent = func() bool { return true }
	t.Cleanup(m.Close)
	return &harness{t: t, m: m, ctx: ctx, policy: protocol.Policy{}}, site.URL, frame
}

// box finds the element of a snapshot with this name, or fails.
func box(t *testing.T, snap map[string]any, name string) map[string]any {
	t.Helper()
	all, _ := snap["elements"].([]any)
	if frames, ok := snap["frame_elements"].([]any); ok {
		all = append(all, frames...)
	}
	for _, raw := range all {
		if el := raw.(map[string]any); el["name"] == name {
			return el
		}
	}
	t.Fatalf("no box %q in %v", name, all)
	return nil
}

func hidden(t *testing.T, snap map[string]any, name, kind string) {
	t.Helper()
	el := box(t, snap, name)
	if el["value"] != "[redacted]" || el["sensitive"] != true || el["secret"] != kind {
		t.Fatalf("%s: want its value hidden as %s, got %v", name, kind, el)
	}
}

func TestE2EBoxesThatLookLikePasswordsKeepTheirValues(t *testing.T) {
	h, site, _ := passwordHarness(t)
	h.call("browser_runner_start", map[string]any{"task_id": "looks", "allowed_origins": []any{site}, "start_url": site + "/looks"})
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "looks"})
	for _, name := range []string{"请输入密码", "密码", "pw", "user_pass", "パスワード", "비밀번호", "Contraseña", "Mot de passe", "Пароль"} {
		hidden(t, snap, name, "likely_password")
	}
	if s := fmt.Sprint(snap); strings.Contains(s, "secret-") {
		t.Fatalf("a value reached the snapshot: %s", s)
	}

	// Such a box may be a password hint or a pass number, so it can still be
	// filled; the result and the next snapshot do not show what went in.
	out := h.call("browser_runner_act", map[string]any{"session_id": "looks", "snapshot_id": snap["snapshot_id"], "ref": box(t, snap, "pw")["ref"], "action": "fill", "value": "filled-value", "snapshot": true})
	if s := fmt.Sprint(out); strings.Contains(s, "filled-value") || strings.Contains(s, "secret-") {
		t.Fatalf("fill result shows a value: %s", s)
	}
	if out["value_length"] != float64(len("filled-value")) {
		t.Fatalf("fill did not go in: %v", out)
	}
	hidden(t, out["snapshot"].(map[string]any), "pw", "likely_password")
}

func TestE2EPasswordBoxesStayPasswordsWhenShownAsText(t *testing.T) {
	h, site, frame := passwordHarness(t)
	h.call("browser_runner_start", map[string]any{"task_id": "shown", "allowed_origins": []any{site, frame}, "start_url": site + "/remembered"})
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "shown"})
	// Turned into a text box before the first snapshot, and made by a script
	// that changed it in the same moment.
	hidden(t, snap, "field1", "password")
	hidden(t, snap, "field3", "password")
	// In an iframe on another site.
	hidden(t, snap, "field4", "password")
	if s := fmt.Sprint(snap); strings.Contains(s, "secret-") {
		t.Fatalf("a value reached the snapshot: %s", s)
	}
	if !strings.Contains(fmt.Sprint(snap["frames"]), "localhost") {
		t.Fatalf("the iframe was not read: %v", snap["frames"])
	}

	// The person shows the password and types it.
	h.call("browser_runner_act", map[string]any{"session_id": "shown", "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "button", "show"), "action": "click"})
	snap = h.call("browser_runner_snapshot", map[string]any{"session_id": "shown"})
	hidden(t, snap, "field2", "password")
	if s := fmt.Sprint(snap); strings.Contains(s, "secret-") {
		t.Fatalf("a value reached the snapshot: %s", s)
	}
	// It is still a password box, so this is the person's sign-in: the AI's
	// step is not done.
	held := h.call("browser_runner_act", map[string]any{"session_id": "shown", "snapshot_id": snap["snapshot_id"], "ref": box(t, snap, "field2")["ref"], "action": "fill", "value": "x"})
	if held["needs_user"] == nil || held["value_length"] != nil {
		t.Fatalf("the AI typed into a password box: %v", held)
	}

	// And on the next page.
	h.call("browser_runner_act", map[string]any{"session_id": "shown", "snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "link", "again"), "action": "click", "effect": "navigation"})
	snap = h.call("browser_runner_snapshot", map[string]any{"session_id": "shown"})
	hidden(t, snap, "field1", "password")
	if s := fmt.Sprint(snap); strings.Contains(s, "secret-") {
		t.Fatalf("a value reached the snapshot after leaving the page: %s", s)
	}
}

func TestE2EOrdinaryBoxesStayReadable(t *testing.T) {
	h, site, _ := passwordHarness(t)
	h.call("browser_runner_start", map[string]any{"task_id": "plain", "allowed_origins": []any{site}, "start_url": site + "/plain"})
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "plain"})
	for name, value := range map[string]string{"搜索": "visible-search", "Boarding pass number": "visible-boarding", "验证邮箱": "visible-check", "Passenger": "visible-passenger"} {
		if el := box(t, snap, name); el["value"] != value || el["sensitive"] != nil {
			t.Fatalf("%s: want %q shown, got %v", name, value, el)
		}
	}
}
