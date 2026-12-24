package agent

import (
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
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
	// late is how long the answer to a ping takes, by the connection's age.
	late func(age time.Duration) time.Duration
	// handsOver says whether the Relay can hand calls over, by connection.
	handsOver func(connection int) bool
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
		answer := func() error {
			return conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(time.Second))
		}
		if p.late == nil {
			return answer()
		}
		time.AfterFunc(p.late(time.Since(from)), func() { _ = answer() })
		return nil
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
			clock := map[string]any{"type": "clock", "now": time.Now().UnixMilli()}
			if p.handsOver != nil && p.handsOver(n) {
				clock["handover"] = 1
			}
			conn.WriteJSON(clock)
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
		return len(seen) > 2 || len(seen) == 2 && time.Since(seen[1].began) > age
	}
}

// A path that dies a minute into every connection. The first one is still
// watched in the usual rhythm, so it shows what a computer had before; the rest
// show the close one. The computer is reachable for clearly more of the time,
// and does not reconnect half as often again.
func TestAPathThatKeepsDyingIsNoticedSooner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The answer at 60 seconds still arrives, and the next one, at 70, does not.
		const works, rounds = 65 * time.Second, 8
		path := &dyingPath{onlyPings: true, works: func(int) time.Duration { return works }}
		live(t, path, fakeBackground{}, func() bool { return len(path.connections()) > rounds })
		seen := path.connections()
		for n := range rounds {
			want := 91 * time.Second
			if n == 0 {
				want = 136 * time.Second
			}
			next := seen[n+1]
			if cycle := next.began.Sub(seen[n].began); cycle.Round(time.Second) != want {
				t.Errorf("connection %d: %s until the next one, want %s", n, cycle, want)
			}
			if !next.reported.IsZero() && next.previous["reason"] != "no_answer" {
				t.Errorf("connection %d ended with %v, want no_answer", n, next.previous["reason"])
			}
		}
	})
}

// afterOneSilence is a path whose first connection is silent, so that the next
// one is watched closely. That one works.
func afterOneSilence(onlyPings bool) *dyingPath {
	return &dyingPath{onlyPings: onlyPings, works: func(connection int) time.Duration {
		if connection == 0 {
			return 0
		}
		return 24 * time.Hour
	}}
}

func holdsAfter(t *testing.T, held time.Duration) {
	t.Helper()
	usual := steadyAfter
	steadyAfter = held
	t.Cleanup(func() { steadyAfter = usual })
}

// One connection that holds is enough to go back to the usual rhythm, within
// that same connection.
func TestAConnectionThatHoldsBringsBackTheUsualRhythm(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		holdsAfter(t, 95*time.Second) // between two pings
		path := afterOneSilence(false)
		live(t, path, fakeBackground{}, path.lasts(300*time.Second))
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
		if closely != 9 || usually != 14 {
			t.Errorf("%d pings in the first 95 s and %d in the next 205 s, want 9, one every 10 s, and 14, one at once and then every 15 s", closely, usually)
		}
	})
}

// The usual rhythm returns between two pings, up to ten seconds after the last
// answer. The time allowed for the next one is still the short one, 30 seconds.
// The next ping is 15 seconds away, so if its answer then takes a while, that time
// runs out. The connection holds because that moment asks for an answer at once.
// Nothing but pings is answered here.
func TestTheReturnToTheUsualRhythmKeepsTheConnection(t *testing.T) {
	for after := 90 * time.Second; after <= 90*time.Second+closeRhythm.ping; after += time.Second {
		t.Run(after.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				holdsAfter(t, after)
				path := afterOneSilence(true)
				path.late = func(age time.Duration) time.Duration {
					if age < after {
						return 0
					}
					return 12 * time.Second
				}
				live(t, path, fakeBackground{}, path.lasts(300*time.Second))
				if seen := path.connections(); len(seen) != 2 {
					t.Errorf("the second connection was not kept: it ended after %s with %v", seen[2].began.Sub(seen[1].began), seen[2].previous)
				}
			})
		})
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
