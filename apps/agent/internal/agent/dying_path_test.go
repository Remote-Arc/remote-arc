package agent

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/netway"
)

func always(int) bool { return true }

// lasting is a path on which every connection works for so long, with a Relay
// that can hand calls over.
func lasting(works time.Duration) *dyingPath {
	return &dyingPath{handsOver: always, works: func(int) time.Duration { return works }}
}

// after runs an Agent on path for so long, and returns its connections. After 15
// minutes the Agent would look for a service that is not here.
func after(t *testing.T, path *dyingPath, long time.Duration, set ...func(*Agent)) []pathConnection {
	t.Helper()
	began := time.Now()
	live(t, path, fakeBackground{}, func() bool { return time.Since(began) >= long }, set...)
	return path.connections()
}

// everyPing is the shortest time between two pings of a connection.
func everyPing(c pathConnection) time.Duration {
	least := time.Hour
	for i := 1; i < len(c.pings); i++ {
		least = min(least, c.pings[i].Sub(c.pings[i-1]))
	}
	return least.Round(100 * time.Millisecond)
}

// Every connection dies after 20 seconds. The first two are given up as before.
// From then on the computer is back within about ten seconds of silence; after
// ten connections it takes a little longer, and never makes more than two a minute.
func TestAPathThatKeepsDyingIsLeftSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seen := after(t, lasting(20*time.Second), 14*time.Minute)
		if len(seen) < 22 {
			t.Fatalf("%d connections in 14 minutes", len(seen))
		}
		for n := range len(seen) - 1 {
			cycle, reason := seen[n+1].began.Sub(seen[n].began).Round(time.Second), seen[n+1].previous["reason"]
			least, most, ping := 28*time.Second, 32*time.Second, dyingRhythm.ping
			switch {
			case n == 0:
				least, most, ping = 90*time.Second, 98*time.Second, usualRhythm.ping
			case n == 1:
				least, most, ping = 41*time.Second, 51*time.Second, closeRhythm.ping
			case n >= dyingAfter+tiredAfter:
				least, most, ping = tiredCycle, 36*time.Second, tiredRhythm.ping
			}
			if cycle < least || cycle > most {
				t.Errorf("connection %d: %s until the next one, want %s to %s", n, cycle, least, most)
			}
			if got := everyPing(seen[n]); got != ping {
				t.Errorf("connection %d asked every %s, want %s", n, got, ping)
			}
			if seen[n+1].reported.IsZero() {
				continue
			}
			if reason != "no_answer" {
				t.Errorf("connection %d ended with %v", n, reason)
			}
			// The Relay counts these, so that many computers at once are seen.
			var want any
			if n > 0 {
				want = float64(n + 1)
			}
			if got := seen[n+1].previous["diedInARow"]; got != want {
				t.Errorf("connection %d was number %v to die in a row, want %v", n, got, want)
			}
		}
	})
}

// Once the path is tired, connections come no closer than half a minute, also on
// a path that dies after a few seconds and with calls to hand over.
func TestATiredPathIsNotTriedWithoutEnd(t *testing.T) {
	dies := connectionEnd{reason: "no_answer", silent: true, handsOver: true, answered: 6 * time.Second, lasted: 15 * time.Second}
	var path pathMemory
	for n := 1; n <= 40; n++ {
		path.ended(dies)
		cycle, least := dies.lasted+max(path.wait(), path.pace), dies.lasted+time.Second
		if n >= dyingAfter+tiredAfter {
			least = tiredCycle
		}
		if cycle < least || n >= dyingAfter && n < dyingAfter+tiredAfter && cycle != least {
			t.Errorf("after connection %d: %s to the next one, want %s", n, cycle, least)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		// A result that waits to be handed over makes every other wait two seconds at most.
		waits := func(a *Agent) {
			held := a.calls.enter("waits", time.Now().Add(24*time.Hour), time.Now(), nil, false, func() {})
			a.calls.begun(held)
		}
		path := lasting(0)
		path.works = func(n int) time.Duration {
			if n < dyingAfter {
				return 20 * time.Second
			}
			return 7 * time.Second
		}
		seen := after(t, path, 14*time.Minute, waits)
		for n := dyingAfter + tiredAfter; n < len(seen)-1; n++ {
			if cycle := seen[n+1].began.Sub(seen[n].began); cycle < tiredCycle {
				t.Errorf("connection %d: %s until the next one", n, cycle)
			}
		}
		if len(seen) < 20 {
			t.Errorf("%d connections in 14 minutes", len(seen))
		}
	})
}

// Each way to the Relay is known by its own connections: one that lives does not
// clear the other, and an hour on either does.
func TestEachWayIsKnownByItsOwnConnections(t *testing.T) {
	dies := connectionEnd{reason: "no_answer", silent: true, handsOver: true, answered: 20 * time.Second, lasted: 27 * time.Second}
	var path pathMemory
	on := func(way string, want rhythm) {
		t.Helper()
		path.takes(way)
		if got := path.rhythm(); got != want {
			t.Errorf("on %s it asks every %s, want %s", way, got.ping, want.ping)
		}
	}
	path.takes("one")
	path.ended(dies)
	path.ended(dies)
	on("one", dyingRhythm)
	on("the other", closeRhythm)
	if path.lives() {
		t.Error("the rhythm of a way that never died has changed")
	}
	on("one", dyingRhythm)
	path.held()
	on("one", usualRhythm)
}

// A computer whose connection holds sends as much as it did before, whatever the
// Relay can do. So does one whose connections died once, or on a Relay that
// cannot hand calls over.
func TestOtherComputersSendNothingMore(t *testing.T) {
	const long = 14*time.Minute - 7*time.Second // between two pings
	sent := func(t *testing.T, path *dyingPath) (pings []int, waits []time.Duration) {
		synctest.Test(t, func(t *testing.T) {
			seen := after(t, path, long)
			for n, c := range seen {
				pings = append(pings, len(c.pings))
				if n > 0 {
					waits = append(waits, c.began.Sub(seen[n-1].began).Round(time.Second))
				}
			}
		})
		return pings, waits
	}
	never := func(int) bool { return false }
	for name, works := range map[string]func(int) time.Duration{
		"holds": func(int) time.Duration { return 24 * time.Hour },
		"died once": func(n int) time.Duration {
			if n == 0 {
				return 20 * time.Second
			}
			return 24 * time.Hour
		},
	} {
		// With answers at once, a connection is given up in the moment of a ping.
		late := func(time.Duration) time.Duration { return 500 * time.Millisecond }
		with, withWaits := sent(t, &dyingPath{works: works, handsOver: always, late: late})
		without, withoutWaits := sent(t, &dyingPath{works: works, handsOver: never, late: late})
		if !slices.Equal(with, without) || !slices.Equal(withWaits, withoutWaits) {
			t.Errorf("%s: %v pings after %v, want %v after %v", name, with, withWaits, without, withoutWaits)
		}
		if usual := int(long / usualRhythm.ping); name == "holds" && !slices.Equal(with, []int{usual}) {
			t.Errorf("%v pings on a connection that holds, want %d", with, usual)
		}
	}
	t.Run("a Relay that cannot hand calls over", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			path := lasting(20 * time.Second)
			path.handsOver = never
			for n, c := range after(t, path, 14*time.Minute) {
				if len(c.pings) > 1 && everyPing(c) < closeRhythm.ping {
					t.Errorf("connection %d asked every %s", n, everyPing(c))
				}
			}
		})
	})
}

// Answers that take three to five seconds are answers. The connection is kept,
// and after two minutes it is watched as before.
func TestASlowPathIsNotTakenForADeadOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := &dyingPath{handsOver: always, works: func(n int) time.Duration {
			if n < dyingAfter {
				return 20 * time.Second
			}
			return 24 * time.Hour
		}}
		var asked atomic.Int64
		path.late = func(time.Duration) time.Duration {
			return []time.Duration{3 * time.Second, 5 * time.Second, 4 * time.Second, 5 * time.Second}[asked.Add(1)%4]
		}
		seen := after(t, path, 14*time.Minute)
		if len(seen) != dyingAfter+1 {
			t.Fatalf("%d connections, want %d", len(seen), dyingAfter+1)
		}
		slow := seen[dyingAfter]
		var early, later []time.Duration
		for i := 1; i < len(slow.pings); i++ {
			gap := slow.pings[i].Sub(slow.pings[i-1]).Round(time.Second)
			if slow.pings[i].Sub(slow.began) < diesWithin {
				early = append(early, gap)
			} else if slow.pings[i].Sub(slow.began) > diesWithin+20*time.Second {
				later = append(later, gap)
			}
		}
		if slices.Max(early) != dyingRhythm.ping || slices.Min(later) != closeRhythm.ping {
			t.Errorf("asked every %s at first and every %s later", slices.Max(early), slices.Min(later))
		}
	})
}

// A large result fills a very slow line, and answers come more than ten seconds
// apart behind it.
func TestALargeResultOnASlowLineIsNotTakenForADeadPath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		relay := &askingRelay{calls: 1, allowed: 45 * time.Second, handover: true}
		relay.on(t, &slowLine{speed: 3 << 10, delay: 50 * time.Millisecond}, 100<<10, func() bool {
			return time.Since(relay.began) > 100*time.Second
		}, func(a *Agent) { a.path.dying = map[string]int{string(netway.Direct): dyingAfter} })
		if results := relay.seen("result"); relay.connected != 1 || len(results) != 1 || results[0].message["error"] != nil {
			t.Fatalf("%d connections and %d results, want one of each", relay.connected, len(results))
		}
	})
}

// The lid is closed while each connection is young, and the path is dead when
// the computer wakes: that is no path that keeps dying.
func TestASleepIsNotAPathThatDies(t *testing.T) {
	for _, slept := range []time.Duration{10 * time.Second, time.Minute, time.Hour} {
		t.Run(slept.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var ahead atomic.Int64
				path := lasting(20 * time.Second)
				sleeps := func(a *Agent) {
					a.wallClock = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
				}
				began, next := time.Now(), 0
				live(t, path, fakeBackground{}, func() bool {
					seen := path.connections()
					if len(seen) > next && !seen[next].reported.IsZero() && time.Since(seen[next].reported) > 20*time.Second {
						ahead.Add(int64(slept))
						next++
					}
					return time.Since(began) > 10*time.Minute
				}, sleeps)
				seen := path.connections()
				for n, c := range seen {
					if len(c.pings) > 1 && everyPing(c) < closeRhythm.ping {
						t.Errorf("connection %d asked every %s", n, everyPing(c))
					}
				}
				if len(seen) < 6 {
					t.Errorf("%d connections", len(seen))
				}
			})
		})
	}
}

// On a path that keeps dying, a short sleep is no silence either: the time in
// which the computer did not run does not count.
func TestTheTimeAsleepIsNoSilence(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	peer := newPeerSignal(func() time.Time { return now }, dyingRhythm)
	peer.handsOver.Store(true)
	passes := func(seconds int) {
		for range seconds {
			now = now.Add(time.Second)
			peer.runs()
		}
	}
	peer.runs()
	passes(5)
	peer.asks()
	now = now.Add(12 * time.Second) // asleep
	peer.runs()
	passes(7)
	if peer.tooQuiet(false) || peer.lost() != nil {
		t.Error("the sleep was taken for a silence")
	}
	passes(2)
	if !peer.tooQuiet(false) || peer.tooQuiet(true) {
		t.Error("nine seconds awake without a word are too quiet, except under a large result")
	}
	if peer.silent() {
		t.Error("a connection that did not outlive a sleep counts as one that died")
	}
}

// A connection that is cut while a ping is on its way did not die without a word.
func TestAConnectionThatIsCutIsNotSilent(t *testing.T) {
	for owed, want := range map[time.Duration]bool{0: false, time.Second: false, owedFor: true, 20 * time.Second: true} {
		now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
		peer := newPeerSignal(func() time.Time { return now }, usualRhythm)
		if owed > 0 {
			peer.asks()
		}
		now = now.Add(owed)
		peer.ends()
		now = now.Add(time.Minute) // what the Agent then still does takes a while
		if got := peer.silent(); got != want {
			t.Errorf("an answer owed for %s: %v, want %v", owed, got, want)
		}
	}
}

// The end of a connection can wait for seconds for what still runs. That is no
// time in which the Relay owed an answer.
func TestTheEndOfAConnectionIsItsOwnMoment(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer, _ := writerOver(t, &slowLine{speed: megabyte, delay: time.Hour}) // no answer comes
		for owed, want := range map[time.Duration]bool{2 * time.Second: false, 20 * time.Second: true} {
			ctx, cancel := context.WithCancel(t.Context())
			peer := newPeerSignal(time.Now, usualRhythm)
			stopped := keepAlive(ctx, writer, peer, &pathMemory{}, func() {})
			time.Sleep(usualRhythm.ping + owed)
			cancel()
			<-stopped
			time.Sleep(time.Minute)
			if got := peer.silent(); got != want {
				t.Errorf("an answer owed for %s: %v, want %v", owed, got, want)
			}
		}
	})
}

// Only a connection that worked for a while and then owed an answer counts, and
// only one after the other.
func TestWhichConnectionsMakeADyingPath(t *testing.T) {
	died := connectionEnd{reason: "network", silent: true, handsOver: true, answered: 20 * time.Second, lasted: 40 * time.Second}
	but := func(change func(*connectionEnd)) connectionEnd { end := died; change(&end); return end }
	for name, c := range map[string]struct {
		ends []connectionEnd
		want bool
	}{
		"two":                              {[]connectionEnd{died, died}, true},
		"one":                              {[]connectionEnd{died}, false},
		"cut while all was well":           {[]connectionEnd{died, but(func(e *connectionEnd) { e.silent = false })}, false},
		"with one between that was closed": {[]connectionEnd{died, {reason: "1012", handsOver: true, answered: time.Minute, lasted: time.Minute}, died}, false},
		"dead from the start":              {[]connectionEnd{died, but(func(e *connectionEnd) { e.answered = 0 })}, false},
		"after more than two minutes":      {[]connectionEnd{died, but(func(e *connectionEnd) { e.answered = 3 * time.Minute })}, false},
		"calls cannot be handed over":      {[]connectionEnd{died, but(func(e *connectionEnd) { e.handsOver = false })}, false},
	} {
		var path pathMemory
		for _, end := range c.ends {
			path.ended(end)
		}
		if got := path.rhythm() == dyingRhythm; got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// The Relay stops handing calls over while a path keeps dying. From then on a
// connection is given up no sooner than before, because its calls end with it.
func TestTheQuickWatchEndsWithTheHandover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		path := lasting(20 * time.Second)
		path.handsOver = func(n int) bool { return n < 4 }
		seen := after(t, path, 10*time.Minute)
		for n := 4; n < len(seen)-1; n++ {
			if cycle := seen[n+1].began.Sub(seen[n].began); cycle < 41*time.Second {
				t.Errorf("connection %d was given up after %s", n, cycle)
			}
			if n > 4 && everyPing(seen[n]) < closeRhythm.ping {
				t.Errorf("connection %d asked every %s", n, everyPing(seen[n]))
			}
		}
	})
}
