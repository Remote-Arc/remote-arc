package browserrunner

import (
	"net"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// signInForm is where a value the user entered on a sign-in card goes: the
// refs, in the latest snapshot, of the username box (empty on a page that
// asks only for the password, the second step of a two-step sign-in), the
// password box (or the one code box) and the site's own sign-in button.
type signInForm struct {
	Username string
	Secret   string
	Submit   string
}

// What a sign-in card can fill: an account and password, or one code.
const (
	signInPassword = "password"
	signInCode     = "code"
)

// Words a sign-in page uses, by language. A word in a script that puts
// spaces between words must end there ("Log in", not "Login help" or
// "Loginhilfe"); a CJK word has no such boundary, so it only has to start
// the label. A button says it signs in or goes on (go), or only that it
// sends the form (send): send is enough only beside an account box. Words
// in notSignIn mark a page that asks for the password for something else
// than signing in (deleting the account, paying, turning off a second step,
// a new password); these pages are not sign-ins.
var signInWords = []struct {
	lang                           string
	goOn, send, account, notSignIn []string
}{
	{"en", []string{`sign[ -]?in`, `log[ -]?in`, `log on`, `continue`, `next`, `verify`},
		[]string{`submit`, `confirm`, `ok`},
		[]string{`user`, `e-?mail`, `login`, `account`, `phone`, `mobile`},
		[]string{`delete`, `deactivat\pL*`, `close (?:your |my |the )?account`, `pay`, `payment`, `purchase`, `checkout`, `transfer`, `disable`, `turn off`, `change (?:your |the )?password`, `new password`}},
	{"de", []string{`anmelden`, `einloggen`, `weiter`}, []string{`bestätigen`, `absenden`},
		[]string{`benutzer`, `konto`},
		[]string{`löschen`, `kündigen`, `bezahlen`, `zahlung`, `überweis\pL*`, `deaktivier\pL*`, `passwort ändern`}},
	{"fr", []string{`se connecter`, `connexion`, `continuer`, `suivant`}, []string{`valider`, `confirmer`, `envoyer`},
		[]string{`identifiant`, `courriel`, `utilisateur`},
		[]string{`supprimer`, `payer`, `paiement`, `virement`, `désactiver`, `fermer (?:le |votre )?compte`, `changer (?:le |votre )?mot de passe`}},
	{"es", []string{`iniciar sesión`, `entrar`, `acceder`, `continuar`, `siguiente`}, []string{`confirmar`, `enviar`},
		[]string{`usuario`, `correo`, `cuenta`},
		[]string{`eliminar`, `borrar`, `pagar`, `pago`, `transferir`, `transferencia`, `desactivar`, `cerrar (?:la |tu )?cuenta`, `cambiar (?:la |tu )?contraseña`}},
	{"zh", []string{`立即登\s*录`, `登\s*录`, `登\s*入`, `登\s*錄`, `下一步`, `继续`, `繼續`, `验证`, `驗證`}, []string{`提交`, `確認`, `确认`, `确定`, `確定`},
		[]string{`账号`, `帳號`, `账户`, `邮箱`, `郵箱`, `用户名`, `用戶名`, `手机`, `手機`},
		[]string{`删除`, `刪除`, `注销`, `註銷`, `付款`, `支付`, `转账`, `轉帳`, `停用`, `关闭(?:账号|账户|两步|二次|验证)`, `關閉(?:帳號|帳戶|兩步|二次|驗證)`, `修改密码`, `更改密码`, `修改密碼`, `更改密碼`, `新密码`, `新密碼`}},
	{"ja", []string{`ログイン`, `サインイン`, `次へ`, `続行`}, []string{`確認`, `送信`},
		[]string{`メール`, `ユーザー`, `アカウント`, `電話`},
		[]string{`削除`, `退会`, `支払`, `送金`, `無効に`, `無効化`, `解約`, `パスワード(?:の)?変更`, `新しいパスワード`}},
	{"ko", []string{`로그인`, `다음`, `계속`}, []string{`확인`, `제출`},
		[]string{`아이디`, `이메일`, `사용자`, `계정`, `전화`},
		[]string{`삭제`, `탈퇴`, `결제`, `송금`, `비활성`, `해지`, `비밀번호 변경`, `새 비밀번호`}},
}

// cjk reports whether a word is written without spaces between words.
func cjk(word string) bool {
	for _, r := range word {
		if r >= 0x3000 {
			return true
		}
	}
	return false
}

// Where a word may be in a label: a button's words start it, a box's or a
// page's words may be anywhere.
const (
	wordStarts = iota
	wordAnywhere
)

// signInPattern joins one column of signInWords. A spaced word always ends
// at a word's end; at wordAnywhere it also starts at one.
func signInPattern(where int, words func(l signInLanguage) []string) *regexp.Regexp {
	spaced, unspaced := []string{}, []string{}
	for _, l := range signInWords {
		for _, w := range words(l) {
			if cjk(w) {
				unspaced = append(unspaced, w)
			} else {
				spaced = append(spaced, w)
			}
		}
	}
	lead, end := `^\s*`, `(?:$|[^\pL\pN])`
	if where == wordAnywhere {
		lead = `(?:^|[^\pL\pN])`
	}
	return regexp.MustCompile(`(?i)(?:` + lead + `(?:` + strings.Join(spaced, "|") + `)` + end + `|(?:` + strings.Join(unspaced, "|") + `))`)
}

type signInLanguage = struct {
	lang                           string
	goOn, send, account, notSignIn []string
}

var (
	goOnHint = signInPattern(wordStarts, func(l signInLanguage) []string { return l.goOn })
	sendHint = signInPattern(wordStarts, func(l signInLanguage) []string { return append(append([]string{}, l.goOn...), l.send...) })
	// A box's words may be anywhere in its label ("Username", "Your email"),
	// so they need no boundary at either end.
	usernameHint = regexp.MustCompile(`(?i)` + strings.Join(func() []string {
		out := []string{}
		for _, l := range signInWords {
			out = append(out, l.account...)
		}
		return out
	}(), "|"))
	notSignInHint = signInPattern(wordAnywhere, func(l signInLanguage) []string { return l.notSignIn })
	// A button that signs in some other way, or does something else, is
	// never the one pressed, even when its label also says "sign in".
	otherWay = regexp.MustCompile(`(?i)(google|apple|microsoft|facebook|github|twitter|linkedin|wechat|微信|passkey|security key|sso|single sign|sign ?up|regist|create|forgot|reset|inscri|vergessen|oubli|olvid|crear|注册|註冊|忘记|忘記|通行密钥|新規|登録|パスキー|忘れ|회원가입|가입|찾기|패스키)`)
)

// signInText is what a page says around its boxes: each form's own titles,
// labels and words (by its place among the page's forms), and the page's
// headings.
type signInText struct {
	forms    map[int]string
	headings string
}

// notSignIn reports whether the words around a form say it is for something
// else than signing in.
func (t signInText) notSignIn(group int) bool {
	return notSignInHint.MatchString(t.headings) || group >= 0 && notSignInHint.MatchString(t.forms[group])
}

// formElement is one snapshot element, read once.
type formElement struct {
	ref, role, name, kind, secret string
	sensitive, disabled           bool
	group                         int // the page's form it is in, or -1
}

func readFormElement(raw any, groups map[string]int) (formElement, bool) {
	el, ok := raw.(map[string]any)
	if !ok {
		return formElement{}, false
	}
	var f formElement
	f.ref, _ = el["ref"].(string)
	f.role, _ = el["role"].(string)
	f.name, _ = el["name"].(string)
	f.kind, _ = el["type"].(string)
	f.secret, _ = el["secret"].(string)
	f.sensitive = el["sensitive"] == true
	f.disabled = el["disabled"] == true
	f.group = -1
	if g, ok := groups[f.ref]; ok {
		f.group = g
	}
	return f, f.ref != ""
}

// findSignInForm picks the boxes and the button from a snapshot's elements;
// groups says which of the page's forms each ref is in. When the secret box
// is in a form, only that form's boxes and buttons count, so a newsletter
// box in the footer or a "Log in" link in the header leaves it clear; a
// secret box outside any form is judged against the whole page. Either way
// it returns ok only when each is the only one of its kind there, so a value
// is never typed into a guess and nothing else is pressed. A page with
// several secret boxes, each in a form (sign in and register side by side),
// is filled only when exactly one of those forms is a sign-in form.
func findSignInForm(elements []any, groups map[string]int, text signInText, part string) (signInForm, bool) {
	want := "password"
	if part == signInCode {
		want = "code"
	}
	all, secrets := []formElement{}, []formElement{}
	perGroup := map[int]int{}
	for _, raw := range elements {
		f, ok := readFormElement(raw, groups)
		if !ok {
			continue
		}
		all = append(all, f)
		if f.sensitive && !f.disabled && f.secret == want {
			secrets = append(secrets, f)
			perGroup[f.group]++
		}
	}
	if len(secrets) == 1 {
		return signInFormAround(all, secrets[0], text, part)
	}
	if len(secrets) == 0 || perGroup[-1] > 0 {
		return signInForm{}, false
	}
	found := []signInForm{}
	for _, secret := range secrets {
		if perGroup[secret.group] != 1 {
			continue
		}
		if form, ok := signInFormAround(all, secret, text, part); ok {
			found = append(found, form)
		}
	}
	if len(found) != 1 {
		return signInForm{}, false
	}
	return found[0], true
}

// signInFormAround finds the account box and the button that go with one
// secret box: in its form, or on the whole page when it is in none. A page
// whose words say it is for something else is no sign-in, nor one with a
// button for something else beside the form's own.
func signInFormAround(all []formElement, secret formElement, text signInText, part string) (signInForm, bool) {
	var form signInForm
	group := secret.group
	if text.notSignIn(group) {
		return form, false
	}
	users, plain, buttons := []string{}, []string{}, []formElement{}
	for _, f := range all {
		if f.group != group {
			continue
		}
		switch {
		case f.sensitive:
			// Another password box beside this one (a new password and its
			// repeat): not a sign-in.
			if f.ref != secret.ref && f.secret == secret.secret {
				return form, false
			}
		case f.role == "textbox" && (f.kind == "" || f.kind == "text" || f.kind == "email" || f.kind == "tel"):
			if f.disabled {
				continue
			}
			plain = append(plain, f.ref)
			if f.kind == "email" || usernameHint.MatchString(f.name) {
				users = append(users, f.ref)
			}
		case f.role == "button" || f.kind == "submit":
			if notSignInHint.MatchString(f.name) {
				return form, false
			}
			if !otherWay.MatchString(f.name) {
				buttons = append(buttons, f)
			}
		}
	}
	// A page with one plain box beside the password box: that box is the account.
	if part == signInPassword && len(users) == 0 && len(plain) == 1 {
		users = plain
	}
	switch {
	case part == signInCode:
	case len(users) == 1:
		form.Username = users[0]
	case len(plain) > 0:
		// Boxes, none of them clearly the account, or several that are.
		return form, false
	}
	// Beside an account box, a button that only sends the form will do, and
	// so will the form's one submit button; a password alone or a code needs
	// a button that says it signs in or goes on.
	label := goOnHint
	if form.Username != "" {
		label = sendHint
	}
	submit, ok := pickSubmit(buttons, label, form.Username != "" && group >= 0)
	if !ok {
		return form, false
	}
	form.Secret, form.Submit = secret.ref, submit
	// No box beside the password at all: the site already has the account.
	return form, true
}

// pickSubmit chooses the one button that sends the form. Its label comes
// first: a type=submit button that says so, then any button that says so;
// only then, when anyLabel allows, the form's one type=submit button
// whatever it says. At each step an enabled button comes before one that
// waits for the boxes to be filled (pressed once it turns on). Two of the
// same kind: none.
func pickSubmit(buttons []formElement, label *regexp.Regexp, anyLabel bool) (string, bool) {
	says := func(f formElement) bool { return label.MatchString(f.name) }
	submit := func(f formElement) bool { return f.kind == "submit" }
	steps := []func(formElement) bool{
		func(f formElement) bool { return says(f) && submit(f) && !f.disabled },
		func(f formElement) bool { return says(f) && submit(f) },
		func(f formElement) bool { return says(f) && !f.disabled },
		says,
	}
	if anyLabel {
		steps = append(steps,
			func(f formElement) bool { return submit(f) && !f.disabled },
			submit,
		)
	}
	for _, keep := range steps {
		found := []string{}
		for _, b := range buttons {
			if keep(b) {
				found = append(found, b.ref)
			}
		}
		if len(found) == 1 {
			return found[0], true
		}
		if len(found) > 1 {
			return "", false
		}
	}
	return "", false
}

// sameSignInSite reports whether the page is still the site the card was
// opened for: the whole host, scheme and port, not only the registrable
// domain, so a card for mail.example.com never fills www.example.com.
func sameSignInSite(cardOrigin, href string) bool {
	origin := originOf(href)
	return origin != "" && strings.EqualFold(origin, cardOrigin)
}

// SiteOwner is the registrable domain of a card's site ("northwind-shop.com"
// for https://mail.northwind-shop.com), by the public suffix list, so a card
// can show who the site belongs to. Empty for an address or a name the list
// cannot place.
func SiteOwner(origin string) string {
	u, e := url.Parse(origin)
	if e != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || net.ParseIP(host) != nil {
		return ""
	}
	owner, e := publicsuffix.EffectiveTLDPlusOne(host)
	if e != nil {
		return ""
	}
	return owner
}

// secretBoxes reports whether a snapshot shows any password box and any code
// box at all, whether or not they make a form a card can fill.
func secretBoxes(elements []any) (password, code bool) {
	for _, raw := range elements {
		f, ok := readFormElement(raw, nil)
		if ok && f.sensitive {
			password = password || f.secret == "password"
			code = code || f.secret == "code"
		}
	}
	return password, code
}
