package agent

import "time"

// rhythm is how closely a connection is watched: how often the Agent asks the
// Relay for a sign of life, and how long it waits for one before it reconnects.
// quiet is a shorter wait, on a path that keeps dying (dying_path.go), else 0.
type rhythm struct{ ping, silence, quiet time.Duration }

// A path that went silent is watched closely from then on, so the next silence
// is noticed after 30 seconds instead of 75. Every other path keeps the usual
// rhythm: closer watching finds nothing there, and reconnects over a hiccup
// that would have passed. It does ask often, so that a connection with nothing
// to say does not look unused on the way. Do not shorten the 75 seconds on their
// own: it was measured, and it loses commands (docs/background-recovery.md, "How
// long a silence may last"). Tests shorten all of these together.
var (
	usualRhythm = rhythm{ping: 15 * time.Second, silence: 75 * time.Second}
	closeRhythm = rhythm{ping: 10 * time.Second, silence: 30 * time.Second}
	// steadyAfter is how long one connection must hold for the usual rhythm to return.
	steadyAfter = time.Hour
	// aSecond is the unit of the waits between connections.
	aSecond = time.Second
)

// pathMemory is what the connections so far say about the way to the Relay. It
// lives in memory only: an Agent that starts again starts with the usual rhythm.
type pathMemory struct {
	last     *connectionEnd // how the previous connection ended
	restless bool           // the path went silent, and no connection has held since
	quick    int            // connections in a row that were silent almost from the start
	backoff  time.Duration  // before the next attempt; each one doubles it
	atLeast  time.Duration  // what the last connection asks for on top
	on       string         // the way that the connection takes (netway.Line)
	dying    map[string]int // how many in a row worked and then died, on each way (dying_path.go)
	inARow   int            // and whichever way they took
	pace     time.Duration  // the least wait before the next attempt, whatever it is for
}

// takes notes the way of the connection that begins.
func (p *pathMemory) takes(way string) { p.on = way }

func (p *pathMemory) rhythm() rhythm {
	if p.dying[p.on] >= dyingAfter {
		if p.inARow >= dyingAfter+tiredAfter {
			return tiredRhythm
		}
		return dyingRhythm
	}
	if p.restless {
		return closeRhythm
	}
	return usualRhythm
}

// held is called when a connection has lasted steadyAfter.
func (p *pathMemory) held() { p.restless, p.quick, p.dying, p.inARow = false, 0, nil, 0 }

// ended learns from a connection that is over. Noticing a silence sooner must
// not become reconnecting without end, so the shorter the path answered, the
// longer the wait. A path that keeps dying at once ends up being tried as often
// as in the usual rhythm, and one that lasts longer at most half as often again.
func (p *pathMemory) ended(end connectionEnd) {
	p.last, p.atLeast = &end, 0
	if end.lasted > 30*aSecond {
		p.backoff = aSecond
	}
	if end.reason == "no_answer" {
		p.restless = true
	}
	known := p.died(end)
	if p.inARow >= dyingAfter {
		end.inARow = p.inARow
	}
	if known {
		p.quick, p.backoff = 0, aSecond
		return
	}
	if end.reason != "no_answer" {
		p.quick = 0
		return
	}
	switch {
	case end.answered < 30*aSecond:
		p.quick = min(p.quick+1, 6)
		saved := usualRhythm.silence - closeRhythm.silence + aSecond
		p.atLeast = min(aSecond<<p.quick, saved-end.answered)
	case end.answered < 60*aSecond:
		p.quick, p.atLeast = 0, 12*aSecond
	default:
		p.quick = 0
	}
}

// wait is how long to wait before the next attempt.
func (p *pathMemory) wait() time.Duration {
	wait := max(p.backoff, p.atLeast, aSecond)
	p.backoff = min(2*max(p.backoff, aSecond), 30*aSecond)
	p.atLeast = 0
	return wait
}
