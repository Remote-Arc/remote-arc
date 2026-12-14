package screensharing

import (
	"errors"
	"strings"
	"testing"
)

// TestOwnStopsWhereTheMacCannotOpenAnOwnSession: each way a server can
// fail to offer this account its own session ends the sign-in with a
// reason the Dashboard can show, before anything else is sent.
func TestOwnStopsWhereTheMacCannotOpenAnOwnSession(t *testing.T) {
	hello := func(m *fakeMac) {
		m.r, m.w = m.c, m.c
		m.send([]byte(appleVersion))
		m.recv(len(appleVersion))
	}
	for _, c := range []struct {
		name  string
		serve func(m *fakeMac)
		want  error
		text  string
	}{
		{"another RFB server", func(m *fakeMac) {
			m.r, m.w = m.c, m.c
			m.send([]byte("RFB 003.008\n"))
		}, ErrNoOwnSession, "not Apple's Screen Sharing"},
		{"no sign-in now", func(m *fakeMac) {
			hello(m)
			m.send(append(be.AppendUint32([]byte{0}, 9), "too many."...))
		}, ErrNoAccountSignIn, "too many."},
		{"no account sign-in", func(m *fakeMac) {
			hello(m)
			m.send([]byte{2, 1, 2})
		}, ErrNoAccountSignIn, ""},
		{"own session refused", func(m *fakeMac) {
			if m.greet("alice", "secret", true) {
				m.recv(202)
				m.send(append(be.AppendUint16(nil, 3), 0, 0, 5))
			}
		}, ErrOwnRefused, "status 5"},
		{"malformed session choice", func(m *fakeMac) {
			if m.greet("alice", "secret", true) {
				m.recv(202)
				m.send(be.AppendUint16(nil, 1))
			}
		}, nil, "malformed session choice"},
	} {
		t.Run(c.name, func(t *testing.T) {
			own, err, served := openPipe(t, c.serve, "alice", "secret", 0x04, 0x05)
			if own != nil || err == nil {
				t.Fatalf("opened: %v", err)
			}
			if c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("err %v, want %v", err, c.want)
			}
			if !strings.Contains(err.Error(), c.text) {
				t.Fatalf("err %v, want %q in it", err, c.text)
			}
			<-served
		})
	}
}
