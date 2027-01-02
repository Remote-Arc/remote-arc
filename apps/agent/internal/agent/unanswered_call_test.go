package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// stuckBackground answers a background_agent_status call only once released,
// whatever its context says, as a read from a drive that is gone does.
type stuckBackground struct {
	fakeBackground
	released chan struct{}
}

func (b *stuckBackground) Status(context.Context) service.Status {
	<-b.released
	return service.Status{}
}

// callingRelay is a Relay's side of the connection: it sends calls and
// keeps the answers.
type callingRelay struct {
	mu      sync.Mutex
	conns   int
	conn    *websocket.Conn
	answers map[string]map[string]any
}

// serve runs a until the test ends, and returns once it is connected.
func (r *callingRelay) serve(t *testing.T, a *Agent) {
	t.Helper()
	r.answers = map[string]map[string]any{}
	server := httptest.NewServer(r)
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	a.Config = config.Config{DeviceID: "calls", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(a.Config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("agent did not stop")
		}
		server.Close()
	})
	r.connected(t, 1)
}

func (r *callingRelay) connected(t *testing.T, times int) {
	t.Helper()
	if !r.wait(10*time.Second, func() bool { return r.conns == times }) {
		t.Fatalf("no connection number %d", times)
	}
}

func (r *callingRelay) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/agent" {
		w.WriteHeader(204)
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		r.mu.Lock()
		if frame["type"] == "hello" && r.conn != conn {
			r.conn, r.conns = conn, r.conns+1
		}
		if frame["type"] == "result" {
			r.answers[frame["id"].(string)] = frame
		}
		r.mu.Unlock()
	}
}

// wait is true once ready is, false when that takes longer than limit.
func (r *callingRelay) wait(limit time.Duration, ready func() bool) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		r.mu.Lock()
		ok := ready()
		r.mu.Unlock()
		if ok {
			return true
		}
	}
	return false
}

// call sends one that the Relay waits expires for.
func (r *callingRelay) call(t *testing.T, id, tool string, expires time.Duration) {
	t.Helper()
	r.send(t, map[string]any{"type": "call", "id": id, "tool": tool, "arguments": map[string]any{"path": "."},
		"expires_at": time.Now().Add(expires).UTC().Format(time.RFC3339Nano)})
}

func (r *callingRelay) send(t *testing.T, message map[string]any) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.conn.WriteJSON(message); err != nil {
		t.Fatal(err)
	}
}

// answer is the error a call was answered with, "" when it succeeded.
func (r *callingRelay) answer(t *testing.T, id string, limit time.Duration) string {
	t.Helper()
	if !r.wait(limit, func() bool { return r.answers[id] != nil }) {
		t.Fatalf("no answer to %s within %s", id, limit)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	text, _ := r.answers[id]["error"].(string)
	return text
}

// stuckAgent is one on which background_agent_status never ends until release.
func stuckAgent(t *testing.T) (a *Agent, release func()) {
	t.Helper()
	stuck := &stuckBackground{released: make(chan struct{})}
	a = New(config.Config{Mode: "managed"}, "test", false, nil)
	a.Background = stuck
	release = sync.OnceFunc(func() { close(stuck.released) })
	return a, release
}

const stuckTool = "background_agent_status"

// inABubble runs a against the relay without a network, in the synctest bubble it is
// called in: time passes only while everything waits for it, so the moment an answer
// comes is exact on any computer. It is a paused computer's Agent (begin), so its calls
// are of the kind that one still takes. The function it returns ends it.
func (r *callingRelay) inABubble(t *testing.T, background Background, set func(*Agent)) (end func()) {
	t.Helper()
	r.answers = map[string]map[string]any{}
	_, end = begin(t, r, background, set)
	r.connected(t, 1)
	return end
}

// answeredAfter is the answer to a call made this moment, which must come that much
// later and not a millisecond before.
func (r *callingRelay) answeredAfter(t *testing.T, id string, due time.Duration) string {
	t.Helper()
	time.Sleep(due - time.Millisecond)
	synctest.Wait()
	r.mu.Lock()
	early := r.answers[id]
	r.mu.Unlock()
	if early != nil {
		t.Fatalf("%s was answered before %s: %v", id, due, early)
	}
	time.Sleep(time.Millisecond)
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.answers[id] == nil {
		t.Fatalf("no answer to %s within %s", id, due)
	}
	text, _ := r.answers[id]["error"].(string)
	return text
}

// The AI waited for the Relay to give up, and learned nothing. The Agent now
// says itself, a second before the Relay stops listening, that the result is unknown.
func TestACallThatNeverEndsIsAnsweredInTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := &stuckBackground{released: make(chan struct{})}
		relay := &callingRelay{}
		defer relay.inABubble(t, stuck, func(*Agent) {})()
		release := sync.OnceFunc(func() { close(stuck.released) })
		defer release()
		relay.call(t, "stuck", stuckTool, 4*time.Second)
		// The Relay reads this start, and repeats nothing that has it.
		if got := relay.answeredAfter(t, "stuck", 3*time.Second); !strings.HasPrefix(got, "device call timed out: the computer started the operation") || !strings.Contains(got, "result is unknown") {
			t.Fatalf("answered %q", got)
		}
		// The next one is taken, and answered at once by what it asks for.
		relay.call(t, "next", startupSettingsTool, 45*time.Second)
		if got := relay.answer(t, "next", time.Second); !strings.HasPrefix(got, "STARTUP_SETTINGS_UNSUPPORTED") {
			t.Fatalf("a call after a stuck one: %q", got)
		}
	})
}

// A Mac holds a file up until a person answers its window. The AI hears so, and
// only for a call the Mac may have asked about.
func TestAFileCallThatAMacMayHoldUpSaysSo(t *testing.T) {
	a, release := stuckAgent(t)
	defer release()
	stuck := a.Background.(*stuckBackground).released
	a.performs = func(context.Context, protocol.Call, time.Duration) (any, error) { <-stuck; return nil, nil }
	defer func(was func(string, map[string]any) bool) { mayWaitForMac = was }(mayWaitForMac)
	mayWaitForMac = func(tool string, args map[string]any) bool {
		return tool == "read_file" && args["path"] == "/Users/alex/Documents/budget.md"
	}
	relay := &callingRelay{}
	relay.serve(t, a)
	for path, want := range map[string]string{
		"/Users/alex/Documents/budget.md":  errCallUnfinished.Error() + " " + execution.MacPromptMayWait,
		"/Users/alex/Projects/app/main.go": errCallUnfinished.Error(),
	} {
		relay.send(t, map[string]any{"type": "call", "id": path, "tool": "read_file", "arguments": map[string]any{"path": path},
			"expires_at": time.Now().Add(2 * time.Second).UTC().Format(time.RFC3339Nano)})
		if got := relay.answer(t, path, 4*time.Second); got != want {
			t.Errorf("%s: answered %q, want %q", path, got, want)
		}
	}
	if got := failureClass(errCallAtMacPrompt); got != failureClass(errCallUnfinished) {
		t.Errorf("the log says %q", got)
	}
}

// Answered, the calls no longer hold their places: a whole batch of them would
// otherwise stop the computer until it restarts.
func TestStuckCallsGiveTheirPlacesBack(t *testing.T) {
	a, release := stuckAgent(t)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	for i := range maxCalls {
		relay.call(t, fmt.Sprint(i), stuckTool, 4*time.Second)
	}
	for i := range maxCalls {
		if got := relay.answer(t, fmt.Sprint(i), 10*time.Second); got != errCallUnfinished.Error() {
			t.Fatalf("call %d answered %q", i, got)
		}
	}
	relay.call(t, "next", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "next", 10*time.Second); got != "" {
		t.Fatalf("a call after a full batch of stuck ones: %q", got)
	}
	if n := a.stuckCalls.Load(); n != maxCalls {
		t.Fatalf("%d calls counted as stuck, want %d", n, maxCalls)
	}
	// Each may hold a thread, so there is an end to them.
	a.stuckCalls.Add(maxStuckCalls - maxCalls)
	relay.call(t, "refused", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "refused", 10*time.Second); !strings.Contains(got, "nothing was started") {
		t.Fatalf("with %d stuck calls the next is answered %q", maxStuckCalls, got)
	}
	a.stuckCalls.Add(maxCalls - maxStuckCalls)
	release()
	if !relay.wait(10*time.Second, func() bool { return a.stuckCalls.Load() == 0 }) {
		t.Fatalf("%d calls still counted as stuck after they ended", a.stuckCalls.Load())
	}
}

// The end of a connection waited for its calls without an end, so the computer
// stayed offline until someone restarted it.
func TestAStuckCallDoesNotKeepTheComputerOffline(t *testing.T) {
	usual := callStopWait
	t.Cleanup(func() { callStopWait = usual })
	callStopWait = 100 * time.Millisecond
	a, release := stuckAgent(t)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	relay.call(t, "stuck", stuckTool, 45*time.Second)
	relay.call(t, "after", "get_file_info", 45*time.Second)
	relay.answer(t, "after", 10*time.Second) // so the stuck call has arrived too
	relay.mu.Lock()
	relay.conn.Close()
	relay.mu.Unlock()
	relay.connected(t, 2)
	relay.call(t, "again", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "again", 10*time.Second); got != "" {
		t.Fatalf("a call on the new connection: %q", got)
	}
}

// A call held up before its work began, here while the Agent reads whether it
// is still paired, is answered as not started. Its work must then never begin:
// the AI may have sent it again.
func TestACallGivenUpBeforeItBeganNeverBegins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var holding atomic.Bool
		var begun atomic.Int32
		held := make(chan struct{})
		resume := sync.OnceFunc(func() { close(held) })
		var a *Agent
		relay := &callingRelay{}
		defer relay.inABubble(t, activeBackground{}, func(agent *Agent) {
			a = agent
			a.Load = func() (config.Config, error) {
				if holding.Load() {
					<-held
				}
				return config.Load()
			}
			a.performs = func(context.Context, protocol.Call, time.Duration) (any, error) { begun.Add(1); return nil, nil }
		})()
		defer resume()
		relay.call(t, "first", work, 6*time.Second)
		if got := relay.answer(t, "first", time.Second); got != "" || begun.Load() != 1 {
			t.Fatalf("a call nothing holds up: %q, begun %d times", got, begun.Load())
		}
		holding.Store(true)
		relay.call(t, "held", work, 6*time.Second)
		if got := relay.answeredAfter(t, "held", 5*time.Second); got != errCallExpired.Error() {
			t.Fatalf("answered %q", got)
		}
		resume() // before the Relay's own deadline, so only the answer given stops it
		synctest.Wait()
		if n := a.stuckCalls.Load(); n != 0 {
			t.Fatalf("%d calls never ended", n)
		}
		if n := begun.Load(); n != 1 {
			t.Fatal("a call answered as not started began its work")
		}
	})
}
