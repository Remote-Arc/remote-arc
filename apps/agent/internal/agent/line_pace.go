package agent

import (
	"context"
	"strconv"
	"sync"
	"time"
)

const (
	// aheadBytes may always be on their way to the Relay without an answer.
	aheadBytes = 256 * 1024
	// aheadTime is how long the line may take for what is on its way. More
	// would wait in the system's buffer, where nothing can take it back. A
	// message must also have been on its way that long before it is given up
	// with time left: until then the speed says more about the distance.
	aheadTime = 5 * time.Second
	// trustSpeed is how long the speed of one large message counts at the start
	// of the next. Finding it out again would cost a fast, distant line a round
	// trip each time.
	trustSpeed = time.Minute
	// sayingSo is how many seconds a short answer gets to reach the Relay.
	sayingSo = 2
)

// linePace follows how much of what a connection sent has reached the Relay.
// After every writeStep, or more on a fast line, goes a ping that carries the
// count so far. Its answer comes back once the Relay has read up to there, also
// in the middle of a message. So a slow line that is well keeps answering while
// a large result goes out, and the writer never gets far ahead of it.
type linePace struct {
	mu      sync.Mutex
	sent    int64     // bytes of messages so far
	asked   int64     // the count in the last ping
	arrived int64     // the count in the last answer
	news    time.Time // when it came, or the line was last idle
	// The speed is measured from one of these marks to now. The later one takes
	// the place of the other when it is a second old, so it is always recent.
	from, next mark
	was        float64       // the speed of the last large message,
	wasAt      time.Time     // and when
	size       int64         // the last message of a writeStep or more,
	began      time.Time     // when it began,
	start      int64         // the count before it,
	end        int64         // and at its end, 0 while it is being written
	heard      bool          // a part of it was answered while it was being written
	deaf       bool          // no answer comes before a message is complete
	moved      chan struct{} // has a value after an answer
}

// mark is how much had arrived at a time.
type mark struct {
	count int64
	at    time.Time
}

func newLinePace() *linePace { return &linePace{moved: make(chan struct{}, 1)} }

// measure starts the measuring anew. Call it with mu held.
func (p *linePace) measure(now time.Time) {
	if p.arrived-p.from.count >= aheadBytes {
		p.was, p.wasAt = p.speed(p.news), p.news
	}
	count := p.arrived
	if p.arrived >= p.asked { // nothing is on its way
		count, p.news = p.sent, now
	}
	p.from = mark{count, now}
	p.next = p.from
}

// begins notes a message of size bytes.
func (p *linePace) begins(size int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if size >= writeStep {
		p.size, p.began, p.start, p.end, p.heard = int64(size), time.Now(), p.sent, 0, false
	}
	if size > aheadBytes {
		// What went before were small messages with pauses between them.
		p.measure(p.began)
	}
}

// wrote counts bytes that were handed over from the time began on, and whole
// says that a message ends with them. It returns what the next ping carries,
// or "" when none is due.
func (p *linePace) wrote(n int, began time.Time, whole bool) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.arrived >= p.asked { // nothing was on its way
		p.measure(began)
	}
	p.sent += int64(n)
	large := p.size > 0 && p.end == 0
	// Asking more often than every ten milliseconds or so costs a fast line time.
	step := min(max(writeStep, p.speed(time.Now())/100), aheadBytes)
	if float64(p.sent-p.asked) < step && !(whole && large) {
		return ""
	}
	p.asked = p.sent
	return strconv.FormatInt(p.asked, 10)
}

// ends notes that the message is complete, or was cut short.
func (p *linePace) ends(size int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if size >= writeStep {
		p.end = p.asked
	}
}

// answered takes the text of a pong.
func (p *linePace) answered(text string) {
	count, err := strconv.ParseInt(text, 10, 64)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil || count <= p.arrived || count > p.asked {
		return
	}
	now := time.Now()
	p.arrived, p.news = count, now
	if now.Sub(p.next.at) >= time.Second {
		p.from, p.next = p.next, mark{count, now}
	}
	if p.end == 0 && count > p.start {
		p.heard, p.deaf = true, false
	}
	select {
	case p.moved <- struct{}{}:
	default:
	}
}

// unfinished is the size of the last message of a writeStep or more when its
// end has not reached the Relay, else 0.
func (p *linePace) unfinished() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.size > 0 && (p.end == 0 || p.arrived < p.end) {
		return p.size
	}
	return 0
}

// speed is in bytes a second, and 0 while nothing is known. Call it with mu held.
func (p *linePace) speed(now time.Time) float64 {
	if took := now.Sub(p.from.at).Seconds(); p.arrived > p.from.count && took > 0 {
		return float64(p.arrived-p.from.count) / took
	}
	return 0
}

// allowed is how many bytes may be on their way. Call it with mu held.
func (p *linePace) allowed(now time.Time) float64 {
	speed := p.speed(now)
	if now.Sub(p.from.at) < time.Second && now.Sub(p.wasAt) < trustSpeed {
		speed = max(speed, p.was)
	}
	return max(aheadBytes, speed*aheadTime.Seconds())
}

// room waits until more may be sent, and returns how long the next step may
// take. When no answer comes for a while it waits no longer: something on the
// way may hold the answers back until a message is complete, and on a line that
// is dead the step itself does not go out. Once late is true it returns
// errGivenUp.
func (p *linePace) room(ctx context.Context, late func() bool) (time.Duration, error) {
	patience := writeStall / 3
	for {
		if late() {
			return 0, errGivenUp
		}
		p.mu.Lock()
		now := time.Now()
		full := p.asked > p.arrived && float64(p.sent-p.arrived) >= p.allowed(now)
		left := p.news.Add(patience).Sub(now)
		if full && !p.deaf && left <= 0 {
			p.deaf = !p.heard
			p.mu.Unlock()
			return writeStall - patience, nil
		}
		free := !full || p.deaf
		p.mu.Unlock()
		if free {
			return writeStall, nil
		}
		timer := time.NewTimer(left)
		select {
		case <-p.moved:
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return 0, ctx.Err()
		}
		timer.Stop()
	}
}

// late says whether to give a message up of which rest bytes are not sent yet:
// its time is over, or all of it would not reach the Relay by last, and either
// there is just time left to say so, or it is not even half as fast as it would
// have to be.
func (p *linePace) late(rest int, last time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	left, speed := last.Sub(now).Seconds(), p.speed(now)
	if left <= 0 || speed == 0 || now.Sub(p.began) < aheadTime {
		return left <= 0
	}
	ahead := float64(p.sent-p.arrived) / speed
	needs := ahead + float64(rest)/speed
	return needs > left && (left-ahead < sayingSo || needs > 2*left)
}
