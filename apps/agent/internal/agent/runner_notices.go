package agent

import "github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"

// runnerChanged carries no task details: the Dashboard reloads its lists
// through the Relay's normal requests.
var runnerChanged = map[string]string{"type": "runner_changed"}

// runnerNotices sends the browser runner's notices on one Relay connection:
// reminders that need the person (runner_attention, resent until the Relay
// acknowledges them) and, with runner_state_v1, runner_changed whenever what
// the Dashboard lists about this computer's browser tasks changes. Open
// Dashboards then reload those lists instead of asking this computer on a
// timer.
type runnerNotices struct {
	listed string
}

type runnerSource interface {
	PendingAttention() []browserrunner.Attention
	InventoryFingerprint() string
}

// flush runs once a second. A new connection starts from an empty list, so
// its first flush reports any open task, which may have changed while the
// connection was down.
func (r *runnerNotices) flush(browser *browserrunner.Manager, send func(any) error) error {
	if browser == nil {
		return nil
	}
	return r.flushFrom(browser, send)
}

func (r *runnerNotices) flushFrom(browser runnerSource, send func(any) error) error {
	for _, event := range browser.PendingAttention() {
		if e := send(event); e != nil {
			return e
		}
	}
	listed := browser.InventoryFingerprint()
	if listed == r.listed {
		return nil
	}
	if e := send(runnerChanged); e != nil {
		return e
	}
	r.listed = listed
	return nil
}
