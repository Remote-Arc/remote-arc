package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// A kept Agent in these tests is this test program, which says the version it
// is told to.
const keptVersion = "REMOTEARC_TEST_KEPT_VERSION"

func init() {
	if version := os.Getenv(keptVersion); version != "" && len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		os.Exit(0)
	}
}

// onTrial is 0.9.9 as the background service of a computer that keeps 0.9.8.
// The service manager answers as systemd does; refuse names a call that fails.
func onTrial(t *testing.T) (g goingBack, calls *[]string, refuse *string) {
	t.Helper()
	dir, bg, log, _ := handoffFixture(t)
	calls, refuse = new([]string), new(string)
	bg.Version = "0.9.9"
	bg.Run = func(_ context.Context, name string, args ...string) (string, error) {
		call := name + " " + strings.Join(args, " ")
		*calls = append(*calls, call)
		switch {
		case *refuse != "" && strings.Contains(call, *refuse):
			*refuse = ""
			return "", errors.New("refused")
		case strings.Contains(call, "is-enabled"):
			return "enabled", nil
		case strings.Contains(call, "MainPID"):
			return "42", nil
		}
		return "", nil
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The service here is Linux's on every computer, so its program has Linux's
	// name. Windows runs a path without an extension when the .exe is beside it.
	names := []string{"remotelink"}
	if runtime.GOOS == "windows" {
		names = append(names, "remotelink.exe")
	}
	for _, version := range []string{"0.9.8", "0.9.9"} {
		for _, name := range names {
			program := filepath.Join(dir, "bin", "go-"+version, name)
			if err := errors.Join(os.MkdirAll(filepath.Dir(program), 0o700), os.Link(self, program)); err != nil {
				t.Skip("this file system has no hard links: ", err)
			}
		}
	}
	t.Setenv(keptVersion, "0.9.8")
	bg.Executable = filepath.Join(dir, "bin", "go-0.9.9", "remotelink")
	if _, err := bg.Enable(context.Background()); err != nil {
		t.Fatal(err)
	}
	*calls = nil
	return goingBack{dir: dir, bg: bg, log: log, version: "0.9.9", trial: tryOut(dir, bg, log, "0.9.9", false)}, calls, refuse
}

func unit(t *testing.T, bg *service.Controller) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bg.Home, ".config", "systemd", "user", service.Unit))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func saved(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(config.Dir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func said(g goingBack) string { return fmt.Sprint(g.log.Tail(20)) }

func TestAComputerWithNothingToGoBackToHasNoTrial(t *testing.T) {
	dir, bg, log, _ := handoffFixture(t)
	if tryOut(dir, bg, log, "0.9.9", false) != nil {
		t.Fatal("on trial with no release to go back to")
	}
	for _, name := range []string{filepath.Join(dir, "release-trials.json"), filepath.Join(config.Dir(), "config-before-update.json")} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatal("left a file behind:", name)
		}
	}
}

func TestOnLinuxTheUnitStartsTheReleaseBefore(t *testing.T) {
	g, _, _ := onTrial(t)
	before, left := saved(t), false
	if err := setRecovery(false); err != nil { // anything this release writes
		t.Fatal(err)
	}
	g.start(context.Background(), func(error) { left = true })
	if !left || !strings.Contains(unit(t, g.bg), "go-0.9.8") {
		t.Fatalf("left %v\n%s\n%s", left, unit(t, g.bg), said(g))
	}
	if saved(t) != before {
		t.Fatalf("the configuration is not as it was: %s", saved(t))
	}
	if !trial.WentBack(g.dir, "0.9.9") {
		t.Fatal("not noted")
	}
}

// 0.9.8 resumes an AI that the owner paused on the desktop, and has no way to
// say so. The file stays, for the next release that looks for it.
func TestGoingBackSaysWhenThePauseIsLost(t *testing.T) {
	const lost = "does not keep that pause"
	g, _, refuse := onTrial(t)
	g.warnOfLostPause("0.9.8")
	if strings.Contains(said(g), lost) {
		t.Fatalf("nobody paused the AI: %s", said(g))
	}
	if err := config.DurableWrite(config.AIPausePath(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	g.warnOfLostPause(config.AIPauseSince)
	if strings.Contains(said(g), lost) {
		t.Fatalf("that release keeps the pause: %s", said(g))
	}
	*refuse = "daemon-reload"
	g.start(context.Background(), func(error) {})
	if strings.Contains(said(g), lost) {
		t.Fatalf("this release goes on, and keeps the pause: %s", said(g))
	}
	g.start(context.Background(), func(error) {})
	if !strings.Contains(said(g), "Agent v0.9.8 "+lost) {
		t.Fatalf("said %s", said(g))
	}
	if _, err := os.Lstat(config.AIPausePath()); err != nil {
		t.Fatal(err)
	}
}

func TestAWayBackThatFailsLeavesThisReleaseAsItWas(t *testing.T) {
	g, _, refuse := onTrial(t)
	if err := setRecovery(false); err != nil {
		t.Fatal(err)
	}
	before := saved(t)
	*refuse = "daemon-reload"
	g.start(context.Background(), func(error) { t.Fatal("ended this worker with nothing to take over") })
	if !strings.Contains(unit(t, g.bg), "go-0.9.9") || saved(t) != before || trial.WentBack(g.dir, "0.9.9") {
		t.Fatalf("%s\n%s", unit(t, g.bg), saved(t))
	}
	if !strings.Contains(said(g), "Could not go back") {
		t.Fatal(said(g))
	}
}

func TestAKeptReleaseThatDoesNotRunIsNotPutBack(t *testing.T) {
	g, calls, _ := onTrial(t)
	t.Setenv(keptVersion, "0.9.7")
	g.start(context.Background(), func(error) { t.Fatal("left") })
	if len(*calls) != 0 || !strings.Contains(said(g), "does not run any more") {
		t.Fatalf("%v\n%s", *calls, said(g))
	}
	if err := g.finish(context.Background()); err == nil || len(*calls) != 0 {
		t.Fatalf("%v %v", err, *calls)
	}
}

func TestOnMacAndWindowsADetachedProcessDoesIt(t *testing.T) {
	g, calls, _ := onTrial(t)
	var got []string
	original := startDetached
	t.Cleanup(func() { startDetached = original })
	startDetached = func(home, binary string, args ...string) error {
		got = append([]string{home}, args...)
		return errors.New("no more processes")
	}
	onMac := *g.bg
	onMac.Platform = "darwin"
	g.bg = &onMac
	g.start(context.Background(), func(error) { t.Fatal("this worker is ended from outside") })
	if !slices.Equal(got, []string{config.Home(), "--background", "--go-back"}) || len(*calls) != 0 {
		t.Fatalf("%v %v", got, *calls)
	}
	if !strings.Contains(said(g), "no more processes") {
		t.Fatal(said(g))
	}
	if o, err := Parse(got[1:]); err != nil || !o.GoBack {
		t.Fatal(o, err)
	}
	for _, args := range [][]string{{"--go-back"}, {"--background", "--go-back", "--safe"}, {"--go-back", "--stop"}} {
		if _, err := Parse(args); err == nil {
			t.Fatalf("%v must be refused", args)
		}
	}
}

func TestTheDetachedPartEndsThisReleaseFirst(t *testing.T) {
	g, _, _ := onTrial(t)
	this := startOldAgent(t, "0.9.9", true)
	// What a Windows supervisor that was ended by force leaves behind.
	left := filepath.Join(g.dir, "supervisor.lock")
	if err := os.Mkdir(left, 0o700); err != nil {
		t.Fatal(err)
	}
	recent := time.Now().Add(time.Second - lease.Stale)
	if err := os.Chtimes(left, recent, recent); err != nil {
		t.Fatal(err)
	}
	run := g.bg.Run
	g.bg.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "daemon-reload") {
			if lease.Active(g.dir, "execution") || lease.Active(g.dir, "supervisor") {
				t.Error("the release before starts while this one still holds a lease, and would end at once")
			}
			startOldAgent(t, "0.9.8", true)
		}
		return run(ctx, name, args...)
	}
	if err := g.finish(context.Background()); err != nil {
		t.Fatal(err)
	}
	this.mu.Lock()
	defer this.mu.Unlock()
	if this.stops != 1 || !strings.Contains(unit(t, g.bg), "go-0.9.8") || !enabled() {
		t.Fatalf("stopped %d times, recovery %v\n%s", this.stops, enabled(), unit(t, g.bg))
	}
}

func TestAReleaseThatConnectedMeanwhileStays(t *testing.T) {
	g, calls, _ := onTrial(t)
	if err := g.trial.Connected(); err != nil {
		t.Fatal(err)
	}
	g.trial = tryOut(g.dir, g.bg, g.log, "0.9.9", false)
	if err := g.finish(context.Background()); err == nil || len(*calls) != 0 {
		t.Fatalf("%v %v", err, *calls)
	}
}

func TestAReleaseThatOnlyStartsAndEndsGoesBackOnceTheServiceIsThere(t *testing.T) {
	g, _, _ := onTrial(t)
	up := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !up {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Origin = server.URL
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		if g.endsAtOnce(context.Background()) {
			t.Fatalf("start %d: the service cannot be reached, so nothing is known", i+1)
		}
	}
	up = true
	t.Setenv(keptVersion, "0.9.7")
	if g.endsAtOnce(context.Background()) || !strings.Contains(said(g), "does not run any more") {
		t.Fatalf("this release must carry on when the one before it does not run\n%s", said(g))
	}
	t.Setenv(keptVersion, "0.9.8")
	if !g.endsAtOnce(context.Background()) || !strings.Contains(unit(t, g.bg), "go-0.9.8") {
		t.Fatalf("%s\n%s", unit(t, g.bg), said(g))
	}
	if trial.Returned(g.dir, "0.9.8") != nil || trial.GaveWay(g.dir, "0.9.8") != "0.9.9" {
		t.Fatal("the release before must not find out about the network: this one crashed")
	}
}

// On macOS and Windows another process does it, and this worker waits for it.
func TestAReleaseThatEndsAtOnceCarriesOnWhenTheDetachedPartGivesUp(t *testing.T) {
	g, _, _ := onTrial(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer server.Close()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Origin = server.URL
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	onMac := *g.bg
	onMac.Platform = "darwin"
	g.bg = &onMac
	originalStart, originalTime := startDetached, detachedTakes
	t.Cleanup(func() { startDetached, detachedTakes = originalStart, originalTime })
	started := 0
	startDetached = func(string, string, ...string) error { started++; return nil }
	detachedTakes = 0
	for range 4 {
		if g.endsAtOnce(context.Background()) || started != 0 {
			t.Fatal("too early to go back")
		}
	}
	if g.endsAtOnce(context.Background()) || started != 1 {
		t.Fatalf("started %d times: nothing took this release's place, so it must carry on", started)
	}
	// The first thing the detached part does is to turn recovery off.
	startDetached, detachedTakes = func(string, string, ...string) error { return setRecovery(false) }, originalTime
	if !g.endsAtOnce(context.Background()) {
		t.Fatal("the release before is being put back, and this one stayed")
	}
}

func TestALaunchDoesNotBringBackAReleaseThatGaveWay(t *testing.T) {
	g, _, _ := onTrial(t)
	if err := g.trial.GoneBack(time.Now()); err != nil {
		t.Fatal(err)
	}
	running := startOldAgent(t, "0.9.8", true, map[string]any{"managedProcesses": 0})
	ctx, cancel := context.WithTimeout(context.Background(), launchSettleTimeout)
	defer cancel()
	err := Main(ctx, nil, "0.9.9", nil, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "npx remotearc@0.9.9 --force-update") {
		t.Fatal(err)
	}
	running.mu.Lock()
	defer running.mu.Unlock()
	if running.stops != 0 || !trial.WentBack(g.dir, "0.9.9") {
		t.Fatal("the release that works was stopped, or the next launch would do it")
	}
}

func TestOnlyTheServicesWorkerCanGoBack(t *testing.T) {
	g, _, _ := onTrial(t)
	if runtime.GOOS != "linux" { // the link and this program are one file
		t.Skip("needs hard links to be the same file")
	}
	if !g.inService() {
		t.Fatal("the service's own program")
	}
	g.trial = nil
	if g.inService() {
		t.Fatal("nothing to try out")
	}
}
