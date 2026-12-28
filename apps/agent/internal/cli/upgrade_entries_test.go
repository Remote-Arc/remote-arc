package cli

import (
	"slices"
	"testing"
)

// What `launchctl list` said on a Mac whose desktop app had updated itself and
// was open: the Agent's service, and the app's window under a name of its own.
func TestAnOpenAppIsNoEntryThatStartsAnAgent(t *testing.T) {
	const (
		head    = "PID\tStatus\tLabel\n"
		service = "9215\t0\tapp.remotearc.agent"
		window  = "9170\t0\tapplication.app.remotearc.desktop.12887904281.12887904303.3F2504E0-4F89-41D3-9A0C-0305E82C3301"
		others  = "-\t0\tcom.apple.Finder\n512\t0\tapplication.com.apple.Terminal.1.2\n"
		second  = "-\t0\tapp.remotearc.desktop"
		renamed = "-\t0\tRemote Arc"
		agent   = "77\t0\tapplication.app.remotearc.agent.1.2"
	)
	for _, c := range []struct {
		what, system, list string
		want               []string
	}{
		{"the service and the open app", "darwin", head + service + "\n" + others + window + "\n", []string{service}},
		{"a second one that starts with the system", "darwin", head + service + "\n" + window + "\n" + second + "\n", []string{service, second}},
		{"one named after the app", "darwin", service + "\n" + renamed + "\n", []string{service, renamed}},
		{"an Agent opened as an app", "darwin", service + "\n" + agent + "\n", []string{service, agent}},
		{"only the open app", "darwin", head + window + "\n", []string{}},
		{"another system has no such names", "linux", window + "\n", []string{window}},
	} {
		if got := entriesOfAnAgent(c.system, c.list); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q and not %q", c.what, got, c.want)
		}
	}
}
