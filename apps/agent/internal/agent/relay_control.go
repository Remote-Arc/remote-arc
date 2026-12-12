package agent

import "time"

type relayControl struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	Action    string `json:"action"`
	JPEG      *bool  `json:"jpeg"`
	Now       int64  `json:"now"`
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
