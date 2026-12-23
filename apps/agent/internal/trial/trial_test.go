package trial

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var (
	online  = func() bool { return true }
	offline = func() bool { return false }
	noon    = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
)

func start(t *testing.T, dir string) *Trial {
	t.Helper()
	trial, err := Begin(dir, "0.9.9", false)
	if err != nil {
		t.Fatal(err)
	}
	return trial
}

func failed(t *testing.T, trial *Trial, now time.Time, reachable func() bool) bool {
	t.Helper()
	over, err := trial.Failed(now, reachable)
	if err != nil {
		t.Fatal(err)
	}
	return over
}

func TestAReleaseThatNeverConnectsFailsAfterThreeChecks(t *testing.T) {
	trial := start(t, t.TempDir())
	for i, want := range []bool{false, false, true} {
		if got := failed(t, trial, noon.Add(time.Duration(i)*Between), online); got != want {
			t.Fatalf("check %d: %v", i+1, got)
		}
	}
}

func TestAnOfflineComputerSaysNothingAboutTheRelease(t *testing.T) {
	trial := start(t, t.TempDir())
	now := noon
	for range 600 { // ten hours without a network
		now = now.Add(Between)
		if failed(t, trial, now, offline) {
			t.Fatal("blamed for the network")
		}
	}
	// The network is back, and so is the trial's full measure.
	if failed(t, trial, now.Add(Between), online) || failed(t, trial, now.Add(2*Between), online) {
		t.Fatal("the time offline counted")
	}
}

func TestSleepCountsAsOneCheck(t *testing.T) {
	trial := start(t, t.TempDir())
	if failed(t, trial, noon, online) || failed(t, trial, noon.Add(9*time.Hour), online) {
		t.Fatal("a night's sleep filled the measure")
	}
}

func TestAttemptsBetweenChecksAreNotCounted(t *testing.T) {
	trial, asked := start(t, t.TempDir()), 0
	for second := range 59 {
		if failed(t, trial, noon.Add(time.Duration(second)*time.Second), func() bool { asked++; return true }) {
			t.Fatal("failed within a minute")
		}
	}
	if asked != 1 {
		t.Fatalf("asked the service %d times in a minute", asked)
	}
}

func TestAClockSetBackDoesNotStopTheChecks(t *testing.T) {
	trial := start(t, t.TempDir())
	failed(t, trial, noon, online)
	failed(t, trial, noon.AddDate(-1, 0, 0), online)
	if !failed(t, trial, noon.AddDate(-1, 0, 0).Add(Between), online) {
		t.Fatal("no check until the clock is where it was")
	}
}

func TestOneConnectionEndsTheTrialForGood(t *testing.T) {
	dir := t.TempDir()
	trial := start(t, dir)
	failed(t, trial, noon, online)
	if err := trial.Connected(); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		if failed(t, trial, noon.Add(time.Duration(i+1)*Between), online) {
			t.Fatal("blamed after it had connected")
		}
	}
	if start(t, dir) != nil {
		t.Fatal("on trial again after a restart")
	}
	var over *Trial
	if err := errors.Join(over.Connected(), over.Lasted(), over.GoneBack(noon)); err != nil || failed(t, over, noon, online) || started(t, over) {
		t.Fatal("a trial that is over must do nothing")
	}
}

func started(t *testing.T, trial *Trial) bool {
	t.Helper()
	over, err := trial.Started()
	if err != nil {
		t.Fatal(err)
	}
	return over
}

func TestAReleaseThatOnlyStartsAndEndsIsNoticedAtItsFifthStart(t *testing.T) {
	dir := t.TempDir()
	for i := range 4 {
		if started(t, start(t, dir)) {
			t.Fatalf("blamed at start %d", i+1)
		}
	}
	if !started(t, start(t, dir)) || !started(t, start(t, dir)) {
		t.Fatal("five starts that came to nothing, and it went on")
	}
}

func TestAStartThatLastsIsNotOneThatEndsAtOnce(t *testing.T) {
	dir := t.TempDir()
	for range 20 { // a computer that is offline and restarted every day
		trial := start(t, dir)
		if started(t, trial) {
			t.Fatal("blamed for the restarts of the computer")
		}
		if err := trial.Lasted(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAFailedTrialIsMeasuredAnewBeforeTheNextTry(t *testing.T) {
	trial := start(t, t.TempDir())
	for i, want := range []bool{false, false, true, false, false, true} {
		if got := failed(t, trial, noon.Add(time.Duration(i)*Between), online); got != want {
			t.Fatalf("check %d: %v", i+1, got)
		}
	}
}

func begin(t *testing.T, dir, version string, again bool) *Trial {
	t.Helper()
	trial, err := Begin(dir, version, again)
	if err != nil {
		t.Fatal(err)
	}
	return trial
}

func TestAReleaseThatGaveWayIsKnownUntilSomebodyTriesItAgain(t *testing.T) {
	dir := t.TempDir()
	if WentBack(dir, "0.9.9") || Unproven(dir, "0.9.9") || GaveWay(dir, "0.9.8") != "" {
		t.Fatal("something is known of a release that was never here")
	}
	if err := start(t, dir).GoneBack(noon); err != nil {
		t.Fatal(err)
	}
	begin(t, dir, "0.9.9", false) // a leftover worker of it
	if !WentBack(dir, "0.9.9") || !Unproven(dir, "0.9.9") || GaveWay(dir, "0.9.8") != "0.9.9" || GaveWay(dir, "0.9.9") != "" {
		t.Fatal("the release before must know who gave way")
	}
	begin(t, dir, "0.9.9", true)
	if WentBack(dir, "0.9.9") || GaveWay(dir, "0.9.8") != "" {
		t.Fatal("a new try starts with a clean record")
	}
	if err := begin(t, dir, "0.9.9", false).Connected(); err != nil || Unproven(dir, "0.9.9") {
		t.Fatal("connected, and still unproven")
	}
}

func TestTheNewestReleaseThatGaveWayIsNamed(t *testing.T) {
	dir := t.TempDir()
	for _, version := range []string{"0.9.9", "0.10.0", "0.9.10"} {
		if err := begin(t, dir, version, false).GoneBack(noon); err != nil {
			t.Fatal(err)
		}
	}
	if got := GaveWay(dir, "0.9.8"); got != "0.10.0" {
		t.Fatal(got)
	}
	if got := GaveWay(dir, "0.10.0"); got != "" {
		t.Fatal(got)
	}
}

func TestAnOlderReleaseIsForgottenOnlyIfItWorked(t *testing.T) {
	dir := t.TempDir()
	if err := begin(t, dir, "0.9.8", false).Connected(); err != nil {
		t.Fatal(err)
	}
	if err := begin(t, dir, "0.9.9", false).GoneBack(noon); err != nil {
		t.Fatal(err)
	}
	if err := begin(t, dir, "0.9.10", false).Connected(); err != nil {
		t.Fatal(err)
	}
	known, err := read(dir)
	if err != nil || len(known.Releases) != 2 || !Unproven(dir, "0.9.9") || Unproven(dir, "0.9.10") {
		t.Fatalf("%+v %v", known, err)
	}
}

// The desktop app's Agent and the background worker are the same release in two
// processes; what one learns ends the trial of the other.
func TestAConnectionInAnotherProcessEndsTheTrial(t *testing.T) {
	dir := t.TempDir()
	worker, app := start(t, dir), start(t, dir)
	failed(t, worker, noon, online)
	if err := app.Connected(); err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		if failed(t, worker, noon.Add(time.Duration(i+1)*Between), online) || started(t, worker) {
			t.Fatal("blamed after it had connected elsewhere")
		}
	}
	if start(t, dir) != nil {
		t.Fatal("the worker's checks wrote over the connection")
	}
}

func TestTheCountGoesOnAfterARestartAndStartsAnewForAnotherRelease(t *testing.T) {
	dir := t.TempDir()
	trial := start(t, dir)
	failed(t, trial, noon, online)
	failed(t, trial, noon.Add(Between), online)
	if !failed(t, start(t, dir), noon.Add(2*Between), online) {
		t.Fatal("a restart forgot the two checks before it")
	}
	next, err := Begin(dir, "0.9.10", false)
	if err != nil {
		t.Fatal(err)
	}
	if failed(t, next, noon, online) || failed(t, next, noon.Add(Between), online) {
		t.Fatal("blamed for the release before it")
	}
}

func TestADamagedNoteStartsTheTrialAnew(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "release-trials.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if trial := start(t, dir); trial == nil || failed(t, trial, noon, online) {
		t.Fatal("a damaged note must not end the trial or fail it")
	}
}

func TestOnlyTheServicesOwnTroubleIsNotTheReleasesFault(t *testing.T) {
	if !Refused(nil) {
		t.Error("no answer at all: the check of the network decides")
	}
	for status, want := range map[int]bool{400: true, 402: false, 404: true, 426: true, 429: false, 500: false, 502: false, 503: false} {
		if got := Refused(&http.Response{StatusCode: status}); got != want {
			t.Errorf("%d: %v", status, got)
		}
	}
}
