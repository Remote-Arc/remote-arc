package browserrunner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// signInPages are common sign-in pages, and pages that ask for the password
// for something else, in English and Chinese, each with whether a sign-in
// card can fill it. Every page sends
// to /session; a page that fills its form by script posts the same fields.
var signInPages = []struct {
	path, body string
	fills      bool // a card opens and signs in
	account    bool // the card asks for the account too
}{
	{"/plain", `<form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label><button type="submit">Log in</button></form>`, true, true},
	{"/footer-newsletter", `<form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label><button type="submit">Sign in</button></form>
<footer><form method="post" action="/subscribe"><label>Your email <input name="news" type="email"></label><button type="submit">Subscribe</button></form></footer>`, true, true},
	{"/header-login", `<header><button type="button">Log in</button></header><form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label><button type="submit">Log in</button></form>`, true, true},
	{"/show-password", `<form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label><button type="button">Show password</button><button type="submit">Sign in</button></form>`, true, true},
	{"/google-passkey", `<form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input name="password" type="password"></label><button type="submit">Sign in</button>
<button type="button">Sign in with Google</button><button type="button">Sign in with a passkey</button></form>`, true, true},
	{"/button-waits", `<form method="post" action="/session" oninput="const f = this; setTimeout(() => { f.querySelector('[type=submit]').disabled = !(f.email.value && f.password.value) }, 300)">
<label>Email <input name="email" type="email"></label><label>Password <input name="password" type="password"></label><button type="submit" disabled>Sign in</button></form>`, true, true},
	{"/zh-div", `<div><label>邮箱 <input id="u" type="text"></label><label>密码 <input id="p" type="password"></label>
<button type="button" onclick="fetch('/session',{method:'POST',headers:{'content-type':'application/x-www-form-urlencoded'},body:'email='+encodeURIComponent(u.value)+'&password='+encodeURIComponent(p.value)}).then(r=>r.text()).then(t=>{document.open();document.write(t);document.close()})">登录</button></div>`, true, true},
	{"/zh-with-register", `<form method="post" action="/session"><label>邮箱 <input name="email" type="email"></label>
<label>密码 <input name="password" type="password" autocomplete="current-password"></label><button type="submit">登录</button></form>
<form method="post" action="/register"><label>邮箱 <input name="email" type="email"></label><label>设置密码 <input name="password" type="password" autocomplete="new-password"></label>
<label>确认密码 <input name="repeat" type="password" autocomplete="new-password"></label><button type="submit">注册</button></form>`, true, true},
	{"/zh-second-step", `<p>riley@example.test</p><form method="post" action="/session"><input type="hidden" name="email" value="riley@example.test">
<label>密码 <input name="password" type="password"></label><button type="submit">下一步</button></form>`, true, false},
	{"/zh-remember-me", `<form method="post" action="/session"><label>手机号或邮箱 <input name="email" type="text"></label>
<label>密码 <input name="password" type="password"></label><label><input type="checkbox" name="remember"> 记住我</label><button type="submit">立即登录</button></form>`, true, true},
	{"/zh-spaced-button", `<form method="post" action="/session"><label>账号 <input name="email" type="text"></label>
<label>密码 <input name="password" type="password"></label><button type="submit">登 录</button></form>`, true, true},
	// A "Show password" button with no type is a submit button too.
	{"/show-password-untyped", `<form method="post" action="/session"><label>Email <input name="email" type="email"></label>
<label>Password <input id="pw" name="password" type="password"></label><button onclick="event.preventDefault(); pw.type = pw.type === 'password' ? 'text' : 'password'">Show password</button><button type="submit">Sign in</button></form>`, true, true},
	{"/second-step", `<p>riley@example.test</p><form method="post" action="/session"><input type="hidden" name="email" value="riley@example.test">
<h2>Enter your password</h2><label>Password <input name="password" type="password"></label><a href="/forgot">Forgot password?</a><button type="submit">Next</button></form>`, true, false},
	// A sign-in box with a close button, and a Japanese one that says a password was not valid.
	{"/zh-close-button", `<form method="post" action="/session"><button type="button" aria-label="关闭">关闭</button><label>邮箱 <input name="email" type="email"></label>
<label>密码 <input name="password" type="password"></label><button type="submit">登录</button></form>`, true, true},
	{"/ja-invalid-password", `<form method="post" action="/session"><p>パスワードが無効です</p><label>メール <input name="email" type="email"></label>
<label>パスワード <input name="password" type="password"></label><button type="submit">ログイン</button></form>`, true, true},
	// Pages that ask for the password, or a code, for something else.
	{"/delete-account", `<h2>Delete your account</h2><form method="post" action="/session"><label>Password <input name="password" type="password"></label><button type="submit">Delete account</button></form>`, false, false},
	{"/zh-delete-account", `<h2>注销账号</h2><form method="post" action="/session"><label>密码 <input name="password" type="password"></label><button type="submit">确认注销</button></form>`, false, false},
	{"/pay-code", `<form method="post" action="/code"><p>Enter the code we sent you to confirm your payment of $20.</p><label>Code <input name="code" autocomplete="one-time-code"></label><button type="submit">Continue</button></form>`, false, false},
	{"/zh-pay-code", `<form method="post" action="/code"><p>输入短信验证码完成付款</p><label>验证码 <input name="code" autocomplete="one-time-code"></label><button type="submit">验证</button></form>`, false, false},
	{"/turn-off-two-step", `<h2>Turn off two-step verification</h2><form method="post" action="/session"><label>Password <input name="password" type="password"></label><button type="submit">Continue</button></form>`, false, false},
	{"/zh-turn-off-two-step", `<h2>关闭两步验证</h2><form method="post" action="/session"><label>密码 <input name="password" type="password"></label><button type="submit">继续</button></form>`, false, false},
	{"/change-password", `<h2>Change your password</h2><form method="post" action="/session"><label>Current password <input name="password" type="password"></label><button type="submit">Continue</button></form>`, false, false},
	{"/zh-change-password", `<h2>修改密码</h2><form method="post" action="/session"><label>当前密码 <input name="password" type="password"></label><button type="submit">下一步</button></form>`, false, false},
	// Six one-digit boxes: no single code box to fill (not in the first version).
	{"/zh-six-code-boxes", `<form method="post" action="/code"><p>请输入验证码</p>` + strings.Repeat(`<input name="c" maxlength="1" inputmode="numeric" autocomplete="one-time-code">`, 6) + `<button type="submit">验证</button></form>`, false, false},
}

// A browser task on each page: the card opens where it should, asks for the
// account only where the page does, and the site receives what was entered. Each
// page is a test of its own, so a red run names it and the others still run.
func TestE2ESignInCardOnCommonPages(t *testing.T) {
	h, _, _, _ := newHarness(t)
	vaultForTest(t)
	var mu sync.Mutex
	seen := map[string]string{}
	// Each page on its own site, so one sign-in says nothing about the next.
	serve := func(path, body string) string {
		mux := http.NewServeMux()
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><title>Northwind</title></head><body><h1>Sign in</h1>`+body+`</body></html>`)
		})
		mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
			_ = r.ParseForm()
			mu.Lock()
			seen[path] = r.FormValue("email") + ":" + r.FormValue("password")
			mu.Unlock()
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><body><h1>Inbox</h1></body></html>`)
		})
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		return srv.URL
	}
	for i, p := range signInPages {
		t.Run(strings.TrimPrefix(p.path, "/"), func(t *testing.T) {
			h, task := h.one(t), fmt.Sprintf("page-%d", i)
			site := serve(p.path, p.body)
			part := signInPassword
			if strings.Contains(p.path, "code") {
				part = signInCode
			}
			h.call("browser_runner_start", map[string]any{"task_id": task, "allowed_origins": []any{site}, "start_url": site + p.path})
			defer h.call("browser_runner_close", map[string]any{"session_id": task, "force": true, "reason": "test page done"})
			if out := h.call("browser_runner_snapshot", map[string]any{"session_id": task}); out["session_state"] != StateNeedsUser {
				t.Fatalf("the task did not stop for the sign-in: %v", out["session_state"])
			}
			handle := fmt.Sprintf("sec_%024d", i)
			account, e := h.m.PrepareSignIn(h.ctx, handle, task, site, part)
			t.Logf("card=%v account=%v %v", e == nil, account, e)
			if (e == nil) != p.fills {
				t.Fatalf("card opened %v, want %v (%v)", e == nil, p.fills, e)
			}
			if !p.fills {
				return
			}
			if account != p.account {
				t.Errorf("asks for the account %v, want %v", account, p.account)
			}
			value := `{"username":"riley@example.test","password":"right-pass"}`
			if !p.account {
				value = `{"password":"right-pass"}`
			}
			_ = h.m.SignIn(h.ctx, handle, value)
			mu.Lock()
			got := seen[p.path]
			mu.Unlock()
			if got != "riley@example.test:right-pass" || signInResults(h.m)[handle] != SignInDone {
				t.Errorf("site received %q, result %q", got, signInResults(h.m)[handle])
			}
		})
	}
}
