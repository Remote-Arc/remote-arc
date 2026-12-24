package agent

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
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
	// Bytes, never what they were. unfinished is the size of a large message
	// that was on its way, else 0.
	sent, received, unfinished int64
}

// report is the hello's previousConnection. answeredSeconds is in steps of ten:
// the same step for many computers means something on the way, such as a proxy,
// that ends connections at a fixed age. The amounts show a line that dies after
// so much, or under one large message.
func (e *connectionEnd) report() map[string]any {
	return map[string]any{
		"reason": e.reason, "seconds": int(e.lasted.Seconds()), "answeredSeconds": int(e.answered.Seconds()) / 10 * 10,
		"sentKB": e.sent / 1024, "receivedKB": e.received / 1024, "unfinishedKB": e.unfinished / 1024,
	}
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
func keepAlive(ctx context.Context, conn *websocket.Conn, peer *peerSignal, path *pathMemory, end func()) <-chan struct{} {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		pingUntilLost(ctx, conn, peer, path, end)
	}()
	return stopped
}

func pingUntilLost(ctx context.Context, conn *websocket.Conn, peer *peerSignal, path *pathMemory, end func()) {
	ping := time.NewTicker(peer.watch.Load().ping)
	defer ping.Stop()
	steady := time.NewTimer(steadyAfter)
	defer steady.Stop()
	check := time.NewTicker(time.Second)
	defer check.Stop()
	for {
		ask := false
		select {
		case <-ctx.Done():
			return
		case <-steady.C:
			path.held()
			watch := path.rhythm()
			peer.watch.Store(&watch)
			ping.Reset(watch.ping)
			// The time allowed for the next answer was set in the rhythm before,
			// and could run out before the next ping: ask now.
			ask = true
		case <-check.C:
			if peer.lost() != nil {
				end()
				return
			}
		case <-ping.C:
			ask = true
		}
		if ask && !sendPing(conn) {
			end()
			return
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
