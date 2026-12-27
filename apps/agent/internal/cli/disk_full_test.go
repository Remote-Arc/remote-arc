package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/diskspace"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

func TestServiceAgentRotatesItsLogsAndKeepsAReserveBeforeTakingExecution(t *testing.T) {
	log := supervisorFixture(t)
	dir := filepath.Join(config.Dir(), "agent")
	big := filepath.Join(log.Dir, "agent.log")
	if err := os.MkdirAll(log.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(big, make([]byte, diskspace.LogLimit+1), 0600); err != nil {
		t.Fatal(err)
	}
	owned, err := acquireExecution(context.Background(), true, dir, log)
	if err != nil || owned == nil {
		t.Fatalf("lease %v %v", owned, err)
	}
	defer owned.Release()
	if _, err := os.Stat(big + ".1"); err != nil {
		t.Fatal("a service Agent did not rotate its large log")
	}
	if !diskspace.FreeReserve(dir) {
		t.Fatal("a service Agent kept no reserve")
	}

	// An Agent run in a terminal leaves the service logs alone.
	other, err := acquireExecution(context.Background(), false, t.TempDir(), log)
	if err != nil || other == nil {
		t.Fatal(err)
	}
	other.Release()
}

func TestTheControlServerStartsThroughTheDiskFullWait(t *testing.T) {
	log := supervisorFixture(t)
	local, err := startControl(context.Background(), log, "test", func() any { return map[string]any{} }, func(bool) {}, func(bool) {})
	if err != nil {
		t.Fatal(err)
	}
	local.Close()
}

func TestADiskFullWaitTellsThePersonWhatToDo(t *testing.T) {
	var out bytes.Buffer
	diskFullWait(&journal.Journal{Dir: t.TempDir(), Output: &out})(5 * time.Second)
	if !strings.Contains(out.String(), "The disk is full") || !strings.Contains(out.String(), "5s") {
		t.Fatalf("message %q", out.String())
	}
}
