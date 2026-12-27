package agent

import "time"

type relayControl struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	Action    string `json:"action"`
	JPEG      *bool  `json:"jpeg"`
	Now       int64  `json:"now"`
	// In a clock message: the Relay can hand calls over to a later connection,
	// and which ones it still waits for (device_calls.go).
	Handover int       `json:"handover"`
	Waiting  *[]string `json:"waiting"`
	// In an agent_process_ended_ack: which turn the Relay has heard of.
	Tag  string `json:"tag"`
	Turn int    `json:"turn"`
	// In agent_drafts: the runs of coding agents that a page shows now, and those of
	// them of which it shows the thoughts.
	Runs     []string `json:"runs"`
	Thoughts []string `json:"thoughts"`
}

// localDeadline moves a Relay deadline onto this computer's clock. An older
// Relay sends no clock message, and its deadline is then read as it is.
func localDeadline(expiresAt string, offsetMillis int64) string {
	deadline, err := time.Parse(time.RFC3339Nano, expiresAt)
	if expiresAt == "" || err != nil {
		return expiresAt
	}
	return deadline.Add(time.Duration(offsetMillis) * time.Millisecond).UTC().Format(time.RFC3339Nano)
}

// relaySignal handles the Relay's notices that carry no work and reports
// whether the message was one: a write approval waiting on this computer, its
// answer about a command that ended (process_ends.go), which coding agents' words
// it wants as they write them (codingagent/draft.go), and live_changed, a list
// the desktop app shows (approvals, secret requests, routines) that changed. The
// desktop app beside this Agent reloads when the count in the local status
// changes, instead of asking the Relay on a timer
// (apps/desktop/src/lib/live-signal.ts).
func (a *Agent) relaySignal(control relayControl) bool {
	switch control.Type {
	case "approval_pending":
		a.log("warn", ApprovalPendingLog)
		if a.ApprovalPending != nil {
			a.ApprovalPending()
		}
		return true
	case "agent_process_ended_ack":
		a.processEnds.answered(control.Tag, control.Turn)
		return true
	case "agent_drafts":
		a.Sessions.Follow(control.Runs, control.Thoughts)
		return true
	case "live_changed":
		a.mu.Lock()
		a.liveSequence++
		a.mu.Unlock()
		return true
	}
	return false
}
