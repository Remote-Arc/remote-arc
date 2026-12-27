package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// alexsComputer is a computer whose home folder has its owner's name.
func alexsComputer(t *testing.T) (home string) {
	t.Helper()
	home = filepath.Join(t.TempDir(), "alex")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	return home
}

// namesNoFile fails when the log names one of files, the home folder or its
// owner. Its lines have to say each of what, so that they were written at all.
func namesNoFile(t *testing.T, log string, what []string, files ...string) {
	t.Helper()
	for _, line := range what {
		if !strings.Contains(log, line) {
			t.Errorf("the log does not say %q:\n%s", line, log)
		}
	}
	for _, name := range append(files, "alex", config.Home()) {
		if strings.Contains(log, name) {
			t.Fatalf("the log names %q:\n%s", name, log)
		}
	}
}

// The last lines of the log reach the owner's Dashboard, and
// docs/agent-data-flow.md says that no argument is in them.
func TestTheLogNamesNoFileWhenOneIsInTheWay(t *testing.T) {
	home := alexsComputer(t)
	dir := filepath.Join(config.Dir(), "agent")
	onTrial, err := trial.Begin(dir, "0.9.9", false)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, "release-trials.json")
	if err := errors.Join(os.Remove(record), os.Mkdir(record, 0o700)); err != nil {
		t.Fatal(err)
	}
	checked := make(chan struct{})
	a := &Agent{
		Version: "0.9.9", BackgroundProcess: true, Trial: onTrial,
		Journal: &journal.Journal{Dir: filepath.Join(config.Dir(), "logs")},
		GoBack:  func() {},
		Client:  NewClient(),
		// No system has a file name of this length, so looking for it is an error.
		Updater: &Updater{Home: filepath.Join(home, strings.Repeat("long", 100))},
		Background: &pruneTestBackground{
			status:  service.Status{Enabled: true, Active: true, Engine: "go", Version: "0.9.9"},
			checked: checked,
		},
	}
	trialClock := trialNow
	t.Cleanup(func() { trialNow = trialClock })
	trialNow = func() time.Time { return trialClock().Add(time.Hour) }
	a.couldNotConnect(context.Background(), "http://127.0.0.1:1")
	a.firstWord(&peerSignal{})
	newUpdaterFor(a, "darwin").Restart(filepath.Join(home, "no-such-program"))
	log := ""
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !strings.Contains(log, "clean up"); time.Sleep(10 * time.Millisecond) {
		_, log = a.Journal.Read(nil) // the clean-up is not waited for
	}
	namesNoFile(t, log, []string{
		"Could not note that this release did not connect: ",
		"Could not note that this release has connected: ",
		"Could not start the updated Agent: ",
		"Could not clean up every superseded Agent release: ",
	}, "release-trials", "no-such-program", "longlong")
}

func TestTheLogNamesNoFileWhenAPauseCannotBeSaved(t *testing.T) {
	alexsComputer(t)
	endWait(t, 50*time.Millisecond)
	var agent *Agent
	var accept func()
	oneRun(t, func(a *Agent) { agent, accept = a, refusedPause(t, a) })
	namesNoFile(t, logged(t), []string{
		"could not save yet whether the AI is paused",
		"stopped before this computer could save whether the AI is paused",
	}, filepath.Base(config.AIPausePath()))
	// It is still being tried, and the folder of this test goes away.
	accept()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := agent.Desktop.SavePause(ctx); err != nil {
		t.Fatal(err)
	}
}
