package agent

import "context"

// heartbeat tells the Relay over HTTP, beside the connection, that this
// computer is there and whether its background recovery is on.
func (a *Agent) heartbeat(ctx context.Context) error {
	cfg := a.cfg()
	computer := a.computer(ctx)
	status := computer.background
	body := map[string]any{"background_process": a.BackgroundProcess}
	if !computer.backgroundAt.IsZero() {
		body["background_enabled"] = cfg.BackgroundEnabled != nil && *cfg.BackgroundEnabled && status.Enabled && status.Active
		body["background_service"] = status.Service
	}
	_, e := a.Client.Request(ctx, cfg.Origin, cfg.DeviceToken, "POST", "/api/device/heartbeat", body, nil)
	return e
}
