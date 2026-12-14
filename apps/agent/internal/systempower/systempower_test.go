package systempower

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type call struct {
	stdin string
	keep  bool
	argv  string
}

// fakeSudo answers like macOS's sudo for the account's password, and records
// every command with its input.
type fakeSudo struct {
	password string
	free     bool   // the account needs no password for sudo
	refuse   string // the command's own refusal, if any
	running  bool   // the command is still holding its delay
	calls    []call
}

func (f *fakeSudo) run(_ context.Context, stdin []byte, _ time.Duration, keep bool, name string, args ...string) (result, error) {
	argv := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, call{stdin: string(stdin), keep: keep, argv: argv})
	switch {
	case strings.HasPrefix(argv, "/usr/bin/sudo -n -k"):
		if f.free {
			return result{}, nil
		}
		return result{code: 1, output: "sudo: a password is required\n"}, nil
	case !f.free && !strings.HasPrefix(string(stdin), f.password+"\n"):
		return result{code: 1, output: "Sorry, try again.\nsudo: no password was provided\nsudo: 1 incorrect password attempt\n"}, nil
	case strings.HasSuffix(argv, "/usr/bin/true"):
		return result{}, nil
	case f.refuse != "":
		return result{code: 1, output: f.refuse}, nil
	}
	return result{running: f.running}, nil
}

func newMac(f *fakeSudo, known facts) *mac {
	return &mac{sudoer: sudoer{run: f.run}, user: "owner", facts: func() facts { return known }, beforeLogin: func() bool { return true }}
}

var fileVaultMac = facts{admin: true, fileVault: true, authRestart: true}

// A FileVault Mac restarts with fdesetup authrestart: sudo checks the
// password once, alone, then fdesetup gets the account and password on its
// input, never in its arguments.
func TestRestartPassesTheFileVaultScreenWithThePasswordOnInput(t *testing.T) {
	const password = `pa<ss>&"word' x`
	f := &fakeSudo{password: password}
	if err := newMac(f, fileVaultMac).Restart(context.Background(), password); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 {
		t.Fatalf("want the free check, the password check and fdesetup, got %#v", f.calls)
	}
	check, act := f.calls[1], f.calls[2]
	if check.argv != "/usr/bin/sudo -S -k -p  /usr/bin/true" || check.stdin != password+"\n" || check.keep {
		t.Fatalf("the password is checked once, with nothing after it: %#v", check)
	}
	if act.argv != "/usr/bin/sudo -S -k -p  /usr/bin/fdesetup authrestart -inputplist -delayminutes 1" || !act.keep {
		t.Fatalf("got %#v", act)
	}
	for _, c := range f.calls {
		if strings.Contains(c.argv, "pa<ss") {
			t.Fatal("the password must never be an argument")
		}
	}
	sudoLine, plistText, ok := strings.Cut(act.stdin, "\n")
	if !ok || sudoLine != password {
		t.Fatalf("sudo's line comes first, got %q", act.stdin)
	}
	var parsed struct {
		Dict struct {
			Keys    []string `xml:"key"`
			Strings []string `xml:"string"`
		} `xml:"dict"`
	}
	if err := xml.Unmarshal([]byte(plistText), &parsed); err != nil {
		t.Fatalf("fdesetup's input must be a plist: %v\n%s", err, plistText)
	}
	if strings.Join(parsed.Dict.Keys, ",") != "Username,Password" || parsed.Dict.Strings[0] != "owner" || parsed.Dict.Strings[1] != password {
		t.Fatalf("got %#v", parsed.Dict)
	}
}

// A wrong password is one attempt: nothing that could be read as another
// follows it, and nothing restarts.
func TestAWrongPasswordIsOneAttemptAndNothingRuns(t *testing.T) {
	f := &fakeSudo{password: "right"}
	m := newMac(f, fileVaultMac)
	for _, act := range []func(context.Context, string) error{m.Restart, m.ShutDown} {
		f.calls = nil
		err := act(context.Background(), "wrong")
		if err == nil || !strings.HasPrefix(err.Error(), ErrPassword+":") {
			t.Fatalf("got %v", err)
		}
		if len(f.calls) != 2 || f.calls[1].stdin != "wrong\n" {
			t.Fatalf("only the check may run, with one line: %#v", f.calls)
		}
	}
	for _, bad := range []string{"", "two\nlines", "cr\r", "nul\x00"} {
		f.calls = nil
		if err := m.ShutDown(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), ErrPassword+":") {
			t.Fatalf("%q: got %v", bad, err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("%q reached sudo", bad)
		}
	}
}

// Shutting down, and restarting a Mac without FileVault that signs this user
// in by itself, use shutdown with a one-minute delay.
func TestShutdownAndPlainRestartUseShutdownWithADelay(t *testing.T) {
	f := &fakeSudo{password: "pw"}
	if err := newMac(f, fileVaultMac).ShutDown(context.Background(), "pw"); err != nil {
		t.Fatal(err)
	}
	if last := f.calls[len(f.calls)-1]; last.argv != "/usr/bin/sudo -S -k -p  /sbin/shutdown -h +1" || last.stdin != "pw\n" || !last.keep {
		t.Fatalf("got %#v", last)
	}
	f.calls = nil
	if err := newMac(f, facts{admin: true, autoLogin: true}).Restart(context.Background(), "pw"); err != nil {
		t.Fatal(err)
	}
	if last := f.calls[len(f.calls)-1]; last.argv != "/usr/bin/sudo -S -k -p  /sbin/shutdown -r +1" || last.stdin != "pw\n" {
		t.Fatalf("got %#v", last)
	}
}

// Restart is offered with an administrator, past FileVault only where
// fdesetup can, and neither without one.
func TestTheOfferFollowsWhatTheMacCanDo(t *testing.T) {
	cases := []struct {
		facts facts
		want  Offer
	}{
		{fileVaultMac, Offer{Restart: true, ShutDown: true}},
		{facts{admin: true, fileVault: true}, Offer{ShutDown: true}},
		{facts{admin: true}, Offer{Restart: true, ShutDown: true}},
		{facts{admin: true, autoLogin: true}, Offer{Restart: true, ShutDown: true}},
		{facts{fileVault: true, authRestart: true}, Offer{}},
	}
	for _, c := range cases {
		f := &fakeSudo{password: "pw"}
		m := newMac(f, c.facts)
		if got := m.Offer(); got != c.want {
			t.Fatalf("%+v: got %+v", c.facts, got)
		}
		if !c.want.Restart {
			if err := m.Restart(context.Background(), "pw"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
				t.Fatalf("%+v: got %v", c.facts, err)
			}
			if len(f.calls) != 0 {
				t.Fatalf("%+v: sudo was asked", c.facts)
			}
		}
	}
	if (unsupported{}).Offer() != (Offer{}) {
		t.Fatal("other computers offer nothing")
	}
}

// Without the before-login service the Agent starts only once this account
// signs in, so Restart says it stays offline: FileVault always stops at the
// login window, and so does a Mac that does not sign this account in by
// itself. The restart still goes ahead when the owner confirms.
func TestRestartSaysWhenTheMacStaysOffline(t *testing.T) {
	cases := []struct {
		facts       facts
		beforeLogin bool
		offline     bool
	}{
		{fileVaultMac, true, false},
		{fileVaultMac, false, true},
		{facts{admin: true}, false, true},
		{facts{admin: true}, true, false},
		{facts{admin: true, autoLogin: true}, false, false},
	}
	for _, c := range cases {
		m := newMac(&fakeSudo{password: "pw"}, c.facts)
		m.beforeLogin = func() bool { return c.beforeLogin }
		if got := m.Offer(); !got.Restart || got.StaysOffline != c.offline {
			t.Fatalf("%+v, before-login %v: got %+v", c.facts, c.beforeLogin, got)
		}
	}
	f := &fakeSudo{password: "pw"}
	m := newMac(f, fileVaultMac)
	m.beforeLogin = func() bool { return false }
	if err := m.Restart(context.Background(), "pw"); err != nil {
		t.Fatalf("a Mac that stays offline still restarts: %v", err)
	}
	if last := f.calls[len(f.calls)-1].argv; !strings.Contains(last, "/usr/bin/fdesetup authrestart") {
		t.Fatalf("got %q", last)
	}
	if (unsupported{}).Offer() != (Offer{}) {
		t.Fatal("other computers offer nothing")
	}
}

// An account that needs no password for sudo gets no password line, which
// fdesetup would otherwise read as the start of its plist.
func TestAnAccountWithoutASudoPasswordGetsNoPasswordLine(t *testing.T) {
	f := &fakeSudo{free: true}
	if err := newMac(f, fileVaultMac).Restart(context.Background(), "pw"); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[1].stdin, "<?xml") {
		t.Fatalf("got %#v", f.calls)
	}
}

// macOS's refusal reaches the owner without the password in it, and a
// command still holding its delay counts as accepted.
func TestRefusalsKeepThePasswordOut(t *testing.T) {
	f := &fakeSudo{password: "s3cret", refuse: "Error: s3cret could not be used to unlock FileVault.\n"}
	err := newMac(f, fileVaultMac).Restart(context.Background(), "s3cret")
	if err == nil || !strings.HasPrefix(err.Error(), ErrFailed+":") || strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("got %v", err)
	}
	f = &fakeSudo{password: "pw", running: true}
	if err := newMac(f, fileVaultMac).Restart(context.Background(), "pw"); err != nil {
		t.Fatalf("a command holding its delay has accepted: %v", err)
	}
}

// runCommand gives the program exactly its input, reports its exit code, and
// stops it after its wait unless asked to keep it.
func TestRunCommandGivesInputAndStopsWhatOverstays(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	ctx := context.Background()
	out, err := runCommand(ctx, []byte("hello"), 5*time.Second, false, "/bin/sh", "-c", "cat; echo \" $LANG\"; exit 3")
	if err != nil || out.code != 3 || out.running || out.output != "hello C\n" {
		t.Fatalf("got %+v %v", out, err)
	}
	start := time.Now()
	out, err = runCommand(ctx, nil, 50*time.Millisecond, false, "/bin/sh", "-c", "sleep 5")
	if err != nil || !out.running || time.Since(start) > 3*time.Second {
		t.Fatalf("an overstaying check is stopped: %+v %v", out, err)
	}
	out, err = runCommand(ctx, nil, 50*time.Millisecond, true, "/bin/sh", "-c", "sleep 0.3")
	if err != nil || !out.running {
		t.Fatalf("a kept command is left running: %+v %v", out, err)
	}
	if _, err := runCommand(ctx, nil, time.Second, false, "/nonexistent/program"); err == nil {
		t.Fatal("a missing program is an error")
	}
}

// fdesetup authrestart ends at once and leaves shutdown(8) holding the
// restart for its delay, with fdesetup's output still open. runCommand
// reports how the program itself ended, and leaves the child running.
func TestRunCommandReportsAProgramWhoseChildKeepsItsOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	ctx := context.Background()
	held := filepath.Join(t.TempDir(), "held")
	out, err := runCommand(ctx, nil, 5*time.Second, true, "/bin/sh", "-c", `echo scheduled; (sleep 1.5; touch "$0") & exit 0`, held)
	if err != nil || out.code != 0 || out.running || out.output != "scheduled\n" {
		t.Fatalf("a program that ended well, leaving a child, has succeeded: %+v %v", out, err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(held); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the child holding the restart was stopped")
		}
	}
	out, err = runCommand(ctx, nil, 5*time.Second, true, "/bin/sh", "-c", "sleep 2 & exit 4")
	if err != nil || out.code != 4 {
		t.Fatalf("a program that failed, leaving a child, has failed: %+v %v", out, err)
	}
}

// scripted answers each command in turn, for what sudo rarely does.
type scripted struct {
	answers []func() (result, error)
	calls   int
}

func (s *scripted) run(context.Context, []byte, time.Duration, bool, string, ...string) (result, error) {
	answer := s.answers[s.calls]
	s.calls++
	return answer()
}

func ok(r result) func() (result, error) { return func() (result, error) { return r, nil } }

func broken() (result, error) { return result{}, errors.New("exec: no such file") }

// When sudo cannot run, does not answer or refuses for another reason, the
// owner is told so, as a failure rather than a wrong password; nothing more
// runs after it.
func TestSudoThatCannotCheckThePasswordStopsThere(t *testing.T) {
	needsPassword := ok(result{code: 1, output: "sudo: a password is required\n"})
	cases := []struct {
		name    string
		answers []func() (result, error)
		want    string
	}{
		{"sudo cannot run", []func() (result, error){broken}, ErrFailed + ": sudo could not run."},
		{"the check cannot run", []func() (result, error){needsPassword, broken}, ErrFailed + ": sudo could not run."},
		{"the check does not answer", []func() (result, error){needsPassword, ok(result{running: true})}, ErrFailed + ": sudo did not answer."},
		{"the check is refused", []func() (result, error){needsPassword, ok(result{code: 1, output: "owner is not in the sudoers file.\n"})}, ErrFailed + ": sudo refused: owner is not in the sudoers file."},
		{"the command cannot start", []func() (result, error){needsPassword, ok(result{}), broken}, ErrFailed + ": the computer could not be asked."},
	}
	for _, c := range cases {
		s := &scripted{answers: c.answers}
		m := &mac{sudoer: sudoer{run: s.run}, user: "owner", facts: func() facts { return fileVaultMac }, beforeLogin: func() bool { return true }}
		if err := m.ShutDown(context.Background(), "pw"); err == nil || err.Error() != c.want {
			t.Fatalf("%s: got %v", c.name, err)
		}
		if s.calls != len(c.answers) {
			t.Fatalf("%s: %d commands ran, want %d", c.name, s.calls, len(c.answers))
		}
	}
	// Without an administrator, nothing is asked at all.
	s := &scripted{}
	m := &mac{sudoer: sudoer{run: s.run}, user: "owner", facts: func() facts { return facts{} }, beforeLogin: func() bool { return true }}
	if err := m.ShutDown(context.Background(), "pw"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") || s.calls != 0 {
		t.Fatalf("got %v after %d commands", err, s.calls)
	}
	// Other computers say what they cannot do.
	for _, act := range []func(context.Context, string) error{unsupported{}.Restart, unsupported{}.ShutDown} {
		if err := act(context.Background(), "pw"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
			t.Fatalf("got %v", err)
		}
	}
}

// A refusal reads as its last line, cut to 200 bytes, or says there was none.
func TestSaidIsTheLastLineWithoutThePassword(t *testing.T) {
	if got := said("\n \n", "pw"); got != "no reason given." {
		t.Fatalf("got %q", got)
	}
	if got := said("first\n"+strings.Repeat("x", 300)+"\n", "pw"); got != strings.Repeat("x", 200) {
		t.Fatalf("got %d bytes", len(got))
	}
	if got := said("try pw here", "pw"); got != "try … here" {
		t.Fatalf("got %q", got)
	}
}

// A Mac that stays offline after a restart, with the Agent in the Remote Arc
// app, can be set up from Live Desktop: the app's own program installs the
// login window helper and the before-login service as root, with the
// password on sudo's input alone, and must finish. A Mac that comes back by
// itself, or an Agent outside the app, is not offered it.
func TestAMacThatStaysOfflineCanBeSetUpToComeBack(t *testing.T) {
	const program = "/Applications/Remote Arc.app/Contents/MacOS/remotelink"
	const password = "pa ss"
	f := &fakeSudo{password: password}
	m := newMac(f, fileVaultMac)
	m.beforeLogin = func() bool { return false }
	m.program = func() string { return program }
	if got := m.Offer(); !got.StaysOffline || !got.SetUp {
		t.Fatalf("offer %+v", got)
	}
	if err := m.SetUp(context.Background(), password); err != nil {
		t.Fatal(err)
	}
	last := f.calls[len(f.calls)-1]
	if last.argv != "/usr/bin/sudo -S -k -p  "+program+" login-window install" || last.stdin != password+"\n" || last.keep {
		t.Fatalf("ran %+v", last)
	}
	for _, c := range f.calls {
		if strings.Contains(c.argv, password) {
			t.Fatalf("the password is in the arguments: %q", c.argv)
		}
	}
	f.running = true
	if err := m.SetUp(context.Background(), password); err == nil || !strings.HasPrefix(err.Error(), ErrFailed) {
		t.Fatalf("an install still running after its wait failed: %v", err)
	}
	f.running = false
	if err := m.SetUp(context.Background(), "wrong"); err == nil || !strings.HasPrefix(err.Error(), ErrPassword) {
		t.Fatalf("a wrong password: %v", err)
	}

	m.beforeLogin = func() bool { return true }
	if got := m.Offer(); got.SetUp {
		t.Fatal("a Mac that comes back by itself needs no set-up")
	}
	m.beforeLogin = func() bool { return false }
	m.program = func() string { return "" }
	if got := m.Offer(); got.SetUp {
		t.Fatal("an Agent outside the app cannot install the helper")
	}
	calls := len(f.calls)
	if err := m.SetUp(context.Background(), password); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) || len(f.calls) != calls {
		t.Fatalf("set-up that is not offered runs nothing: %v", err)
	}
}
