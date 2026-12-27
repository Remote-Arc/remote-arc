package cli

import (
	"context"
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/agent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// stop is --stop: it turns background recovery off and ends the Agent that
// runs. reset forgets the pairing as well.
func stop(ctx context.Context, dir string, bg *service.Controller, reset bool) error {
	if lease.Active(dir, "execution") {
		status, err := control.Request(ctx, dir, "GET", "/status")
		if err != nil || status["engine"] != "go" {
			return errNoAnswer
		}
	}
	if c, err := config.Load(); err == nil {
		off := false
		c.BackgroundEnabled = &off
		c.ExecutionPaused = false
		if err = config.Save(c); err != nil {
			return err
		}
	}
	_ = bg.Disable(ctx)
	if lease.Active(dir, "execution") {
		if _, err := control.Request(ctx, dir, "POST", "/stop"); err != nil {
			return err
		}
	}
	deadline := time.Now().Add(15 * time.Second)
	for lease.Active(dir, "execution") {
		if time.Now().After(deadline) {
			return errors.New("Go agent is still draining operations; pairing has been preserved.")
		}
		if e := wait(ctx, 100*time.Millisecond); e != nil {
			return e
		}
	}
	bg.StopSupervision(ctx)
	// An Agent that ended without a word may have left some.
	execution.StopLeftCommands(agent.CommandsDir())
	if reset {
		return config.Reset()
	}
	return nil
}
