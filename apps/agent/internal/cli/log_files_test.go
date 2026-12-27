package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The last lines of the log reach the owner's Dashboard, and
// docs/agent-data-flow.md says that no argument is in them.
func TestTheLogNamesNoFileWhenAReleaseCannotGoBack(t *testing.T) {
	g, _, _ := onTrial(t)
	usual := g.bg.Run
	g.bg.Run = func(ctx context.Context, name string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "daemon-reload") {
			return "", errors.New("systemctl: " + filepath.Join(config.Home(), "unit") + " is masked")
		}
		return usual(ctx, name, args...)
	}
	g.start(context.Background(), func() { t.Fatal("ended this worker with nothing to take over") })
	g.bg.Run = usual

	record := filepath.Join(g.dir, "release-trials.json")
	if err := errors.Join(os.Remove(record), os.Mkdir(record, 0o700)); err != nil {
		t.Fatal(err)
	}
	if g.endsAtOnce(context.Background()) {
		t.Fatal("went back without a record")
	}
	if tryOut(g.dir, g.bg, g.log, "0.9.9", false) != nil {
		t.Fatal("a trial without a record")
	}
	before, err := releaseBefore(g.dir, g.bg)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.putBack(context.Background(), before); err != nil {
		t.Fatal(err)
	}
	log := said(g)
	for _, line := range []string{
		"Could not go back to the release before: ",
		"Could not note that this release has started: ",
		"This update cannot be taken back by itself: ",
		"Could not note that Agent v0.9.9 was taken back: ",
	} {
		if !strings.Contains(log, line) {
			t.Errorf("the log does not say %q:\n%s", line, log)
		}
	}
	for _, name := range []string{config.Home(), "release-trials"} {
		if strings.Contains(log, name) {
			t.Errorf("the log names %q:\n%s", name, log)
		}
	}
}
