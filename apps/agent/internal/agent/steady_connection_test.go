package agent

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// slowBackground answers after wait, as a Windows computer or a Linux without a
// working systemd does, and counts how many ask at once.
type slowBackground struct {
	fakeBackground
	wait          time.Duration
	asking, worst atomic.Int32
}

func (b *slowBackground) Status(context.Context) service.Status {
	if n := b.asking.Add(1); n > b.worst.Load() {
		b.worst.Store(n)
	}
	defer b.asking.Add(-1)
	time.Sleep(b.wait)
	return service.Status{Supported: true, Enabled: true, Active: true, Service: "test"}
}

// clockSpeed makes a minute of a connection's life pass in 1.2 seconds.
const clockSpeed = 50

func fastConnectionClock(t *testing.T) {
	usual, closer, steady, second, hello, wait := usualRhythm, closeRhythm, steadyAfter, aSecond, helloEvery, computerStateWait
	usualRhythm = rhythm{usual.ping / clockSpeed, usual.silence / clockSpeed}
	closeRhythm = rhythm{closer.ping / clockSpeed, closer.silence / clockSpeed}
	steadyAfter, aSecond, helloEvery, computerStateWait = steady/clockSpeed, second/clockSpeed, hello/clockSpeed, wait/clockSpeed
	t.Cleanup(func() {
		usualRhythm, closeRhythm, steadyAfter, aSecond, helloEvery, computerStateWait = usual, closer, steady, second, hello, wait
	})
}

// fakeRelay records the hellos of each connection. talk runs for each of them,
// and the connection ends when it returns false.
type fakeRelay struct {
	mu     sync.Mutex
	hellos [][]map[string]any
	talk   func(conn *websocket.Conn, connection int) bool
	silent bool
}

func (r *fakeRelay) devices() [][]map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]map[string]any{}, r.hellos...)
}

func (r *fakeRelay) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/agent" {
		w.WriteHeader(204)
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	if r.silent {
		conn.SetPingHandler(func(string) error { return nil })
	}
	r.mu.Lock()
	connection := len(r.hellos)
	r.hellos = append(r.hellos, nil)
	r.mu.Unlock()
	for {
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		if frame["type"] != "hello" {
			continue
		}
		r.mu.Lock()
		r.hellos[connection] = append(r.hellos[connection], frame["device"].(map[string]any))
		r.mu.Unlock()
		if !r.silent {
			conn.WriteJSON(map[string]any{"type": "clock", "now": time.Now().UnixMilli()})
		}
		if r.talk != nil && !r.talk(conn, connection) {
			return
		}
	}
}

func runAgainst(t *testing.T, relay *fakeRelay, background Background, duration time.Duration, until func() bool) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	server := httptest.NewServer(relay)
	defer server.Close()
	cfg := config.Config{DeviceID: "steady", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, nil)
	a.Background = background
	a.capacity = &capacityProbe{last: time.Now().Add(time.Hour)}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	for ctx.Err() == nil && (until == nil || !until()) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not stop")
	}
}

// A computer whose system commands take a minute used to lose its connection
// every two: the ping waited behind the report. It stays connected, asks its
// system one question at a time, and reports what it knows with its age.
func TestASlowComputerStaysConnected(t *testing.T) {
	fastConnectionClock(t)
	relay := &fakeRelay{}
	background := &slowBackground{wait: time.Minute / clockSpeed}
	runAgainst(t, relay, background, 5*usualRhythm.silence, nil)
	connections := relay.devices()
	if len(connections) != 1 {
		t.Fatalf("%d connections, want the first one kept", len(connections))
	}
	hellos := connections[0]
	if len(hellos) < 8 {
		t.Errorf("%d hellos in %s, want one every %s", len(hellos), 5*usualRhythm.silence, helloEvery)
	}
	if _, known := hellos[0]["supervisorActive"]; known {
		t.Error("the first hello claims a state nobody had learned yet")
	}
	if hellos[0]["supervisorChecking"] != true {
		t.Error("the first hello does not say that the state is still being learned")
	}
	last := hellos[len(hellos)-1]
	if last["supervisorActive"] != true || last["supervisorAgeSeconds"] == nil || last["supervisorChecking"] != false {
		t.Errorf("last hello: supervisorActive=%v, age=%v", last["supervisorActive"], last["supervisorAgeSeconds"])
	}
	if worst := background.worst.Load(); worst != 1 {
		t.Errorf("%d collections ran at once", worst)
	}
}

func TestTheNextConnectionReportsHowTheLastOneEnded(t *testing.T) {
	for _, c := range []struct {
		name, want string
		silent     bool
		talk       func(conn *websocket.Conn, connection int) bool
	}{
		{"closed with a code", "1012", false, func(conn *websocket.Conn, connection int) bool {
			if connection == 0 {
				conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1012, "restart"), time.Now().Add(time.Second))
			}
			return connection > 0
		}},
		{"broken off", "1006", false, func(_ *websocket.Conn, connection int) bool { return connection > 0 }},
		{"nothing comes back", "no_answer", true, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			fastConnectionClock(t)
			relay := &fakeRelay{talk: c.talk, silent: c.silent}
			second := func() bool { all := relay.devices(); return len(all) > 1 && len(all[1]) > 0 }
			runAgainst(t, relay, fakeBackground{}, 15*time.Second, second)
			if !second() {
				t.Fatal("no second connection")
			}
			connections := relay.devices()
			if previous := connections[0][0]["previousConnection"]; previous != nil {
				t.Errorf("the first connection reports an earlier one: %v", previous)
			}
			previous, _ := connections[1][0]["previousConnection"].(map[string]any)
			if previous["reason"] != c.want {
				t.Errorf("reason = %v, want %s", previous["reason"], c.want)
			}
		})
	}
}

func TestEndReasonsNameNoAddress(t *testing.T) {
	for want, err := range map[string]error{
		"clock_gap": errConnectionSignalGap,
		"no_answer": errNoAnswer,
		"4002":      &websocket.CloseError{Code: 4002, Text: "device signal stale"},
		"network":   &net.OpError{Op: "read", Err: errors.New("read tcp 10.0.0.1:5000: connection reset by peer")},
	} {
		if got := endReason(err); got != want {
			t.Errorf("endReason(%v) = %q, want %q", err, got, want)
		}
	}
}

func TestSilenceAndASleepAreToldApart(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	peer := newPeerSignal(func() time.Time { return now }, usualRhythm)
	start := now
	for _, c := range []struct {
		after time.Duration
		want  error
	}{
		{usualRhythm.silence, nil},
		{usualRhythm.silence + time.Second, errNoAnswer},
		{time.Hour, errConnectionSignalGap},
		{-time.Minute, errConnectionSignalGap},
	} {
		now = start.Add(c.after)
		if got := peer.lost(); !errors.Is(got, c.want) {
			t.Errorf("after %s: %v, want %v", c.after, got, c.want)
		}
	}
}

// Turning background recovery off is reported at once, also when a slow
// collection that began before still comes back with "on".
func TestAnOlderCollectionDoesNotUndoAChange(t *testing.T) {
	state := &computerState{}
	wait := computerStateWait
	computerStateWait = 10 * time.Millisecond
	defer func() { computerStateWait = wait }()
	release := make(chan struct{})
	collect := func() computerSample {
		<-release
		return computerSample{background: service.Status{Active: true}, backgroundAt: time.Now(), capacity: map[string]any{"new": true}}
	}
	if got := state.refresh(context.Background(), collect); !got.backgroundAt.IsZero() {
		t.Fatal("a collection under way was reported as done")
	}
	time.Sleep(time.Millisecond)
	state.know(service.Status{Active: false, Service: "changed"})
	close(release)
	<-state.ready()
	got := state.latest()
	if got.background.Active || got.background.Service != "changed" || got.capacity == nil {
		t.Fatalf("latest = %+v, want the change kept and the new load", got)
	}
}
