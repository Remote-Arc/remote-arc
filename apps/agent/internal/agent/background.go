package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
)

// setBackground turns background recovery on or off for this account
// (set_background_agent, and setting a Mac up to come back after a restart
// in desktop_power.go). stopCurrent, only when turning it off, also stops
// this Agent once it has answered.
func (a *Agent) setBackground(ctx context.Context, enabled, stopCurrent bool) (map[string]any, error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	if stopCurrent && a.Stop == nil {
		return nil, errors.New("Current Agent cannot be stopped from this session.")
	}
	cfg := a.cfg()
	cfg.BackgroundEnabled = &enabled
	if stopCurrent {
		cfg.ExecutionPaused = false
	}
	if e := a.Save(cfg); e != nil {
		return nil, e
	}
	a.mu.Lock()
	a.Config = cfg
	a.mu.Unlock()
	var status service.Status
	var e error
	if enabled {
		status, e = a.Background.Enable(ctx)
	} else {
		e = a.Background.Disable(ctx)
		status = a.Background.Status(ctx)
	}
	if e != nil {
		return nil, e
	}
	a.state.know(status)
	if stopCurrent {
		// Acknowledge over the existing WebSocket before closing the
		// foreground OR background executor. Supervisor checks the persisted
		// disabled setting and will not resurrect the stopped worker.
		go func() { time.Sleep(750 * time.Millisecond); a.Stop() }()
	}
	b, _ := json.Marshal(status)
	m := map[string]any{}
	json.Unmarshal(b, &m)
	m["desired_enabled"] = enabled
	return m, nil
}

// backgroundOn reports whether background recovery is on and running.
func (a *Agent) backgroundOn(ctx context.Context) bool {
	cfg := a.cfg()
	if cfg.BackgroundEnabled == nil || !*cfg.BackgroundEnabled || a.Background == nil {
		return false
	}
	status := a.Background.Status(ctx)
	return status.Enabled && status.Active
}
