package agent

import "time"

// Some paths to the Relay die again and again: each new connection works for
// some seconds, and then nothing gets through any more, without a word to either
// end. A VPN, a proxy or a security program on the way can do that. Whatever an
// AI asked for then waited until the connection was given up, for 20 seconds and
// more each time, and all day long.
//
// On such a path the Agent asks every two seconds, and connects again after
// eight without a word. It does so only
//   - while the Relay can hand calls over to the next connection
//     (call_handover_v1): otherwise giving a connection up loses them;
//   - after two connections in a row that died like this. Every other computer
//     sends exactly what it sent before.
//
// A computer with a proxy in its settings changes to its other way after the same
// two (netway.Line). They say nothing about that one: it may be well and only slow
// at times, and would be left for a pause of eight seconds, back to the way that
// dies. So each way has its own count, while the wait that spares the Relay counts
// them all.
var (
	dyingRhythm = rhythm{ping: 2 * time.Second, silence: closeRhythm.silence, quiet: 8 * time.Second}
	// tiredRhythm follows after tiredAfter connections: by then the path will not
	// get well soon, and the Relay should not have to take one after another.
	tiredRhythm = rhythm{ping: 4 * time.Second, silence: closeRhythm.silence, quiet: 12 * time.Second}
)

const (
	// dyingAfter is how many connections in a row have to die before the path
	// counts as one that keeps dying.
	dyingAfter = 2
	// tiredAfter is how many more are made one after another as they die.
	tiredAfter = 10
)

// A connection counts when it had answers for worksFor, which is one ping of
// tiredRhythm, and died within diesWithin. One that dies at once is no use however
// soon it is noticed: ever longer waits follow, as before (pathMemory.ended). tiredCycle is the least time from one
// connection to the next once the path is tired, also with calls to hand over.
// owedFor is how long the Relay must have owed an answer when a connection ended:
// one that is cut while all is well owes none.
var (
	worksFor   = 4 * aSecond
	diesWithin = 120 * aSecond
	tiredCycle = 30 * aSecond
	owedFor    = 5 * aSecond
)

// died notes how a connection ended, and says whether its way keeps dying.
func (p *pathMemory) died(end connectionEnd) bool {
	p.pace = 0
	if !end.silent || !end.handsOver || end.answered < worksFor || end.answered >= diesWithin {
		p.lives()
		return false
	}
	if p.dying == nil {
		p.dying = map[string]int{}
	}
	p.dying[p.on]++
	p.inARow++
	if p.inARow >= dyingAfter+tiredAfter {
		p.pace = tiredCycle - end.lasted
	}
	return p.dying[p.on] >= dyingAfter
}

// lives is called once a connection has had answers for longer than diesWithin,
// and says whether that changes the rhythm.
func (p *pathMemory) lives() bool {
	kept := p.dying[p.on] >= dyingAfter
	delete(p.dying, p.on)
	p.inARow = 0
	return kept
}

// asks notes that a ping goes out: from the first one on, the Relay owes an answer.
func (p *peerSignal) asks() { p.asked.CompareAndSwap(0, p.now().UnixMilli()) }

// runs is called every second, and before each ping. When the last time is longer
// ago, the computer slept or stood still, and what it did not hear meanwhile says
// nothing about the path.
func (p *peerSignal) runs() {
	now := p.now().UnixMilli()
	if since := now - p.ran; p.ran != 0 && (since > 3000 || since < 0) {
		p.woke.Store(now)
	}
	p.ran = now
}

// tooQuiet says whether a path that keeps dying has died again. busy is set while
// a large result goes out: on a slow line, answers then take longer.
func (p *peerSignal) tooQuiet(busy bool) bool {
	quiet := p.watch.Load().quiet
	since := max(p.last.Load(), p.woke.Load())
	return quiet > 0 && !busy && p.handsOver.Load() && p.now().UnixMilli()-since > quiet.Milliseconds()
}

// ends notes the moment at which a connection was over.
func (p *peerSignal) ends() { p.ended.CompareAndSwap(0, p.now().UnixMilli()) }

// silent says whether a connection died without a word: the Relay owed an answer
// for a while, and the computer was awake for it.
func (p *peerSignal) silent() bool {
	p.ends()
	asked := p.asked.Load()
	return asked != 0 && p.woke.Load() <= p.last.Load() && p.ended.Load()-asked >= owedFor.Milliseconds()
}
