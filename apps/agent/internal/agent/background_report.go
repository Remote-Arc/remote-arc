package agent

import "time"

// backgroundReportGap is the shortest time between two hellos sent because the
// number of background commands changed. Tests shorten it.
var backgroundReportGap = 5 * time.Second

// backgroundReport decides when a change in this computer's background
// commands is reported at once rather than with the next 30-second hello. The
// Relay counts them against the account's plan, so a command that ended on its
// own frees its place within seconds instead of half a minute.
type backgroundReport struct {
	sent   int
	sentAt time.Time
}

// due is true when running differs from the count last sent and that hello is
// at least backgroundReportGap old.
func (r *backgroundReport) due(running int, now time.Time) bool {
	return running != r.sent && now.Sub(r.sentAt) >= backgroundReportGap
}

// mark records a hello sent at now. Count before the hello is built: a change
// while it is built then differs from sent and is reported again.
func (r *backgroundReport) mark(running int, now time.Time) {
	r.sent, r.sentAt = running, now
}

// backgroundRunning is how many background commands run now, the count each
// hello reports (fleetCapacity).
func (a *Agent) backgroundRunning() int {
	if a.Core == nil || a.Core.Processes == nil {
		return 0
	}
	return a.Core.Processes.BackgroundCount()
}
