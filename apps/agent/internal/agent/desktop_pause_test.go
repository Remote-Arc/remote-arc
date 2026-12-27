package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// oneRun starts an Agent on the computer that REMOTEARC_HOME is, lets the owner
// do something in it and ends it. It says whether the AI was paused when the
// Agent was about to connect, which is before any AI can call.
func oneRun(t *testing.T, owner func(a *Agent)) (paused bool) {
	t.Helper()
	saved := config.Config{DeviceID: "fixture", DeviceToken: "token", Origin: "http://127.0.0.1:1", Mode: "managed"} // nothing listens there
	if err := config.Save(saved); err != nil {
		t.Fatal(err)
	}
	a := New(saved, "test", false, &journal.Journal{Dir: filepath.Join(config.Dir(), "log")})
	a.Desktop = desktop.NewOn(&ownerScreen{})
	connecting := make(chan bool, 1)
	var once sync.Once
	a.Load = func() (config.Config, error) {
		once.Do(func() { connecting <- a.Desktop.AIPaused() })
		return config.Load()
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- a.Run(ctx) }()
	select {
	case paused = <-connecting:
	case <-time.After(10 * time.Second):
		t.Fatal("the Agent did not start")
	}
	owner(a)
	cancel()
	select {
	case <-ended:
	case <-time.After(desktopReleaseWait + 10*time.Second):
		t.Fatal("the Agent did not end")
	}
	a.Journal.Settle()
	return paused
}

// logged is what the Agent of the last oneRun wrote in its log.
func logged(t *testing.T) string {
	t.Helper()
	written, err := os.ReadFile(filepath.Join(config.Dir(), "log", "events.log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(written)
}

func TestARestartDoesNotResumeTheAI(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	nothing := func(*Agent) {}
	fromLiveDesktop := func(action string) func(*Agent) {
		return func(a *Agent) { a.desktopMessage("desktop_ai", []byte(`{"action":"`+action+`"}`)) }
	}
	fromTheMenu := func(paused bool) func(*Agent) {
		return func(a *Agent) { a.SetAIPaused(paused); <-a.Desktop.PauseSaved() }
	}
	for _, step := range []struct {
		name   string
		paused bool
		owner  func(*Agent)
	}{
		{"nobody paused it", false, fromLiveDesktop("pause")},
		{"after a pause in Live Desktop", true, nothing},
		{"after one more restart", true, func(a *Agent) { fromLiveDesktop("resume")(a); <-a.Desktop.ResumeAI() }},
		{"after a resume in Live Desktop", false, fromTheMenu(true)},
		{"after a pause in the desktop app's menu", true, func(a *Agent) { fromTheMenu(false)(a); <-a.Desktop.ResumeAI() }},
		{"after a resume there", false, nothing},
	} {
		if got := oneRun(t, step.owner); got != step.paused {
			t.Fatalf("%s: paused %v at the start of the Agent", step.name, got)
		}
	}
}

// refusedPause pauses the AI while a folder is where the mark goes, so that the
// disk does not take it. It returns what lets the disk take it.
func refusedPause(t *testing.T, a *Agent) (accept func()) {
	t.Helper()
	inTheWay := filepath.Join(config.AIPausePath(), "in the way")
	if err := os.MkdirAll(inTheWay, 0o700); err != nil {
		t.Fatal(err)
	}
	a.SetAIPaused(true)
	<-a.Desktop.PauseSaved()
	if _, err := os.Lstat(inTheWay); err != nil || !a.Desktop.AIPaused() {
		t.Fatalf("paused %v, the disk took it: %v", a.Desktop.AIPaused(), err)
	}
	accept = func() {
		if err := os.RemoveAll(config.AIPausePath()); err != nil {
			t.Error(err)
		}
	}
	// The Agent can end while a try is still going on, and Windows does not
	// delete the folder of the test under it. Once the disk has the pause, no
	// try writes any more.
	t.Cleanup(func() {
		accept()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.Desktop.SavePause(ctx); err != nil {
			t.Errorf("a try to save the pause may still be going on: %v", err)
		}
	})
	return accept
}

// endWait sets how long the Agent may take at its end.
func endWait(t *testing.T, wait time.Duration) {
	t.Helper()
	usual := desktopReleaseWait
	desktopReleaseWait = wait
	t.Cleanup(func() { desktopReleaseWait = usual })
}

func TestTheAgentSavesAPauseTheDiskRefusedBeforeItEnds(t *testing.T) {
	for name, after := range map[string]time.Duration{
		"the disk takes it before the end": 0,
		// Such as a folder that is deleted and still open in another program.
		"the disk takes it a little later": 500 * time.Millisecond,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			endWait(t, time.Minute) // how long it may take is another test
			accepted := make(chan struct{})
			oneRun(t, func(a *Agent) {
				accept := refusedPause(t, a)
				if after == 0 {
					accept()
					close(accepted)
					return
				}
				time.AfterFunc(after, func() { defer close(accepted); accept() })
			})
			<-accepted
			if info, err := os.Lstat(config.AIPausePath()); err != nil || info.IsDir() {
				t.Fatalf("the pause is lost with the Agent: %v\n%s", err, logged(t))
			}
		})
	}
}

func TestADiskThatTakesNoPauseDoesNotKeepTheAgentFromEnding(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	endWait(t, 50*time.Millisecond)
	oneRun(t, func(a *Agent) { refusedPause(t, a) })
	if log := logged(t); !strings.Contains(log, "stopped before this computer could save whether the AI is paused, so it is no longer paused after the Agent restarts") {
		t.Fatalf("the log does not say that the pause is lost:\n%s", log)
	}
}
