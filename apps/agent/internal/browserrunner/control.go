package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// control is what the page helper says about the element a click or key is
// meant for, just before it is sent.
type control struct {
	RequiresSubmit bool            `json:"requires_submit"`
	MayNavigate    bool            `json:"may_navigate"`
	ViewOnly       bool            `json:"view_only"`
	Kind           string          `json:"kind"`
	Target         json.RawMessage `json:"target"`
	// Address is where a link goes, or "" for one that acts on this page.
	Address string `json:"address"`
	label   string
}

// asRead is what an element said, and where it went, when the AI read the page.
type asRead struct{ words, address string }

// readControl looks at the element again and refuses one that no longer says
// what it said in the snapshot the AI read. A page often reuses one button:
// "Continue" becomes "Pay $50.00" in its place, under the same ref.
func (s *session) readControl(ctx context.Context, frameID, snapshotID, ref string) (control, error) {
	var c control
	r, e := s.helperIn(ctx, frameID, "effect_risk", map[string]any{"snapshot_id": snapshotID, "ref": ref}, true)
	if e != nil {
		return c, e
	}
	tracePhase(ctx, "classify")
	if e := json.Unmarshal(r.Result.Value, &c); e != nil || len(c.Target) == 0 {
		return c, errors.New("browser_runner could not classify this control, so it was not clicked. Take a new snapshot and try again.")
	}
	var described struct {
		Label string `json:"label"`
	}
	_ = json.Unmarshal(c.Target, &described)
	c.label = described.Label
	if was, known := s.snapWords[ref]; !known || !c.changedSince(was) {
		return c, nil
	}
	return c, fmt.Errorf("STALE_REF: %s says something else than when this page was read, so nothing was pressed. Take a new browser_runner_snapshot and read it before pressing anything. If it has changed again by the next press, stop trying: tell the user what is left and ask them to press it themselves.", ref)
}

// changedSince: a price or a score may move on in a link that still goes to the
// same address, such as "Buy BTC $50,123". Its other words may not: many a
// "Continue" that turns into "Pay $50.00" is a link whose address never changes.
// Nor may a number beside a word that pays, sends or deletes. An address that
// was cut short is not known to be the same.
func (c control) changedSince(was asRead) bool {
	same := c.Address != "" && c.Address == was.address && !strings.HasSuffix(c.Address, "…")
	if same && !actWords.MatchString(strings.ToLower(was.words+" "+c.label)) {
		return saysOtherWords(was.words, c.label)
	}
	return saysSomethingElse(was.words, c.label)
}

// wordsOf keeps what each element of a snapshot says, by its ref. A place to
// type in is left out: one without a name is called by what is typed there.
func wordsOf(elements []any) map[string]asRead {
	words := make(map[string]asRead, len(elements))
	for _, raw := range elements {
		el, _ := raw.(map[string]any)
		ref, _ := el["ref"].(string)
		if _, typed := el["value"]; ref == "" || (typed && el["role"] != "button") {
			continue
		}
		name, _ := el["name"].(string)
		address, _ := el["href"].(string)
		words[ref] = asRead{name, address}
	}
	return words
}

const months = `(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`

var (
	// A countdown or clock: "in 12s", "(0:45)", "2 min ago", "12秒后".
	clockWords = regexp.MustCompile(`(?:\b(?:in|after)\s+)?(?:\b\d{1,2}(?::\d{2}){1,2}\b|\b\d+\s?(?:s|secs?|seconds?|mins?|minutes?)\b|\d+\s?(?:秒钟?|分钟?))(?:\s?后)?`)
	countWords = regexp.MustCompile(`\d[\d.,]*(?:[km]\b|\+|%)?`)
	amount     = regexp.MustCompile(`\p{Sc}\s?\d|\d\s?(?:\p{Sc}|(?:usd|nzd|aud|cad|eur|gbp|cny|rmb|jpy)\b|元)`)
	// Here a number says how much is paid or how many are sent or deleted.
	actWords = regexp.MustCompile(`\b(?:pay|transfer|withdraw|donate|send|delete|remove)\b|支付|付款|转账|提现|捐|发送|删除`)
	// Here too, though in a list of offers the price beside it is never still.
	buyWords = regexp.MustCompile(`\b(?:buy|purchase|order|book)\b|购买|下单|订单|预订`)
	// Here it says which one: a day, a time of day, a seat.
	whichOne = regexp.MustCompile(`\d\s?(?:am|pm)\b|\b` + months + `\.?\s+\d|\d(?:st|nd|rd|th)?\s+(?:of\s+)?` + months + `\b|\b(?:mon|tue|wed|thu|fri|sat|sun)[a-z]*\.?,?\s+\d|\d\s?[年月日号座]|\b(?:seat|room|table|row|gate)\b`)
)

// saysSomethingElse compares what a control said with what it says now. One
// that says nothing now, such as a spinner, says nothing else.
func saysSomethingElse(was, now string) bool {
	heard := spoken(now)
	return heard != "" && heard != spoken(was)
}

// saysOtherWords is the same without any number or amount.
func saysOtherWords(was, now string) bool {
	heard := lettersOf(now)
	return heard != "" && heard != lettersOf(was)
}

func lettersOf(label string) string {
	label = clockWords.ReplaceAllString(strings.ToLower(label), " ")
	return strings.Join(strings.FieldsFunc(countWords.ReplaceAllString(label, " "), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r)
	}), " ")
}

// spoken is what a control says, without the clocks and counts that change by
// themselves beside its words: "Resend in 12s", "Cart (3)". A number stays where
// it is the amount, belongs to a payment, a message or a deletion, or says which
// one it is, as it does when it stands alone.
func spoken(label string) string {
	label = strings.ToLower(label)
	if whichOne.MatchString(label) {
		return bare(label)
	}
	words := clockWords.ReplaceAllString(label, " ")
	if !amount.MatchString(words) && !actWords.MatchString(words) && !buyWords.MatchString(words) {
		words = countWords.ReplaceAllString(words, " ")
	}
	if words = bare(words); words != "" {
		return words
	}
	return bare(label)
}

// bare leaves out the brackets, dots and icons that come and go with a count.
func bare(label string) string {
	return strings.Join(strings.FieldsFunc(label, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Sc, r)
	}), " ")
}
