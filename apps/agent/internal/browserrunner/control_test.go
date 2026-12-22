package browserrunner

import (
	"strings"
	"testing"
)

func TestAControlThatSaysSomethingElseIsNoticedAndACountIsNot(t *testing.T) {
	for _, c := range []struct {
		was, now string
		else_    bool
	}{
		// The button that was reused.
		{"Continue", "Pay $50.00", true},
		{"Next", "Submit application", true},
		{"下一步", "立即支付", true},
		{"Follow", "Unfollow", true},
		{"", "Delete account", true},
		// How much, and how many, where that is what the press does.
		{"Pay $50.00", "Pay $500.00", true},
		{"Buy 1 share", "Buy 100 shares", true},
		{"Continue with €20", "Continue with €90", true},
		{"支付 20 元", "支付 90 元", true},
		{"Delete (3)", "Delete (4)", true},
		{"发送给 3 人", "发送给 30 人", true},
		// Never still, and what the press would buy: the person presses it.
		{"Buy at 50,123", "Buy at 50,124", true},
		// Which one it is.
		{"12", "19", true},
		{"10:30", "11:00", true},
		{"10:30 AM", "11:00 AM", true},
		{"December 23, 2026", "December 30, 2026", true},
		{"Wed 23", "Wed 30", true},
		{"12月23日", "12月30日", true},
		{"Seat 12A", "Seat 14A", true},
		// Clocks and counts that go on by themselves.
		{"Resend in 12s", "Resend in 3s", false},
		{"Resend in 12s", "Resend", false},
		{"Resend code (0:45)", "Resend code (0:09)", false},
		{"Resend code (0:45)", "Resend code", false},
		{"12秒后重新获取", "重新获取", false},
		{"Pay now (14:59)", "Pay now (14:02)", false},
		{"Cart (3)", "Cart (4)", false},
		{"Cart", "Cart 1", false},
		{"购物车 3", "购物车 12", false},
		{"Like · 1.2K", "Like · 1.3K", false},
		{"Comments 99", "Comments 99+", false},
		{"News · 2 min ago", "News · 3 min ago", false},
		// The same words, set another way, or a spinner in their place.
		{"Save  changes", "save changes", false},
		{"\U0001F6D2 Cart", "Cart", false},
		{"Save", "", false},
		{"Save", "…", false},
	} {
		if got := saysSomethingElse(c.was, c.now); got != c.else_ {
			t.Errorf("%q then %q: something else = %v (%q, %q)", c.was, c.now, got, spoken(c.was), spoken(c.now))
		}
	}
}

func TestALinkToTheSameAddressMayOnlyChangeItsNumbers(t *testing.T) {
	for _, c := range []struct {
		was, now string
		else_    bool
	}{
		{"BTC $50,123.45", "BTC $50,124.10", false},
		{"Lot 12 Current bid $120 2m 10s", "Lot 12 Current bid $125 2m 5s", false},
		{"Updated 10:30 AM", "Updated 10:31 AM", false},
		{"共 12 个订单", "共 13 个订单", false},
		{"2 : 1", "3 : 1", false},
		{"Buy BTC $50,123", "Buy BTC $50,140", false},
		{"预订 ¥388 起", "预订 ¥399 起", false},
		{"Pay now (14:59)", "Pay now (14:02)", false},
		{"Checkout", "", false},
		{"Continue", "Pay $50.00", true},
		{"Continue $50.00", "Pay $50.00", true},
		{"继续", "支付 50 元", true},
		{"3", "Pay 3", true},
		// What the press itself pays, sends or deletes is never only a number.
		{"Pay $50.00", "Pay $100.00", true},
		{"支付 50 元", "支付 100 元", true},
		{"Delete 3 files", "Delete 30 files", true},
		{"Send to 2 people", "Send to 200 people", true},
	} {
		now := control{Address: "https://shop.example/checkout", label: c.now}
		if got := now.changedSince(asRead{c.was, now.Address}); got != c.else_ {
			t.Errorf("%q then %q: changed = %v", c.was, c.now, got)
		}
	}
	// Any other address, and one that was cut short, is compared like a button.
	for _, address := range []string{"https://shop.example/other", "", "https://shop.example/" + strings.Repeat("x", 200) + "…"} {
		now := control{Address: address, label: "BTC $50,124"}
		was := asRead{"BTC $50,123", address}
		if address == "https://shop.example/other" {
			was.address = "https://shop.example/checkout"
		}
		if !now.changedSince(was) {
			t.Errorf("a new price in a link to %q was taken for the same", address)
		}
	}
}
