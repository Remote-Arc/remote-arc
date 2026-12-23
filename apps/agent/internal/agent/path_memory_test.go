package agent

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// dyingPath is a way to the Relay that works for a while after each connection
// is made and then delivers nothing more, as some proxies and security programs
// do. works says for how long, by connection, from the Agent's first report on:
// it pings from then, and a slow computer needs a while to write that report.
type dyingPath struct {
	works func(connection int) time.Duration
	// onlyPings leaves every hello but the first unanswered, so nothing but the
	// pings keeps a connection: a slow computer's hellos can be far apart.
	onlyPings bool
	mu        sync.Mutex
	seen      []pathConnection
}

type pathConnection struct {
	began    time.Time
	reported time.Time      // when its first report arrived
	previous map[string]any // what it reported about the connection before it
	pings    []time.Time
}

func (p *dyingPath) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/agent" {
		w.WriteHeader(204)
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	p.mu.Lock()
	n, from := len(p.seen), time.Now()
	p.seen = append(p.seen, pathConnection{began: from})
	p.mu.Unlock()
	dead := func() bool { return time.Since(from) >= p.works(n) }
	conn.SetPingHandler(func(data string) error {
		p.mu.Lock()
		p.seen[n].pings = append(p.seen[n].pings, time.Now())
		p.mu.Unlock()
		if dead() {
			return nil
		}
		return conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(time.Second))
	})
	for {
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		if frame["type"] != "hello" {
			continue
		}
		p.mu.Lock()
		first := p.seen[n].reported.IsZero()
		if first {
			from = time.Now()
			p.seen[n].reported = from
		}
		p.seen[n].previous, _ = frame["device"].(map[string]any)["previousConnection"].(map[string]any)
		p.mu.Unlock()
		if !dead() && (first || !p.onlyPings) {
			conn.WriteJSON(map[string]any{"type": "clock", "now": time.Now().UnixMilli()})
		}
	}
}

func (p *dyingPath) connections() []pathConnection {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := slices.Clone(p.seen)
	for i := range seen {
		seen[i].pings = slices.Clone(seen[i].pings)
	}
	return seen
}

// lasts is reached when the second connection is this old, or another was made.
func (p *dyingPath) lasts(age time.Duration) func() bool {
	return func() bool {
		seen := p.connections()
		return len(seen) > 2 || len(seen) == 2 && time.Since(seen[1].began) > age/clockSpeed
	}
}

func runOver(t *testing.T, path *dyingPath, until func() bool) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	server := httptest.NewServer(path)
	defer server.Close()
	cfg := config.Config{DeviceID: "restless", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, nil)
	a.Background = fakeBackground{}
	a.capacity = &capacityProbe{last: time.Now().Add(time.Hour)}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	for ctx.Err() == nil && !until() {
		time.Sleep(5 * time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Error("the scenario did not finish")
	}
	cancel()
	<-done
}

// A path that dies a minute into every connection. The first one is still
// watched in the usual rhythm, so it shows what a computer had before; the rest
// show the close one. The computer is reachable for clearly more of the time,
// and does not reconnect half as often again.
func TestAPathThatKeepsDyingIsNoticedSooner(t *testing.T) {
	fastConnectionClock(t)
	// Only the first report of each connection: how long one takes to write
	// depends on the computer, and one that is under way holds up the reconnect.
	helloEvery = time.Hour
	// The answer at 60 seconds still arrives, and the next one, at 70, does not.
	// Halfway between them, so that neither is decided by a slow computer.
	const works = 65 * time.Second
	// From a connection's first report to the next connection. The first Agent
	// shows the later rounds, each one its first, and the middle ones count.
	var first, later []float64
	cut := 0
	for len(first) < 5 || len(later) < 7 {
		path := &dyingPath{works: func(int) time.Duration { return works / clockSpeed }}
		connections := 2 + max(0, 7-len(later))
		runOver(t, path, func() bool { return len(path.connections()) >= connections })
		seen := path.connections()
		for n := range len(seen) - 1 {
			// The Agent gave up while the path still worked: the computer stood still
			// for 0.6 seconds, 30 on this clock. That says nothing about the path, so
			// another round takes its place. An Agent that does it by itself fails.
			lasted := seen[n+1].began.Sub(seen[n].reported)
			if seen[n].reported.IsZero() || lasted < works/clockSpeed {
				if cut++; cut > 8 {
					t.Fatalf("given up %d times while the path worked", cut)
				}
				continue
			}
			if n == 0 {
				first = append(first, lasted.Seconds()*clockSpeed)
			} else {
				later = append(later, lasted.Seconds()*clockSpeed)
			}
			if next := seen[n+1]; !next.reported.IsZero() && next.previous["reason"] != "no_answer" {
				t.Errorf("connection %d: reason %v", n+1, next.previous["reason"])
			}
		}
		if t.Failed() {
			return
		}
	}
	middle := func(rounds []float64) float64 {
		slices.Sort(rounds)
		return rounds[len(rounds)/2]
	}
	before, after := middle(first), middle(later)
	perHour := func(cycle float64) float64 { return 3600 / cycle }
	online := func(cycle float64) float64 { return 100 * works.Seconds() / cycle }
	t.Logf("before: a cycle of %.0f s, %.1f reconnects an hour, reachable %.0f%% of the time", before, perHour(before), online(before))
	t.Logf("after:  a cycle of %.0f s, %.1f reconnects an hour, reachable %.0f%% of the time", after, perHour(after), online(after))
	t.Logf("rounds: %.0f, then %.0f; %d left out", first, later, cut)
	if math.Abs(before-136) > 8 || math.Abs(after-91) > 8 {
		t.Errorf("cycles of %.0f and %.0f s, want about 136 and 91", before, after)
	}
	if growth := perHour(after) / perHour(before); growth > 1.55 {
		t.Errorf("%.2f times the reconnects", growth)
	}
}

// One connection that holds is enough to go back to the usual rhythm, within
// that same connection.
func TestAConnectionThatHoldsBringsBackTheUsualRhythm(t *testing.T) {
	fastConnectionClock(t)
	steadyAfter = 95 * time.Second / clockSpeed // between two pings
	path := &dyingPath{works: func(connection int) time.Duration {
		if connection == 0 {
			return 0
		}
		return time.Hour
	}}
	runOver(t, path, path.lasts(300*time.Second))
	seen := path.connections()
	if len(seen) != 2 {
		t.Fatalf("%d connections, want the second one kept", len(seen))
	}
	var closely, usually int
	for _, at := range seen[1].pings {
		if at.Sub(seen[1].reported) < steadyAfter {
			closely++
		} else {
			usually++
		}
	}
	if closely < 8 || closely > 10 {
		t.Errorf("%d pings in the first 95 s, want one every 10", closely)
	}
	if usually < 12 || usually > 15 { // the close rhythm would send 21
		t.Errorf("%d pings in the next 205 s, want one at once and then every 15", usually)
	}
}

// The usual rhythm returns between two pings, when the time allowed for the next
// answer is still the short one. Nothing but pings is answered here, so the
// connection holds only if that moment asks for an answer at once.
func TestTheReturnToTheUsualRhythmKeepsTheConnection(t *testing.T) {
	fastConnectionClock(t)
	steadyAfter = 98 * time.Second / clockSpeed
	path := &dyingPath{onlyPings: true, works: func(connection int) time.Duration {
		if connection == 0 {
			return 0
		}
		return time.Hour
	}}
	runOver(t, path, path.lasts(300*time.Second))
	if seen := path.connections(); len(seen) != 2 {
		t.Errorf("%d connections, want the second one kept: it ended with %v", len(seen), seen[len(seen)-1].previous)
	}
}

func TestWaitsBetweenConnections(t *testing.T) {
	silent := func(answered int) connectionEnd {
		watch := closeRhythm.silence
		return connectionEnd{reason: "no_answer", answered: time.Duration(answered) * time.Second, lasted: time.Duration(answered)*time.Second + watch}
	}
	for _, c := range []struct {
		name string
		ends []connectionEnd
		want []int // seconds
	}{
		// The usual rhythm takes 76 seconds from one connection to the next here.
		// So does the close one in the end: what it answered, 30 of silence, the wait.
		{"dies at once, again and again", []connectionEnd{silent(0), silent(0), silent(0), silent(0), silent(0), silent(0), silent(10), silent(20)}, []int{2, 4, 8, 16, 32, 46, 36, 26}},
		{"dies within the minute", []connectionEnd{silent(30), silent(50)}, []int{12, 12}},
		{"works for a minute or more", []connectionEnd{silent(60), silent(600)}, []int{1, 1}},
		{"a better connection starts the count again", []connectionEnd{silent(0), silent(0), silent(60), silent(0)}, []int{2, 4, 1, 2}},
		{"closed by the Relay", []connectionEnd{{reason: "1012", lasted: time.Hour}, {reason: "1006", lasted: time.Minute}}, []int{1, 1}},
		{"closed at once by the Relay", []connectionEnd{{reason: "1006"}, {reason: "1006"}, {reason: "1006"}}, []int{1, 2, 4}},
	} {
		var path pathMemory
		for i, end := range c.ends {
			path.ended(end)
			if got := path.wait(); got != time.Duration(c.want[i])*time.Second {
				t.Errorf("%s: wait %d is %s, want %ds", c.name, i+1, got, c.want[i])
			}
		}
	}
	// Whenever a path dies, the close rhythm makes at most half as many
	// connections again as the usual one, and never leaves the computer
	// reachable for less of the time.
	for dies := 1; dies < 600; dies++ {
		var path pathMemory
		usual := dies/30*30 + 76
		answered := dies / 10 * 10
		var closely int
		for range 8 {
			path.ended(silent(answered))
			closely = answered + 30 + int(path.wait()/time.Second)
		}
		if closely > usual || 3*closely < 2*usual {
			t.Errorf("a path that dies after %d s: a cycle of %d s, %d in the usual rhythm", dies, closely, usual)
		}
	}
	// Attempts that do not connect at all double the wait up to 30 seconds.
	var path pathMemory
	for _, want := range []int{1, 2, 4, 8, 16, 30, 30} {
		if got := path.wait(); got != time.Duration(want)*time.Second {
			t.Errorf("after a failed attempt: %s, want %ds", got, want)
		}
	}
}

func TestOnlySilenceTightensTheRhythm(t *testing.T) {
	var path pathMemory
	for _, reason := range []string{"1006", "1012", "clock_gap", "network"} {
		path.ended(connectionEnd{reason: reason, lasted: time.Minute})
		if path.rhythm() != usualRhythm {
			t.Errorf("%s changed the rhythm", reason)
		}
	}
	path.ended(connectionEnd{reason: "no_answer", lasted: 75 * time.Second})
	if path.rhythm() != closeRhythm {
		t.Error("a silence did not change the rhythm")
	}
	path.ended(connectionEnd{reason: "1006", lasted: time.Minute})
	if path.rhythm() != closeRhythm {
		t.Error("the rhythm went back before a connection held")
	}
	path.held()
	if path.rhythm() != usualRhythm {
		t.Error("the rhythm stayed after a connection held")
	}
}

func TestTheReportSaysHowLongThePathAnswered(t *testing.T) {
	end := connectionEnd{reason: "no_answer", lasted: 98 * time.Second, answered: 69900 * time.Millisecond}
	report := end.report()
	if report["answeredSeconds"] != 60 || report["seconds"] != 98 {
		t.Errorf("report = %v", report)
	}
}
