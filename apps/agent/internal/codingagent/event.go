package codingagent

// Event is pushed to the Relay over the Agent's connection: the lines a
// session printed since From, and its exit once it has ended.
type Event struct {
	Type     string   `json:"type"`
	Session  string   `json:"session"`
	Tag      string   `json:"tag"`
	From     int      `json:"from"`
	Lines    []string `json:"lines"`
	Exited   bool     `json:"exited,omitempty"`
	ExitCode *int     `json:"exit_code,omitempty"`
	Stderr   string   `json:"stderr,omitempty"`
	// Unread are the messages that were not read by the last of these lines.
	Unread []string `json:"unread,omitempty"`
	// Draft goes out by itself, in place of all the others (draft.go).
	Draft *Draft `json:"-"`
}

// Message is what the Relay is sent.
func (e Event) Message() any {
	if e.Draft != nil {
		return e.Draft
	}
	return e
}
