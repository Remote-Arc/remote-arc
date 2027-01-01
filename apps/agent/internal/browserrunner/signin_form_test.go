package browserrunner

import "testing"

func formBox(ref, name, kind string) map[string]any {
	return map[string]any{"ref": ref, "role": "textbox", "name": name, "type": kind}
}
func formSecret(ref, secret string) map[string]any {
	return map[string]any{"ref": ref, "role": "textbox", "type": "password", "sensitive": true, "secret": secret}
}
func formButton(ref, name string) map[string]any {
	return map[string]any{"ref": ref, "role": "button", "name": name}
}

func TestFindSignInFormTakesTheOnlyBoxesAndButton(t *testing.T) {
	page := []any{
		map[string]any{"ref": "e1", "role": "link", "name": "Help"},
		formBox("e2", "Email address", "email"),
		formSecret("e3", "password"),
		formButton("e4", "Sign in"),
		formButton("e5", "Sign in with Google"),
		formButton("e6", "Forgot password?"),
	}
	form, ok := findSignInForm(page, nil, signInText{}, signInPassword)
	if !ok || form != (signInForm{Username: "e2", Secret: "e3", Submit: "e4"}) {
		t.Fatalf("form = %+v, %v", form, ok)
	}
}

func TestFindSignInFormRefusesAGuess(t *testing.T) {
	cases := map[string][]any{
		"two password boxes": {formBox("e1", "Username", "text"), formSecret("e2", "password"), formSecret("e3", "password"), formButton("e4", "Log in")},
		"no password box":    {formBox("e1", "Username", "text"), formButton("e2", "Log in")},
		"two accounts":       {formBox("e1", "Username", "text"), formBox("e2", "Email", "email"), formSecret("e3", "password"), formButton("e4", "Log in")},
		"no account box":     {formBox("e1", "Search", "text"), formBox("e2", "Coupon", "text"), formSecret("e3", "password"), formButton("e4", "Log in")},
		"two buttons":        {formBox("e1", "Username", "text"), formSecret("e2", "password"), formButton("e3", "Log in"), formButton("e4", "Continue")},
		"only another way":   {formBox("e1", "Username", "text"), formSecret("e2", "password"), formButton("e3", "Sign in with Apple")},
		"a disabled box":     {formBox("e1", "Username", "text"), map[string]any{"ref": "e2", "role": "textbox", "sensitive": true, "secret": "password", "disabled": true}, formButton("e3", "Log in")},
	}
	for name, page := range cases {
		if form, ok := findSignInForm(page, nil, signInText{}, signInPassword); ok {
			t.Errorf("%s: filled %+v", name, form)
		}
	}
}

func TestFindSignInFormNeverFillsAPasswordIntoAPlainBox(t *testing.T) {
	// A box whose label says password but that the page does not treat as one.
	page := []any{formBox("e1", "Username", "text"), formBox("e2", "Password", "text"), formButton("e3", "Log in")}
	if form, ok := findSignInForm(page, nil, signInText{}, signInPassword); ok {
		t.Fatalf("filled %+v", form)
	}
}

func TestFindSignInFormForACodeTakesOneCodeBox(t *testing.T) {
	page := []any{formSecret("e1", "code"), formButton("e2", "Verify")}
	form, ok := findSignInForm(page, nil, signInText{}, signInCode)
	if !ok || form != (signInForm{Secret: "e1", Submit: "e2"}) {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	// A password box is not a code box.
	if _, ok := findSignInForm([]any{formSecret("e1", "password"), formButton("e2", "Verify")}, nil, signInText{}, signInCode); ok {
		t.Fatal("a code went into a password box")
	}
	if _, ok := findSignInForm([]any{formSecret("e1", "code"), formSecret("e2", "code"), formButton("e3", "Verify")}, nil, signInText{}, signInCode); ok {
		t.Fatal("a code went into one of two code boxes")
	}
}

func TestSameSignInSiteComparesTheWholeHost(t *testing.T) {
	card := "https://mail.northwind-shop.com"
	for href, want := range map[string]bool{
		"https://mail.northwind-shop.com/login?next=/":    true,
		"https://MAIL.northwind-shop.com/":                true,
		"https://www.northwind-shop.com/login":            false,
		"https://northwind-shop.com/login":                false,
		"http://mail.northwind-shop.com/login":            false,
		"https://mail.northwind-shop.com:8443/login":      false,
		"https://mail.northwind-shop.com.example.net/":    false,
		"https://evil.example/?u=mail.northwind-shop.com": false,
		"not a url": false,
	} {
		if got := sameSignInSite(card, href); got != want {
			t.Errorf("%s: %v, want %v", href, got, want)
		}
	}
}

// Sign-in buttons in the languages of signInWords. A CJK label has no word
// boundary after it; a spaced word must end where its word ends.
func TestSubmitHintReadsEachLanguage(t *testing.T) {
	for label, want := range map[string]bool{
		"Sign in": true, "Log in": true, "Login": true, "Continue": true, "Next →": true,
		"Loginhelp": false, "Nextdoor deals": false, "Help": false,
		"登录": true, "登 录": true, "下一步": true, "验证": true, "立即登录": true, "登錄": true, "确认": true,
		"ログイン": true, "次へ": true, "로그인": true, "다음": true,
		"Anmelden": true, "Weiter": true, "Se connecter": true, "Suivant": true, "Iniciar sesión": true, "Entrar": true,
		"帮助": false, "了解更多": false,
	} {
		if got := sendHint.MatchString(label); got != want {
			t.Errorf("%q: %v, want %v", label, got, want)
		}
	}
	// Words that only send a form do not say it signs in.
	for label, want := range map[string]bool{"Continue": true, "下一步": true, "验证": true, "Confirm": false, "Submit": false, "确认": false, "提交": false, "OK": false, "확인": false} {
		if got := goOnHint.MatchString(label); got != want {
			t.Errorf("go on %q: %v, want %v", label, got, want)
		}
	}
	// A label that also signs up, or signs in another way, is never pressed.
	for _, label := range []string{"登录/注册", "登录或注册", "Sign in with Google", "使用通行密钥登录", "회원가입", "新規登録", "Registrieren", "S'inscrire", "Mot de passe oublié", "Crear cuenta"} {
		if !otherWay.MatchString(label) {
			t.Errorf("%q is not read as another way", label)
		}
	}
	page := []any{formBox("e1", "邮箱", "text"), formSecret("e2", "password"), formButton("e3", "登录/注册")}
	if form, ok := findSignInForm(page, nil, signInText{}, signInPassword); ok {
		t.Fatalf("pressed a sign-up button: %+v", form)
	}
	page = []any{formBox("e1", "邮箱", "text"), formSecret("e2", "password"), formButton("e3", "登录")}
	if form, ok := findSignInForm(page, nil, signInText{}, signInPassword); !ok || form.Submit != "e3" || form.Username != "e1" {
		t.Fatalf("a Chinese sign-in: %+v, %v", form, ok)
	}
}

func formSubmit(ref, name string, disabled bool) map[string]any {
	b := map[string]any{"ref": ref, "role": "button", "name": name, "type": "submit"}
	if disabled {
		b["disabled"] = true
	}
	return b
}

// Only the password box's own form counts: a newsletter box in the footer
// and a "Log in" button in the header leave the page clear.
func TestFindSignInFormLooksInThePasswordsForm(t *testing.T) {
	page := []any{
		formButton("e1", "Log in"),
		formBox("e2", "Email", "email"), formSecret("e3", "password"), formButton("e4", "Show password"), formSubmit("e5", "Sign in", false),
		formBox("e6", "Your email", "email"), formButton("e7", "Subscribe"),
	}
	groups := map[string]int{"e2": 0, "e3": 0, "e4": 0, "e5": 0, "e6": 1, "e7": 1}
	form, ok := findSignInForm(page, groups, signInText{}, signInPassword)
	if !ok || form != (signInForm{Username: "e2", Secret: "e3", Submit: "e5"}) {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	// The same page judged as a whole has two account boxes and two buttons.
	if _, ok := findSignInForm(page, nil, signInText{}, signInPassword); ok {
		t.Fatal("the whole page was not judged as a whole")
	}
	// Beside an account box, a form's own submit button counts whatever its
	// label; beside one that says it signs in, that one is pressed.
	page = []any{formBox("e1", "Email", "email"), formSecret("e2", "password"), formSubmit("e3", "Go", false)}
	if form, ok := findSignInForm(page, map[string]int{"e1": 0, "e2": 0, "e3": 0}, signInText{}, signInPassword); !ok || form.Submit != "e3" {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	page = append(page, formSubmit("e4", "Sign in", false))
	if form, ok := findSignInForm(page, map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 0}, signInText{}, signInPassword); !ok || form.Submit != "e4" {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	// Two submit buttons that both say so: no guess.
	page = append(page, formSubmit("e5", "Log in", false))
	if _, ok := findSignInForm(page, map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 0, "e5": 0}, signInText{}, signInPassword); ok {
		t.Fatal("pressed one of two sign-in buttons")
	}
	// Still two account boxes in the same form: no guess.
	page = []any{formBox("e1", "Email", "email"), formBox("e2", "Username", "text"), formSecret("e3", "password"), formSubmit("e4", "Sign in", false)}
	if _, ok := findSignInForm(page, map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 0}, signInText{}, signInPassword); ok {
		t.Fatal("chose one of two account boxes")
	}
}

// Sign in and register side by side: the sign-in form is the one filled.
// A password box outside any form beside them leaves it a guess.
func TestFindSignInFormBesideARegisterForm(t *testing.T) {
	page := []any{
		formBox("e1", "邮箱", "email"), formSecret("e2", "password"), formSubmit("e3", "登录", false),
		formBox("e4", "邮箱", "email"), formSecret("e5", "password"), formSecret("e6", "password"), formSubmit("e7", "注册", false),
	}
	groups := map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 1, "e5": 1, "e6": 1, "e7": 1}
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form != (signInForm{Username: "e1", Secret: "e2", Submit: "e3"}) {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	page = append(page, formSecret("e8", "password"))
	if _, ok := findSignInForm(page, groups, signInText{}, signInPassword); ok {
		t.Fatal("filled beside a loose password box")
	}
}

// The second step of a two-step sign-in asks only for the password.
func TestFindSignInFormWithoutAnAccountBox(t *testing.T) {
	page := []any{formSecret("e1", "password"), formSubmit("e2", "下一步", false)}
	form, ok := findSignInForm(page, map[string]int{"e1": 0, "e2": 0}, signInText{}, signInPassword)
	if !ok || form != (signInForm{Secret: "e1", Submit: "e2"}) {
		t.Fatalf("form = %+v, %v", form, ok)
	}
}

// A sign-in button that turns on once the boxes are filled is still the
// one, even beside another button that says so but sends no form; of two
// that send it, the enabled one.
func TestFindSignInFormTakesAButtonThatWaits(t *testing.T) {
	groups := map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 0}
	page := []any{formBox("e1", "Email", "email"), formSecret("e2", "password"), formSubmit("e3", "Sign in", true)}
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form.Submit != "e3" {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	page = append(page, formButton("e4", "Continue"))
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form.Submit != "e3" {
		t.Fatalf("form = %+v, %v", form, ok)
	}
	page[3] = formSubmit("e4", "Continue", false)
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form.Submit != "e4" {
		t.Fatalf("form = %+v, %v", form, ok)
	}
}

// Pages that ask for the password again for something else than signing in
// are not sign-ins, in English and Chinese; a second sign-in step still is.
func TestPagesThatAreNotSignIns(t *testing.T) {
	inForm := map[string]int{"e1": 0, "e2": 0, "e3": 0}
	for name, c := range map[string]struct {
		page []any
		text signInText
		part string
	}{
		"delete account":       {[]any{formSecret("e1", "password"), formSubmit("e2", "Delete account", false)}, signInText{headings: "Delete your account"}, signInPassword},
		"删除账号":                 {[]any{formSecret("e1", "password"), formSubmit("e2", "确认", false)}, signInText{headings: "注销账号"}, signInPassword},
		"pay with a code":      {[]any{formSecret("e1", "code"), formSubmit("e2", "Continue", false)}, signInText{forms: map[int]string{0: "Confirm your payment of $20"}}, signInCode},
		"付款验证码":                {[]any{formSecret("e1", "code"), formSubmit("e2", "验证", false)}, signInText{forms: map[int]string{0: "输入验证码完成付款"}}, signInCode},
		"turn off 2-step":      {[]any{formSecret("e1", "password"), formSubmit("e2", "Turn off", false)}, signInText{headings: "Two-step verification"}, signInPassword},
		"关闭两步验证":               {[]any{formSecret("e1", "password"), formSubmit("e2", "继续", false)}, signInText{forms: map[int]string{0: "输入密码以关闭两步验证"}}, signInPassword},
		"change password":      {[]any{formSecret("e1", "password"), formSubmit("e2", "Continue", false)}, signInText{headings: "Change your password"}, signInPassword},
		"关闭两步验证 by its button": {[]any{formSecret("e1", "password"), formSubmit("e2", "关闭二次验证", false)}, signInText{}, signInPassword},
		"無効化":                  {[]any{formSecret("e1", "password"), formSubmit("e2", "次へ", false)}, signInText{headings: "二段階認証を無効化"}, signInPassword},
		"修改密码":                 {[]any{formSecret("e1", "password"), formSubmit("e2", "下一步", false)}, signInText{headings: "修改密码"}, signInPassword},
		// A password alone, sent by a button that only confirms: unclear.
		"confirm alone":   {[]any{formSecret("e1", "password"), formSubmit("e2", "Confirm", false)}, signInText{}, signInPassword},
		"确认 alone":        {[]any{formSecret("e1", "password"), formSubmit("e2", "确认", false)}, signInText{}, signInPassword},
		"a code, submit":  {[]any{formSecret("e1", "code"), formSubmit("e2", "Submit", false)}, signInText{}, signInCode},
		"no label at all": {[]any{formSecret("e1", "password"), formSubmit("e2", "", false)}, signInText{}, signInPassword},
	} {
		if form, ok := findSignInForm(c.page, inForm, c.text, c.part); ok {
			t.Errorf("%s: read as a sign-in: %+v", name, form)
		}
	}
	second := []any{formSecret("e1", "password"), formSubmit("e2", "Sign in", false)}
	if form, ok := findSignInForm(second, inForm, signInText{headings: "Welcome back", forms: map[int]string{0: "Enter your password  Forgot password?"}}, signInPassword); !ok || form.Submit != "e2" || form.Username != "" {
		t.Fatalf("a second sign-in step: %+v, %v", form, ok)
	}
	// A close button and a "not valid" message are no reason to refuse.
	closing := []any{formButton("e0", "关闭"), formBox("e1", "邮箱", "email"), formSecret("e2", "password"), formSubmit("e3", "登录", false)}
	if form, ok := findSignInForm(closing, map[string]int{"e0": 0, "e1": 0, "e2": 0, "e3": 0}, signInText{}, signInPassword); !ok || form.Submit != "e3" {
		t.Fatalf("a sign-in box with a close button: %+v, %v", form, ok)
	}
	ja := []any{formBox("e1", "メール", "email"), formSecret("e2", "password"), formSubmit("e3", "ログイン", false)}
	if _, ok := findSignInForm(ja, map[string]int{"e1": 0, "e2": 0, "e3": 0}, signInText{forms: map[int]string{0: "パスワードが無効です"}}, signInPassword); !ok {
		t.Fatal("a Japanese wrong-password line was read as another purpose")
	}
	zh := []any{formSecret("e1", "password"), formSubmit("e2", "下一步", false)}
	if _, ok := findSignInForm(zh, inForm, signInText{headings: "登录", forms: map[int]string{0: "请输入密码 忘记密码"}}, signInPassword); !ok {
		t.Fatal("a Chinese second sign-in step was refused")
	}
	// Beside an account box, a form's one button that deletes the account is
	// not pressed, though the form's own button would otherwise count.
	deleting := []any{formBox("e1", "Email", "email"), formSecret("e2", "password"), formSubmit("e3", "Delete account", false)}
	if form, ok := findSignInForm(deleting, map[string]int{"e1": 0, "e2": 0, "e3": 0}, signInText{}, signInPassword); ok {
		t.Fatalf("pressed a delete button: %+v", form)
	}
	// Beside an account box, the form's own submit button still counts.
	withAccount := []any{formBox("e1", "Email", "email"), formSecret("e2", "password"), formSubmit("e3", "Go", false)}
	if form, ok := findSignInForm(withAccount, map[string]int{"e1": 0, "e2": 0, "e3": 0}, signInText{}, signInPassword); !ok || form.Submit != "e3" {
		t.Fatalf("an account form's own button: %+v, %v", form, ok)
	}
}

// A button with no type in a form is a submit button too ("Show password"):
// the one whose label signs in is pressed.
func TestTheButtonThatSaysSoIsPressed(t *testing.T) {
	page := []any{formBox("e1", "Email", "email"), formSecret("e2", "password"), formSubmit("e3", "Show password", false), formSubmit("e4", "Sign in", false)}
	groups := map[string]int{"e1": 0, "e2": 0, "e3": 0, "e4": 0}
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form.Submit != "e4" {
		t.Fatalf("%+v, %v", form, ok)
	}
	// A label that says so, but not a submit button, still comes before a
	// submit button that says something else.
	page[3] = formButton("e4", "Sign in")
	if form, ok := findSignInForm(page, groups, signInText{}, signInPassword); !ok || form.Submit != "e4" {
		t.Fatalf("%+v, %v", form, ok)
	}
}

// Who a site belongs to, by the public suffix list.
func TestSiteOwner(t *testing.T) {
	for origin, want := range map[string]string{
		"https://mail.northwind-shop.com":  "northwind-shop.com",
		"https://northwind-shop.com":       "northwind-shop.com",
		"https://www.example.co.uk":        "example.co.uk",
		"https://shop.example.com.cn:8443": "example.com.cn",
		"https://someone.github.io":        "someone.github.io",
		"http://127.0.0.1:8080":            "",
		"http://localhost:3000":            "",
		"https://co.uk":                    "",
		"not a url":                        "",
	} {
		if got := SiteOwner(origin); got != want {
			t.Errorf("%s: %q, want %q", origin, got, want)
		}
	}
}
