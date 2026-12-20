//go:build !windows

package loginwindow

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMac stands in for the Mac: whether the login window shows, before and
// after a capture, and what was typed.
type fakeMac struct {
	mu        sync.Mutex
	atLogin   []bool // answers to AtLoginWindow, in order; the last repeats
	captures  int
	passwords []string
	updates   []string
	updateErr error
	onUpdate  func(app string) // runs after an update it accepts
	exits     int
	// While gate is set, SignIn says so on entered and waits for gate.
	gate, entered chan struct{}
}

func (f *fakeMac) AtLoginWindow() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer := f.atLogin[0]
	if len(f.atLogin) > 1 {
		f.atLogin = f.atLogin[1:]
	}
	return answer
}

func (f *fakeMac) Capture(context.Context) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.captures++
	return []byte("\x89PNG picture"), nil
}

func (f *fakeMac) SignIn(_ context.Context, password string) error {
	if f.gate != nil {
		f.entered <- struct{}{}
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.passwords = append(f.passwords, password)
	return nil
}

func (f *fakeMac) Update(_ context.Context, app string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, app)
	if f.updateErr == nil && f.onUpdate != nil {
		f.onUpdate(app)
	}
	return f.updateErr
}

// start serves a helper for owner in a fresh folder and returns a client.
func start(t *testing.T, owner int, mac *fakeMac) *Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "lw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "s.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); listener.Close() })
	s := &server{owner: owner, b: mac, peer: peerUID, lock: new(sync.Mutex), exit: func() {
		mac.mu.Lock()
		defer mac.mu.Unlock()
		mac.exits++
	}}
	go s.serve(ctx, listener)
	return &Client{Socket: socket, Dir: dir, RootUID: os.Getuid(), Timeout: 5 * time.Second}
}

func code(err error) string {
	var refusal *Error
	if errors.As(err, &refusal) {
		return refusal.Code
	}
	return ""
}

func TestHelperServesTheOwnerAtTheLoginWindow(t *testing.T) {
	mac := &fakeMac{atLogin: []bool{true}}
	client := start(t, os.Getuid(), mac)
	ctx := context.Background()
	if version, err := client.Hello(ctx); err != nil || version != Protocol {
		t.Fatalf("hello: %d %v", version, err)
	}
	png, err := client.Frame(ctx)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Fatalf("frame: %q %v", png, err)
	}
	// The password goes to the Mac exactly as typed, spaces and all.
	password := "  correct horse 密码 "
	if err := client.SignIn(ctx, password); err != nil {
		t.Fatal(err)
	}
	if len(mac.passwords) != 1 || mac.passwords[0] != password {
		t.Fatalf("typed %q", mac.passwords)
	}
}

func TestHelperNeverShowsOrTypesIntoASignedInSession(t *testing.T) {
	ctx := context.Background()
	// Someone is signed in at the screen: no picture is taken, nothing typed.
	mac := &fakeMac{atLogin: []bool{false}}
	client := start(t, os.Getuid(), mac)
	if _, err := client.Frame(ctx); code(err) != ErrNotAtLoginWindow {
		t.Fatalf("frame while signed in: %v", err)
	}
	if err := client.SignIn(ctx, "pw"); code(err) != ErrNotAtLoginWindow {
		t.Fatalf("sign-in while signed in: %v", err)
	}
	if mac.captures != 0 || len(mac.passwords) != 0 {
		t.Fatalf("captured %d, typed %d", mac.captures, len(mac.passwords))
	}
	// Someone signed in while the picture was taken: it is dropped.
	mac = &fakeMac{atLogin: []bool{true, false}}
	client = start(t, os.Getuid(), mac)
	png, err := client.Frame(ctx)
	if code(err) != ErrNotAtLoginWindow || png != nil || mac.captures != 1 {
		t.Fatalf("frame across a sign-in: %q %v (captures %d)", png, err, mac.captures)
	}
}

func TestHelperAnswersNobodyButTheOwner(t *testing.T) {
	mac := &fakeMac{atLogin: []bool{true}}
	// The helper serves another account than this test's.
	client := start(t, os.Getuid()+1, mac)
	ctx := context.Background()
	if _, err := client.Hello(ctx); err == nil {
		t.Fatal("another account got an answer")
	}
	if err := client.SignIn(ctx, "pw"); err == nil || code(err) != "" {
		t.Fatalf("another account's sign-in: %v", err)
	}
	if _, err := client.Frame(ctx); err == nil {
		t.Fatal("another account got a picture")
	}
	if mac.captures != 0 || len(mac.passwords) != 0 {
		t.Fatalf("captured %d, typed %d for another account", mac.captures, len(mac.passwords))
	}
}

func TestHelperRefusesBadRequests(t *testing.T) {
	mac := &fakeMac{atLogin: []bool{true}}
	client := start(t, os.Getuid(), mac)
	ctx := context.Background()
	if err := client.SignIn(ctx, ""); code(err) != ErrBadRequest {
		t.Fatalf("empty password: %v", err)
	}
	if err := client.SignIn(ctx, strings.Repeat("a", signInMax+1)); code(err) != ErrBadRequest {
		t.Fatalf("long password: %v", err)
	}
	if _, err := client.call(ctx, Request{Op: "probe_key", Password: "36"}, time.Second); code(err) != ErrBadRequest {
		t.Fatalf("a release build has no probe operations: %v", err)
	}
	if len(mac.passwords) != 0 {
		t.Fatalf("typed %q", mac.passwords)
	}
}

func TestClientSendsNothingToASocketThatIsNotTheHelpers(t *testing.T) {
	mac := &fakeMac{atLogin: []bool{true}}
	client := start(t, os.Getuid(), mac)
	ctx := context.Background()
	// A folder others can write to could hold a socket planted to collect
	// the password.
	if err := os.Chmod(client.Dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := client.SignIn(ctx, "pw"); err == nil || !strings.Contains(err.Error(), "not the login window helper's folder") {
		t.Fatalf("writable folder: %v", err)
	}
	if err := os.Chmod(client.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A folder root does not own.
	other := *client
	other.RootUID = os.Getuid() + 1
	if err := other.SignIn(ctx, "pw"); err == nil || !strings.Contains(err.Error(), "not the login window helper's folder") {
		t.Fatalf("someone else's folder: %v", err)
	}
	// A file where the socket should be.
	plain := *client
	plain.Socket = filepath.Join(client.Dir, "plain")
	if err := os.WriteFile(plain.Socket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := plain.SignIn(ctx, "pw"); err == nil || !strings.Contains(err.Error(), "not the login window helper's socket") {
		t.Fatalf("plain file: %v", err)
	}
	if len(mac.passwords) != 0 {
		t.Fatalf("typed %q", mac.passwords)
	}
	// No helper: not installed, or the login window is not showing.
	missing := Client{Socket: "/nonexistent/s.sock", Dir: "/nonexistent", Timeout: time.Second}
	if _, err := missing.Hello(ctx); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("no helper: %v", err)
	}
}

func TestMessagesAndSettings(t *testing.T) {
	var buffer bytes.Buffer
	if err := write(&buffer, Request{Op: OpSignIn, Password: "a b"}); err != nil {
		t.Fatal(err)
	}
	var req Request
	if err := read(&buffer, &req); err != nil || req.Password != "a b" {
		t.Fatalf("round trip: %+v %v", req, err)
	}
	huge := []byte{0xff, 0xff, 0xff, 0xff}
	if err := read(bytes.NewReader(huge), &req); err == nil {
		t.Fatal("an oversized message was read")
	}
	tooMany := make([]int, maxOwners+1)
	for i := range tooMany {
		tooMany[i] = 501 + i
	}
	for _, bad := range []string{`{"owner_uids":[0]}`, `{"owner_uids":[501,499]}`, `{"owner_uids":[]}`, `{"owner_uid":501}`, `{}`, `nope`, string(ConfigJSON(tooMany...))} {
		if _, err := ParseConfig([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if got := string(ConfigJSON(502, 501, 502)); got != `{"owner_uids":[501,502]}`+"\n" {
		t.Fatalf("config file %q", got)
	}
	if c, err := ParseConfig(ConfigJSON(502, 501)); err != nil || !slices.Equal(c.Owners(), []int{501, 502}) {
		t.Fatalf("config: %+v %v", c, err)
	}
	plist := Plist("/Library/Application Support/RemoteArc/LoginWindow/Remote Arc.app/Contents/MacOS/remote&link")
	for _, want := range []string{
		"<string>LoginWindow</string>",
		"<string>" + Label + "</string>",
		"<string>/Library/Application Support/RemoteArc/LoginWindow/Remote Arc.app/Contents/MacOS/remote&amp;link</string>\n    <string>login-window</string>\n    <string>serve</string>",
	} {
		if !strings.Contains(plist, want) {
			t.Fatalf("plist lacks %q:\n%s", want, plist)
		}
	}
	password, err := readPassword(strings.NewReader("  spaced pass \r\n"))
	if err != nil || password != "  spaced pass " {
		t.Fatalf("password %q %v", password, err)
	}
	if _, err := readPassword(strings.NewReader("\n")); err == nil {
		t.Fatal("an empty password was read")
	}
}

func TestOnlyTheOwnersAccountIsChosen(t *testing.T) {
	names := []string{"sam", "Sam Smith"}
	for label, want := range map[string]bool{
		"Sam Smith": true, "sam smith": true, " sam ": true, "Sam Smith, logged in": true,
		"Samantha": false, "Sam Smithers": false, "Sam Smith Jr": false, "": false, "Other…": false,
	} {
		if got := isAccount(label, names); got != want {
			t.Errorf("isAccount(%q) = %v", label, got)
		}
	}
	if !isPasswordField("AXTextField", "AXSecureTextField") || isPasswordField("AXTextField", "") {
		t.Fatal("password field")
	}
}

func TestHelperUpdatesOnlyForTheOwnerAndThenStops(t *testing.T) {
	ctx := context.Background()
	other := &fakeMac{atLogin: []bool{false}}
	if err := start(t, os.Getuid()+1, other).Update(ctx, "/Applications/Remote Arc.app"); err == nil {
		t.Fatal("another account's update got an answer")
	}
	if len(other.updates) != 0 || other.exits != 0 {
		t.Fatalf("updated %v, exited %d for another account", other.updates, other.exits)
	}

	mac := &fakeMac{atLogin: []bool{false}}
	client := start(t, os.Getuid(), mac)
	if err := client.Update(ctx, ""); code(err) != ErrBadRequest {
		t.Fatalf("update without an app: %v", err)
	}
	mac.updateErr = errors.New("the app is not signed by Remote Arc")
	if err := client.Update(ctx, "/tmp/Evil.app"); code(err) != ErrUpdateFailed {
		t.Fatalf("refused update: %v", err)
	}
	if mac.exits != 0 {
		t.Fatal("the helper stopped after a refused update")
	}
	mac.updateErr = nil
	// An update works with someone signed in: the helper's copy changes,
	// nothing on the screen is shown or typed.
	if err := client.Update(ctx, "/Applications/Remote Arc.app"); err != nil {
		t.Fatalf("update: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		mac.mu.Lock()
		exits := mac.exits
		mac.mu.Unlock()
		if exits == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if mac.exits != 1 || len(mac.updates) != 2 || mac.updates[1] != "/Applications/Remote Arc.app" {
		t.Fatalf("updates %v, exits %d", mac.updates, mac.exits)
	}
}

func TestOlderVersion(t *testing.T) {
	for _, c := range []struct {
		a, b  string
		older bool
	}{
		{"0.9.1", "0.9.2", true},
		{"0.9.2", "0.9.1", false},
		{"0.9.1", "0.9.1", false},
		{"0.9", "0.9.1", true},
		{"0.10.0", "0.9.9", false},
		{"1.0.0", "0.99.99", false},
		{"", "0.9.1", true},
		{"0.9.1-beta", "0.9.1", true}, // a pre-release is older
	} {
		if got := olderVersion(c.a, c.b); got != c.older {
			t.Errorf("olderVersion(%q, %q) = %v, want %v", c.a, c.b, got, c.older)
		}
	}
}

// serveAccounts serves a helper for each account in a fresh folder, as
// serve does on a Mac, with peer saying which account each connection is
// from, and returns a client per account.
func serveAccounts(t *testing.T, macs map[int]*fakeMac, peer func(net.Conn) (int, error)) map[int]*Client {
	t.Helper()
	dir, err := os.MkdirTemp("", "lw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	socket := func(owner int) string { return filepath.Join(dir, fmt.Sprintf("%d.sock", owner)) }
	var owners []int
	clients := map[int]*Client{}
	for owner := range macs {
		owners = append(owners, owner)
		clients[owner] = &Client{Socket: socket(owner), Dir: dir, RootUID: os.Getuid(), Timeout: 5 * time.Second}
	}
	listening := make(chan struct{}, len(owners))
	listen := func(owner int) (net.Listener, error) {
		l, err := net.Listen("unix", socket(owner))
		listening <- struct{}{}
		return l, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() {
		served <- serveOwners(ctx, owners, listen, func(owner int) *server {
			return &server{owner: owner, b: macs[owner], peer: peer}
		})
	}()
	for range owners {
		<-listening
	}
	t.Cleanup(func() {
		cancel()
		if err := <-served; !errors.Is(err, context.Canceled) {
			t.Errorf("the helper stopped with %v", err)
		}
	})
	return clients
}

// peerBySocket says each connection is from the account whose socket it
// came in on.
func peerBySocket(conn net.Conn) (int, error) {
	var owner int
	_, err := fmt.Sscanf(filepath.Base(conn.LocalAddr().String()), "%d.sock", &owner)
	return owner, err
}

// Two accounts share the Mac and both installed the helper. Each has its
// own socket, and a connection is answered only on the socket of the
// account it comes from: one account's program cannot sign in as another.
func TestHelperAnswersEachAccountOnlyOnItsOwnSocket(t *testing.T) {
	sam, kim := &fakeMac{atLogin: []bool{true}}, &fakeMac{atLogin: []bool{true}}
	fromSam := func(net.Conn) (int, error) { return 501, nil }
	clients := serveAccounts(t, map[int]*fakeMac{501: sam, 502: kim}, fromSam)
	ctx := context.Background()
	if err := clients[501].SignIn(ctx, "sam's"); err != nil {
		t.Fatal(err)
	}
	if err := clients[502].SignIn(ctx, "sam's"); err == nil || code(err) != "" {
		t.Fatalf("another account's socket answered: %v", err)
	}
	if _, err := clients[502].Frame(ctx); err == nil {
		t.Fatal("another account's socket gave a picture")
	}
	if len(sam.passwords) != 1 || len(kim.passwords) != 0 || kim.captures != 0 {
		t.Fatalf("typed for sam %d, for kim %d; kim's captures %d", len(sam.passwords), len(kim.passwords), kim.captures)
	}
}

// Every account's requests run one at a time: while one account's password
// is being typed, another account's picture or sign-in waits, so two
// passwords never mix in one field.
func TestHelperRunsOneAccountsRequestAtATime(t *testing.T) {
	sam := &fakeMac{atLogin: []bool{true}, gate: make(chan struct{}), entered: make(chan struct{}, 1)}
	kim := &fakeMac{atLogin: []bool{true}}
	clients := serveAccounts(t, map[int]*fakeMac{501: sam, 502: kim}, peerBySocket)
	ctx := context.Background()
	signedIn := make(chan error, 1)
	go func() { signedIn <- clients[501].SignIn(ctx, "sam's") }()
	<-sam.entered
	framed := make(chan error, 1)
	go func() {
		_, err := clients[502].Frame(ctx)
		framed <- err
	}()
	select {
	case err := <-framed:
		t.Fatalf("a picture was taken while a password was being typed: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	close(sam.gate)
	if err := <-signedIn; err != nil {
		t.Fatal(err)
	}
	if err := <-framed; err != nil {
		t.Fatal(err)
	}
	if kim.captures != 1 {
		t.Fatalf("kim's picture once the sign-in is done: %d", kim.captures)
	}
}
