package agent

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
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
	a := New(saved, "test", false, nil)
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
	case <-time.After(10 * time.Second):
		t.Fatal("the Agent did not end")
	}
	return paused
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

func TestTheAgentSavesAPauseTheDiskRefusedBeforeItEnds(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	inTheWay := filepath.Join(config.AIPausePath(), "in the way")
	oneRun(t, func(a *Agent) {
		if err := os.MkdirAll(inTheWay, 0o700); err != nil {
			t.Fatal(err)
		}
		a.SetAIPaused(true)
		<-a.Desktop.PauseSaved()
		if _, err := os.Lstat(inTheWay); err != nil || !a.Desktop.AIPaused() {
			t.Fatalf("paused %v, the disk took it: %v", a.Desktop.AIPaused(), err)
		}
		if err := os.RemoveAll(config.AIPausePath()); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := os.Lstat(config.AIPausePath()); err != nil {
		t.Fatalf("the pause is lost with the Agent: %v", err)
	}
}
