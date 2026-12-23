package trial

import (
	"testing"
	"time"
)

func gaveWay(t *testing.T) (dir string, back *Return) {
	t.Helper()
	dir = t.TempDir()
	if err := begin(t, dir, "0.9.9", false).GoneBack(noon); err != nil {
		t.Fatal(err)
	}
	if back = Returned(dir, "0.9.8"); back == nil {
		t.Fatal("0.9.8 is back, and nobody finds out why")
	}
	return dir, back
}

func cannotConnect(t *testing.T, back *Return, checks int, reachable func() bool) {
	t.Helper()
	for i := range checks {
		if err := back.Failed(noon.Add(time.Duration(i)*Between), reachable); err != nil {
			t.Fatal(err)
		}
	}
}

func isBack(t *testing.T, back *Return) {
	t.Helper()
	if err := back.Connected(); err != nil {
		t.Fatal(err)
	}
}

func TestAReleaseWhoseForerunnerConnectsWasAtFault(t *testing.T) {
	dir, back := gaveWay(t)
	cannotConnect(t, back, 2, online)
	isBack(t, back)
	if GaveWay(dir, "0.9.8") != "0.9.9" || !WentBack(dir, "0.9.9") {
		t.Fatal("the release before connected at once, so the new one was at fault")
	}
	// Another network, weeks later, says nothing about it any more.
	if Returned(dir, "0.9.8") != nil {
		t.Fatal("measured again after it had connected")
	}
	cannotConnect(t, back, 5, online)
	if GaveWay(dir, "0.9.8") != "0.9.9" {
		t.Fatal("cleared by a later network")
	}
}

func TestANetworkThatStopsBothReleasesClearsTheNewOne(t *testing.T) {
	dir, back := gaveWay(t)
	cannotConnect(t, back, 3, online)
	if got := GaveWay(dir, "0.9.8"); got != "" {
		t.Fatalf("v%s is blamed, and the release before cannot connect either", got)
	}
	if !WentBack(dir, "0.9.9") {
		t.Fatal("it must not be started again while nothing can connect")
	}
	isBack(t, Returned(dir, "0.9.8")) // after a restart, on another network
	if WentBack(dir, "0.9.9") || GaveWay(dir, "0.9.8") != "" {
		t.Fatal("it may be installed again like any other now")
	}
	if !Unproven(dir, "0.9.9") {
		t.Fatal("it has still never connected here")
	}
}

// The release before may happen to be unable to connect as well. Cleared, the new
// one would be installed again and crash five more times.
func TestAReleaseThatOnlyStartsAndEndsIsNeverCleared(t *testing.T) {
	dir := t.TempDir()
	for range starts {
		started(t, begin(t, dir, "0.9.9", false))
	}
	// On macOS and Windows another process of the release takes it back.
	if err := begin(t, dir, "0.9.9", false).GoneBack(noon); err != nil {
		t.Fatal(err)
	}
	back := Returned(dir, "0.9.8")
	if back != nil {
		t.Error("the network is measured, and it has nothing to do with it")
	}
	cannotConnect(t, back, 5, online)
	isBack(t, back)
	if GaveWay(dir, "0.9.8") != "0.9.9" || !WentBack(dir, "0.9.9") {
		t.Fatal("cleared, and it would be installed again")
	}
}

// One that crashed at first, then lasted and could not connect, is measured.
func TestEarlierCrashesDoNotDecideWhenItLastedAfterwards(t *testing.T) {
	dir := t.TempDir()
	for range starts {
		started(t, begin(t, dir, "0.9.9", false))
	}
	trial := begin(t, dir, "0.9.9", false)
	if err := trial.Lasted(); err != nil {
		t.Fatal(err)
	}
	if err := trial.GoneBack(noon); err != nil {
		t.Fatal(err)
	}
	cannotConnect(t, Returned(dir, "0.9.8"), 3, online)
	if GaveWay(dir, "0.9.8") != "" {
		t.Fatal("blamed for a network that stops both")
	}
}

func TestAnOfflineComputerClearsNobody(t *testing.T) {
	dir, back := gaveWay(t)
	cannotConnect(t, back, 600, offline)
	isBack(t, back)
	if GaveWay(dir, "0.9.8") != "0.9.9" {
		t.Fatal("cleared by a computer that was offline")
	}
}

func TestOnlyTheReleaseBeforeIsMeasured(t *testing.T) {
	dir, back := gaveWay(t)
	if Returned(dir, "0.9.9") != nil || Returned(t.TempDir(), "0.9.8") != nil {
		t.Fatal("nothing newer gave way to it")
	}
	begin(t, dir, "0.9.9", true) // somebody tries it again
	cannotConnect(t, back, 3, online)
	isBack(t, back)
	if _, err := Begin(dir, "0.9.9", false); err != nil || WentBack(dir, "0.9.9") {
		t.Fatal("the new try was written over")
	}
	var none *Return
	cannotConnect(t, none, 3, online)
	isBack(t, none)
}
