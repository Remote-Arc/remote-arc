package agent

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/netway"
)

// helloEvery is how often the Agent reports on itself. Tests shorten it.
var helloEvery = 30 * time.Second

var errConnectionSignalGap = errors.New("connection signal expired after system suspension or network interruption")
var errNoAnswer = errors.New("the Relay did not answer")

// peerSignal is when the Relay was last heard from, by the wall clock: macOS
// monotonic time can stop during system sleep. So buffered calls and pongs
// cannot make the old transport appear healthy when the process resumes. No
// filesystem or process action is replayed.
type peerSignal struct {
	now   func() time.Time
	began int64
	last  atomic.Int64
	watch atomic.Pointer[rhythm]
	spoke atomic.Bool // the Relay sent a message, and not only a pong
	// For a path that keeps dying (dying_path.go).
	handsOver atomic.Bool  // the Relay can hand calls over to the next connection
	asked     atomic.Int64 // when the first ping since the last answer went out, else 0
	woke      atomic.Int64 // when the computer last ran again after it had not
	ended     atomic.Int64 // when the connection was over
	gone      atomic.Bool  // it was given up as too quiet
	ran       int64        // when keepAlive last looked
}

func newPeerSignal(now func() time.Time, watch rhythm) *peerSignal {
	p := &peerSignal{now: now, began: now().UnixMilli()}
	p.last.Store(p.began)
	p.watch.Store(&watch)
	return p
}

// answered is how long after it began the connection last had an answer.
func (p *peerSignal) answered() time.Duration {
	return time.Duration(p.last.Load()-p.began) * time.Millisecond
}

// deadline is when a silence that begins now has lasted too long.
func (p *peerSignal) deadline() time.Time { return time.Now().Add(p.watch.Load().silence) }

func (p *peerSignal) gap() time.Duration {
	return time.Duration(p.now().UnixMilli()-p.last.Load()) * time.Millisecond
}

// lost is errConnectionSignalGap when the clock jumped, as it does over a
// sleep, errNoAnswer when the Relay has merely been silent too long, else nil.
func (p *peerSignal) lost() error {
	if p.gone.Load() {
		return errNoAnswer
	}
	limit := p.watch.Load().silence
	switch gap := p.gap(); {
	case gap > limit+5*time.Second || gap < -5*time.Second:
		return errConnectionSignalGap
	case gap > limit:
		return errNoAnswer
	}
	return nil
}

func (p *peerSignal) heard() error {
	if err := p.lost(); err != nil {
		return err
	}
	p.last.Store(p.now().UnixMilli())
	p.asked.Store(0)
	return nil
}

// pongs is what the connection does with the answer to a ping.
func pongs(conn *websocket.Conn, peer *peerSignal, pace *linePace) func(string) error {
	return func(text string) error {
		if err := peer.heard(); err != nil {
			return err
		}
		pace.answered(text)
		return conn.SetReadDeadline(peer.deadline())
	}
}

// traffic counts what goes over a connection, whatever it is.
type traffic struct {
	net.Conn
	sent, received atomic.Int64
}

func (t *traffic) Read(b []byte) (int, error) {
	n, err := t.Conn.Read(b)
	t.received.Add(int64(n))
	return n, err
}

func (t *traffic) Write(b []byte) (int, error) {
	n, err := t.Conn.Write(b)
	t.sent.Add(int64(n))
	return n, err
}

// connectionEnd is how a connection to the Relay ended. The next one reports
// it, because the Relay often cannot tell: a restart there leaves no trace.
type connectionEnd struct {
	reason   string
	lasted   time.Duration
	answered time.Duration // from its start until the Relay was last heard from
	// It died without a word, and the Relay could hand its calls over (dying_path.go).
	silent, handsOver bool
	inARow            int        // with it, on a path that keeps dying, else 0
	way               netway.Way // straight, or through which proxy
	// Bytes, never what they were. unfinished is the size of a large message
	// that was on its way, else 0.
	sent, received, unfinished int64
}

// onItsWay says whether something on the way may have ended the connection: it
// broke off before it had held, and neither the service nor sleep explains it.
func (e *connectionEnd) onItsWay() netway.End {
	switch e.reason {
	case "1006", "network", "no_answer", "write_stalled":
		if e.lasted < diesWithin {
			return netway.BrokeSoon
		}
		if e.lasted < steadyAfter {
			return netway.BrokeOff
		}
	}
	return netway.Explained
}

// report is the hello's previousConnection. answeredSeconds is in steps of ten:
// the same step for many computers means something on the way, such as a proxy,
// that ends connections at a fixed age. The amounts show a line that dies after
// so much, or under one large message. diedInARow is only there on a path that
// keeps dying, so that many computers at once are seen. way is one of three
// words, and nothing about the proxy.
func (e *connectionEnd) report() map[string]any {
	report := map[string]any{
		"reason": e.reason, "seconds": int(e.lasted.Seconds()), "answeredSeconds": int(e.answered.Seconds()) / 10 * 10,
		"sentKB": e.sent / 1024, "receivedKB": e.received / 1024, "unfinishedKB": e.unfinished / 1024, "way": string(e.way),
	}
	if e.inARow > 0 {
		report["diedInARow"] = e.inARow
	}
	return report
}

// endReason is the WebSocket close code when one came or the connection broke
// off (1006), "no_answer" when nothing came from the Relay for too long,
// "clock_gap" after sleep, "write_stalled" when the way to the Relay took
// nothing any more, and "network" for the rest. Never an address.
func endReason(err error) string {
	var closed *websocket.CloseError
	var network net.Error
	switch {
	case errors.Is(err, errConnectionSignalGap):
		return "clock_gap"
	case errors.Is(err, errWriteStalled):
		return "write_stalled"
	case errors.As(err, &closed):
		return strconv.Itoa(closed.Code)
	case errors.Is(err, errNoAnswer), errors.As(err, &network) && network.Timeout():
		return "no_answer"
	}
	return "network"
}

// keepAlive pings the Relay until ctx ends, and calls end when peer is lost or
// a ping cannot be sent. It runs beside everything else the connection does:
// when a ping waited behind a slow report, the connection was given up although
// both sides were well. A connection that holds brings back the usual rhythm.
// The channel it returns closes once it has stopped.
func keepAlive(ctx context.Context, writer *relayWriter, peer *peerSignal, path *pathMemory, end func()) <-chan struct{} {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		defer peer.ends() // ctx ends first of all, and what follows can take seconds
		pingUntilLost(ctx, writer, peer, path, end)
	}()
	return stopped
}

func pingUntilLost(ctx context.Context, writer *relayWriter, peer *peerSignal, path *pathMemory, end func()) {
	ping := time.NewTicker(peer.watch.Load().ping)
	defer ping.Stop()
	steady := time.NewTimer(steadyAfter)
	defer steady.Stop()
	check := time.NewTicker(time.Second)
	defer check.Stop()
	relax := func() {
		watch := path.rhythm()
		peer.watch.Store(&watch)
		ping.Reset(watch.ping)
	}
	for lives := false; ; {
		ask := false
		select {
		case <-ctx.Done():
			return
		case <-steady.C:
			path.held()
			relax()
			// The time allowed for the next answer was set in the rhythm before,
			// and could run out before the next ping: ask now.
			ask = true
		case <-check.C:
			peer.runs()
			if !lives && peer.answered() >= diesWithin {
				lives = true
				if ask = path.lives(); ask {
					relax()
				}
			}
			if peer.tooQuiet(writer.pace.unfinished() > 0) {
				peer.gone.Store(true)
			}
			if peer.lost() != nil {
				end()
				return
			}
		case <-ping.C:
			ask = true
		}
		if ask {
			peer.runs()
			peer.asks()
			if !sendPing(writer.conn) {
				end()
				return
			}
			peer.ran = peer.now().UnixMilli() // it can take a while, and that is no sleep
		}
	}
}

// sendPing reports whether the connection can still be written to.
func sendPing(conn *websocket.Conn) bool {
	// A ping that starts and cannot end breaks the connection, so it gets as
	// long as the large message it goes out between.
	err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeStall))
	var network net.Error
	// A timeout here only means a large frame is still being written.
	return err == nil || errors.As(err, &network) && network.Timeout()
}
