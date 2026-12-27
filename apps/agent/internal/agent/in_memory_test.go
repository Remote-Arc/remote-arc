package agent

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// memoryNetwork is a listener whose connections never leave this process.
type memoryNetwork struct {
	accept chan net.Conn
	closed chan struct{}
}

func (n *memoryNetwork) Accept() (net.Conn, error) {
	select {
	case conn := <-n.accept:
		return conn, nil
	case <-n.closed:
		return nil, net.ErrClosed
	}
}

func (n *memoryNetwork) Close() error   { close(n.closed); return nil }
func (n *memoryNetwork) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80} }

func (n *memoryNetwork) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	here, there := net.Pipe()
	select {
	case n.accept <- there:
		return here, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// live runs an Agent against relay until the scenario is over. Call it in a
// synctest bubble. Time then passes only while everything in it waits for time,
// so every rhythm has its real length, minutes take milliseconds, and a computer
// that stands still for a second in between changes nothing. No scenario here
// takes an hour of that time; one that never ends fails instead of waiting.
//
// It is the Agent of a paused computer, which connects as every other does and
// starts nothing that outlives the test. set can put another line under it.
func live(t *testing.T, relay http.Handler, background Background, over func() bool, set ...func(*Agent)) {
	t.Helper()
	ended, end := begin(t, relay, background, set...)
	defer end()
	for !over() {
		select {
		case err := <-ended:
			t.Fatal("the Agent ended before the scenario did: ", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// begin is live for a scenario in which the Agent may end by itself: ended gives
// why. end ends it, and must be called.
func begin(t *testing.T, relay http.Handler, background Background, set ...func(*Agent)) (ended <-chan error, end func()) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cfg := config.Config{DeviceID: "steady", DeviceToken: "private-token", Origin: "http://relay.invalid", Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	network := &memoryNetwork{accept: make(chan net.Conn), closed: make(chan struct{})}
	server := &http.Server{Handler: relay}
	served := make(chan error, 1)
	go func() { served <- server.Serve(network) }()

	a := NewWake(cfg, "test", nil)
	a.dial = network.dial
	a.Background = background
	a.Desktop = nil // a real screen would answer in real time, and hold this time still
	a.capacity = &capacityProbe{last: time.Now().Add(24 * time.Hour)}
	for _, set := range set {
		set(a)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Hour)
	done, gone := make(chan error, 1), make(chan struct{})
	go func() { defer close(gone); done <- a.Run(ctx) }()
	return done, func() { cancel(); <-gone; server.Close(); <-served }
}
