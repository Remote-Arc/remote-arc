package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// uplink is the way to a Relay that takes bytes at a limited speed, or, once
// it is stalled, none.
type uplink struct {
	net.Listener
	speed   int  // bytes a second
	stops   bool // it takes nothing any more once a call is sent
	made    atomic.Int64
	stalled atomic.Int64 // the connections up to this one take nothing
	taken   atomic.Int64 // bytes so far
	pinged  atomic.Bool  // a ping came in the middle of the result
	acked   atomic.Bool  // a probe was answered
	// midway is what the Relay sends when a tenth of the result has come.
	midway []map[string]any
}

type uplinkConn struct {
	net.Conn
	way    *uplink
	number int64
	began  time.Time
	taken  int64
}

func (u *uplink) Accept() (net.Conn, error) {
	conn, err := u.Listener.Accept()
	if err != nil {
		return nil, err
	}
	_ = conn.(*net.TCPConn).SetReadBuffer(1 << 20)
	return &uplinkConn{Conn: conn, way: u, number: u.made.Add(1)}, nil
}

func (c *uplinkConn) Read(b []byte) (int, error) {
	for c.number <= c.way.stalled.Load() {
		time.Sleep(10 * time.Millisecond)
	}
	n, err := c.Conn.Read(b)
	if c.began.IsZero() {
		c.began = time.Now()
	}
	c.taken += int64(n)
	c.way.taken.Add(int64(n))
	// By the clock: a pause after each read would add up on a busy computer.
	time.Sleep(time.Until(c.began.Add(time.Duration(c.taken) * time.Second / time.Duration(c.way.speed))))
	return n, err
}

// agentBehind runs an Agent whose Relay is reached over way. It sends one
// read of a file of size bytes on each connection.
func agentBehind(t *testing.T, way *uplink, size int) (connections, results chan string) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	stall, limit, usual := writeStall, writeLimit, usualRhythm
	writeStall, usualRhythm.ping = 2*time.Second, 100*time.Millisecond
	file := filepath.Join(t.TempDir(), "large.txt")
	if err := os.WriteFile(file, []byte(strings.Repeat(strings.Repeat("x", 63)+"\n", size/64)), 0600); err != nil {
		t.Fatal(err)
	}
	connections, results = make(chan string, 100), make(chan string, 100)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent" {
			w.WriteHeader(204)
			return
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		connections <- "connected"
		pong := conn.PingHandler()
		conn.SetPingHandler(func(data string) error {
			if taken := way.taken.Load(); taken > int64(size/4) && taken < int64(size*3/4) {
				way.pinged.Store(true)
			}
			return pong(data)
		})
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		_ = conn.WriteJSON(map[string]any{"type": "call", "id": "large", "tool": "read_file", "arguments": map[string]any{"path": file, "length": size + 1}})
		if way.stops {
			way.stalled.Store(way.made.Load())
		}
		if way.midway != nil {
			go func() {
				for way.taken.Load() < int64(size/10) {
					time.Sleep(10 * time.Millisecond)
				}
				for _, message := range way.midway {
					_ = conn.WriteJSON(message)
				}
			}()
		}
		for {
			// Whole, then decoded: decoding it in small pieces as it comes slows
			// down with its size under the race detector.
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			frame = nil
			_ = json.Unmarshal(data, &frame)
			switch frame["type"] {
			case "result":
				results <- string(data)
			case "probe_ack":
				way.acked.Store(true)
			}
		}
	}))
	way.Listener = server.Listener
	server.Listener = way
	server.Start()
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	a := New(cfg, "test", false, nil)
	go func() { defer close(done); _ = a.Run(ctx) }()
	t.Cleanup(func() {
		way.stalled.Store(0)
		cancel()
		<-done
		server.CloseClientConnections()
		server.Close()
		writeStall, writeLimit, usualRhythm = stall, limit, usual
	})
	return connections, results
}

// The result takes several times as long as the way may stand still. It ended
// the connection, and so did every attempt after it.
func TestALargeResultOnASlowUplinkArrives(t *testing.T) {
	const size = 18 << 20
	way := &uplink{speed: 4 << 20}
	connections, results := agentBehind(t, way, size)
	select {
	case answer := <-results:
		if len(answer) < size {
			t.Fatalf("%d bytes arrived, not the file's %d: %.200s", len(answer), size, answer)
		}
	case <-time.After(60 * time.Second):
		t.Fatalf("no result; %d connections were made", len(connections))
	}
	if made := len(connections); made != 1 {
		t.Fatalf("%d connections were made for one result", made)
	}
	if !way.pinged.Load() {
		t.Fatal("no ping went out while the result did")
	}
}

// Everything else waits behind a message, so it cannot take for ever.
func TestAResultThatTakesTooLongIsGivenUp(t *testing.T) {
	usual := writeLimit
	writeLimit = time.Second
	t.Cleanup(func() { writeLimit = usual })
	connections, results := agentBehind(t, &uplink{speed: 1 << 20}, 16<<20)
	<-connections
	select {
	case <-connections:
	case <-results:
		t.Fatal("a result may take longer than the limit")
	case <-time.After(60 * time.Second):
		t.Fatal("the Agent does not give the result up")
	}
}

// A way that takes nothing at all is given up, as before.
func TestAnUplinkThatStoppedIsGivenUp(t *testing.T) {
	connections, _ := agentBehind(t, &uplink{speed: 64 << 20, stops: true}, 16<<20)
	<-connections
	select {
	case <-connections:
	case <-time.After(30 * time.Second):
		t.Fatal("the Agent keeps a connection that takes nothing")
	}
}

// While a result is on its way out, the Agent goes on reading. When it waited
// to answer a probe, it saw no answer to its own pings either, and gave up a
// connection that was well.
func TestAProbeDuringALargeResultDoesNotEndTheConnection(t *testing.T) {
	const size = 18 << 20
	usual := usualRhythm
	usualRhythm.silence = 5 * time.Second // the result takes nine
	t.Cleanup(func() { usualRhythm = usual })
	small := filepath.Join(t.TempDir(), "small.txt")
	if err := os.WriteFile(small, []byte("small file"), 0600); err != nil {
		t.Fatal(err)
	}
	way := &uplink{speed: 2 << 20, midway: []map[string]any{
		{"type": "probe", "id": "probe"},
		{"type": "call", "id": "small", "tool": "read_file", "arguments": map[string]any{"path": small}},
	}}
	connections, results := agentBehind(t, way, size)
	for _, want := range []string{"large", "small"} {
		select {
		case answer := <-results:
			if !strings.Contains(answer, `"id":"`+want+`"`) || strings.Contains(answer, `"error"`) {
				t.Fatalf("not the result of the %s call, after %d connections: %.200s", want, len(connections), answer)
			}
		case <-time.After(60 * time.Second):
			t.Fatalf("no result of the %s call; %d connections were made", want, len(connections))
		}
	}
	if made := len(connections); made != 1 {
		t.Fatalf("%d connections were made", made)
	}
	if !way.acked.Load() {
		t.Fatal("the probe was not answered")
	}
}

// Refusing a call does not hold up the reading either, however many come.
func TestRefusedCallsNeverWaitForALargeResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	busy, sent := make(chan struct{}), make(chan any, 2*maxReplies)
	reply, stopped := aside(ctx, func(answer any) error { <-busy; sent <- answer; return nil }, cancel)
	calls := &deviceCalls{agent: &Agent{}, ctx: ctx, reply: reply, places: make(chan struct{})}
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for range 2 * maxReplies {
			calls.accept(protocol.Call{ID: "refused"})
		}
	}()
	select {
	case <-accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("a refusal waits for the message before it")
	}
	close(busy)
	for range maxReplies {
		select {
		case answer := <-sent:
			if refused := answer.(map[string]any); refused["id"] != "refused" || refused["error"] != "Too many concurrent device calls." {
				t.Fatalf("not a refusal: %v", refused)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the refusals that had room are not sent")
		}
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("it goes on after the connection")
	}
}

// An answer that cannot be sent ends the connection, as any other does.
func TestAnAnswerThatCannotBeSentEndsTheConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reply, stopped := aside(ctx, func(any) error { return errors.New("broken") }, cancel)
	reply("answer")
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("it goes on after a failure")
	}
	if ctx.Err() == nil {
		t.Fatal("the connection goes on")
	}
}
