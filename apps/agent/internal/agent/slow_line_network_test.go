package agent

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
)

// slowLine is a connection that takes speed bytes a second and brings them
// delay later. The writer does not notice until buffer bytes wait, as with the
// system's own buffer. After slows bytes it takes only a thirtieth of the
// speed, and after freezes bytes nothing gets through any more.
type slowLine struct {
	net.Conn
	speed          int64
	slows, freezes int64
	delay          time.Duration
	waiting        chan []byte
	closed         chan struct{}
	close          sync.Once
	carriers       sync.WaitGroup
	mu             sync.Mutex
	until          time.Time
}

const lineBuffer = 4 << 20 // what Linux lets grow

func (l *slowLine) dial(over dialFunc) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := over(ctx, network, address)
		if err != nil {
			return nil, err
		}
		line := &slowLine{Conn: conn, speed: l.speed, slows: l.slows, freezes: l.freezes, delay: l.delay, waiting: make(chan []byte, lineBuffer/4096), closed: make(chan struct{})}
		line.carry()
		return line, nil
	}
}

// passes lets time go by, and is false when the line is closed first.
func (l *slowLine) passes(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-l.closed:
		return false
	}
}

type parcel struct {
	data []byte
	due  time.Time
}

func (l *slowLine) carry() {
	onTheWay := make(chan parcel, 1<<16)
	l.carriers.Go(func() {
		for {
			select {
			case p := <-onTheWay:
				if !l.passes(time.Until(p.due)) {
					return
				}
				if _, err := l.Conn.Write(p.data); err != nil {
					return
				}
			case <-l.closed:
				return
			}
		}
	})
	l.carriers.Go(func() {
		for gone := int64(0); ; {
			select {
			case data := <-l.waiting:
				if gone += int64(len(data)); l.freezes > 0 && gone > l.freezes {
					<-l.closed
					return
				}
				speed := l.speed
				if l.slows > 0 && gone > l.slows {
					speed /= 30
				}
				if !l.passes(time.Duration(len(data)) * time.Second / time.Duration(speed)) {
					return
				}
				onTheWay <- parcel{data, time.Now().Add(l.delay)}
			case <-l.closed:
				return
			}
		}
	})
}

func (l *slowLine) SetWriteDeadline(until time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.until = until
	return nil
}

func (l *slowLine) Write(b []byte) (int, error) {
	l.mu.Lock()
	until := l.until
	l.mu.Unlock()
	var late <-chan time.Time
	if !until.IsZero() {
		timer := time.NewTimer(time.Until(until))
		defer timer.Stop()
		late = timer.C
	}
	select {
	case l.waiting <- append([]byte{}, b...):
		return len(b), nil
	case <-late:
		return 0, os.ErrDeadlineExceeded
	case <-l.closed:
		return 0, net.ErrClosed
	}
}

func (l *slowLine) Close() error {
	l.close.Do(func() { close(l.closed) })
	defer l.carriers.Wait()
	return l.Conn.Close()
}

// arrival is a message that reached the Relay whole.
type arrival struct {
	connection int
	after      time.Duration // since the Agent started
	size       int
	message    map[string]any
}

// askingRelay asks for the results of calls, all at once on the first
// connection. It drops what is not JSON, as the Relay does.
type askingRelay struct {
	calls     int
	allowed   time.Duration // for each call, or no deadline
	holdPongs bool          // something on the way answers pings only between messages
	handover  bool          // the Relay can hand calls over
	began     time.Time
	dropped   atomic.Int32
	garbled   atomic.Int32 // of these, not even text
	mu        sync.Mutex
	arrivals  []arrival
	connected int
}

func (r *askingRelay) seen(kind string) (found []arrival) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.arrivals {
		if a.message["type"] == kind {
			found = append(found, a)
		}
	}
	return found
}

func (r *askingRelay) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/agent" {
		w.WriteHeader(204)
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	r.mu.Lock()
	r.connected++
	connection := r.connected
	r.mu.Unlock()
	var held []string
	pong := conn.PingHandler()
	if r.holdPongs {
		conn.SetPingHandler(func(text string) error { held = append(held, text); return nil })
	}
	for first := true; ; first = false {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		for _, text := range held {
			pong(text)
		}
		held = nil
		var message map[string]any
		if json.Unmarshal(data, &message) != nil {
			r.dropped.Add(1)
			if !utf8.Valid(data) {
				r.garbled.Add(1)
			}
			continue
		}
		r.mu.Lock()
		r.arrivals = append(r.arrivals, arrival{connection, time.Since(r.began), len(data), message})
		r.mu.Unlock()
		if message["type"] == "hello" {
			clock := map[string]any{"type": "clock", "now": time.Now().UnixMilli()}
			if r.handover {
				clock["handover"] = 1
			}
			conn.WriteJSON(clock)
		}
		if !first || connection > 1 {
			continue
		}
		for n := range r.calls {
			call := map[string]any{"type": "call", "id": string(rune('a' + n)), "tool": "background_agent_status"}
			if r.allowed > 0 {
				call["expires_at"] = time.Now().Add(r.allowed).UTC().Format(time.RFC3339Nano)
			}
			conn.WriteJSON(call)
		}
	}
}

// wordyBackground answers a call with a result of so many words. No hello says it.
type wordyBackground struct {
	fakeBackground
	words string
}

func (b wordyBackground) Status(context.Context) service.Status {
	return service.Status{Supported: true, Service: "test", Detail: b.words}
}

// over runs an Agent on line for as long as it takes until done.
func (r *askingRelay) over(t *testing.T, line *slowLine, size int, restless bool, done func() bool) {
	t.Helper()
	r.on(t, line, size, done, func(a *Agent) { a.path.restless = restless })
}

// on is over for an Agent that set prepares.
func (r *askingRelay) on(t *testing.T, line *slowLine, size int, done func() bool, set func(*Agent)) {
	t.Helper()
	r.began = time.Now()
	live(t, r, wordyBackground{words: strings.Repeat("x", size)}, done, func(a *Agent) {
		a.dial = line.dial(a.dial)
		set(a)
	})
	synctest.Wait()
}

const megabyte = 1 << 20

// writerOver is a writer on line alone, without an Agent. The channel has the
// size of each message of a writeStep or more once the Relay has it.
func writerOver(t *testing.T, line *slowLine) (*relayWriter, <-chan int) {
	t.Helper()
	network := &memoryNetwork{accept: make(chan net.Conn), closed: make(chan struct{})}
	arrived := make(chan int, 1000)
	read := func(conn *websocket.Conn, each func(int)) {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			each(len(data))
		}
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil); err == nil {
			defer conn.Close()
			read(conn, func(size int) {
				if size >= writeStep {
					arrived <- size
				}
			})
		}
	})}
	go server.Serve(network)
	t.Cleanup(func() { server.Close() })
	conn, _, err := (&websocket.Dialer{NetDialContext: line.dial(network.dial)}).DialContext(t.Context(), "ws://relay.invalid/", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	writer := newRelayWriter(conn)
	conn.SetPongHandler(func(text string) error { writer.pace.answered(text); return nil })
	go read(conn, func(int) {})
	return writer, arrived
}
