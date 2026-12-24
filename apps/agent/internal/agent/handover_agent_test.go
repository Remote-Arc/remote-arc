package agent

import (
	"bufio"
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// TestHandoverAgent is the Agent of apps/relay/scripts/call-handover-agent-test.ts,
// which cuts its line to a real registry. It is a program of its own there: the
// whole Agent as it runs on a computer, with a folder of its own and without the
// parts that a computer has only one of (its service, its lease, its local port).
// It ends by itself when its input closes, and can be killed at any moment. A line
// such as "10m" on its input sets its clock that far ahead: what a changed system
// time does to an Agent, without changing the time of the computer it runs on.
func TestHandoverAgent(t *testing.T) {
	origin := os.Getenv("HANDOVER_ORIGIN")
	if origin == "" {
		t.Skip("runs from call-handover-agent-test.ts")
	}
	off := false
	cfg := config.Config{DeviceID: "pc", DeviceToken: "private-token", Origin: origin, Mode: "managed", BackgroundEnabled: &off}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, nil)
	a.Background = &fakeBackground{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ahead atomic.Int64
	a.wallClock = func() time.Time { return time.Now().Round(0).Add(time.Duration(ahead.Load())) }
	go func() {
		for lines := bufio.NewScanner(os.Stdin); lines.Scan(); {
			if jump, err := time.ParseDuration(lines.Text()); err == nil {
				ahead.Store(int64(jump))
			}
		}
		cancel()
	}()
	if err := a.Run(ctx); ctx.Err() == nil {
		t.Fatal(err)
	}
}
