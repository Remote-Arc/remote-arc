package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/power"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// handoverRelay is the Relay's half of docs/business/dropped-connection-messages.zh.md:
// it asks each new connection what became of the calls it still waits for, and
// says when it has an answer.
type handoverRelay struct {
	t       *testing.T
	mu      sync.Mutex
	silent  bool // an older Relay, or one with this switched off
	forgets bool // it does not ask, as one that went back to an older release
	loses   bool // results never arrive, and all else does
	line    *relayLine
	lines   []*relayLine
	waiting []string                    // calls without an answer
	answers map[string][]map[string]any // every result it got, by call
	states  map[string][]string         // everything it was told, by call
	byes    []string
	open    bool // the rest of a test needs the Relay to take connections
	refuses int  // the status it answers instead, while it is not open; 503 when 0
}

type relayLine struct {
	conn *websocket.Conn
	mu   sync.Mutex // one writer at a time
	at   time.Time
	run  string
	got  []string // the types of its messages, in order, and the ids of results
	// deaf loses what the Agent says; lossy loses the calls sent to it, and
	// noAck does not say when an answer arrived.
	deaf, lossy, noAck bool
}

func (l *relayLine) send(v any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.conn.WriteJSON(v)
}

func newHandoverRelay(t *testing.T) *handoverRelay {
	return &handoverRelay{t: t, answers: map[string][]map[string]any{}, states: map[string][]string{}, open: true}
}

func (r *handoverRelay) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	r.mu.Lock()
	open, refuses := r.open, cmp.Or(r.refuses, 503)
	r.mu.Unlock()
	if request.URL.Path != "/agent" {
		w.WriteHeader(204)
		return
	}
	if !open {
		if refuses == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "10")
		}
		w.WriteHeader(refuses)
		return
	}
	conn, err := (&websocket.Upgrader{WriteBufferSize: 4 << 20, ReadBufferSize: 4 << 20}).Upgrade(w, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	line := &relayLine{conn: conn, at: time.Now()}
	greeted := false
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		// A message that was cut short is dropped, as the real one does (registry.ts).
		var frame map[string]any
		if json.Unmarshal(data, &frame) != nil {
			continue
		}
		r.mu.Lock()
		if line.deaf {
			r.mu.Unlock()
			continue
		}
		kind, _ := frame["type"].(string)
		id, _ := frame["id"].(string)
		var answers []any
		switch kind {
		case "hello":
			clock := map[string]any{"type": "clock", "now": time.Now().UnixMilli()}
			if !r.silent {
				clock["handover"] = 1
			}
			if !greeted {
				greeted = true
				line.run, _ = frame["device"].(map[string]any)["run"].(string)
				r.line, r.lines = line, append(r.lines, line)
				if !r.silent && !r.forgets {
					clock["waiting"] = append([]string{}, r.waiting...)
				}
			}
			answers = append(answers, clock)
		case "result":
			if r.loses {
				break
			}
			line.got = append(line.got, "result "+id)
			r.answers[id] = append(r.answers[id], frame)
			r.waiting = slices.DeleteFunc(r.waiting, func(other string) bool { return other == id })
			if !r.silent && !line.noAck {
				answers = append(answers, map[string]any{"type": "result_ack", "id": id})
			}
		case "call_states":
			line.got = append(line.got, "call_states")
			for _, state := range frame["states"].([]any) {
				said := state.(map[string]any)
				id, state := said["id"].(string), said["state"].(string)
				if state == "done" && said["ok"] != true {
					state += " with an error"
				}
				r.states[id] = append(r.states[id], state)
				if state != "running" && !strings.HasPrefix(state, "done") {
					r.waiting = slices.DeleteFunc(r.waiting, func(other string) bool { return other == id })
				}
			}
		case "bye":
			r.byes = append(r.byes, frame["reason"].(string))
		}
		r.mu.Unlock()
		for _, answer := range answers {
			line.send(answer)
		}
	}
}

// set changes how the Relay or its line behaves.
func (r *handoverRelay) set(change func(line *relayLine)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(r.line)
}

// call sends one that the Relay waits for that long.
func (r *handoverRelay) call(id, tool string, expires time.Duration) {
	r.mu.Lock()
	line := r.line
	r.waiting = append(r.waiting, id)
	lossy := line.lossy
	r.mu.Unlock()
	if !lossy {
		r.again(id, tool, expires)
	}
}

// again sends a call without waiting for it once more.
func (r *handoverRelay) again(id, tool string, expires time.Duration) {
	r.mu.Lock()
	line := r.line
	r.mu.Unlock()
	line.send(map[string]any{"type": "call", "id": id, "tool": tool, "expires_at": time.Now().Add(expires).UTC().Format(time.RFC3339Nano)})
	synctest.Wait()
}

// cut ends the connection, and returns once the Agent has made the next one.
func (r *handoverRelay) cut() time.Duration {
	r.mu.Lock()
	line, had := r.line, len(r.lines)
	r.mu.Unlock()
	line.conn.Close()
	began := time.Now()
	for {
		time.Sleep(10 * time.Millisecond)
		synctest.Wait()
		r.mu.Lock()
		again := len(r.lines) > had
		r.mu.Unlock()
		if again {
			return time.Since(began)
		}
	}
}

func (r *handoverRelay) connections() int {
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.lines)
}

func (r *handoverRelay) told(id string) []string {
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.states[id])
}

func (r *handoverRelay) answered(id string) (answers []any) {
	synctest.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, frame := range r.answers[id] {
		answers = append(answers, cmpAnswer(frame))
	}
	return answers
}

func cmpAnswer(frame map[string]any) any {
	if frame["error"] != nil {
		return "error: " + frame["error"].(string)
	}
	return frame["result"]
}

// bench does the calls' work: each lasts until the test ends it, or until it is
// stopped, and is counted.
type bench struct {
	mu      sync.Mutex
	did     map[string]int
	end     map[string]chan any
	stopped map[string]bool
	busy    int
	most    int
	slept   atomic.Int64 // how far the wall clock is ahead of every other
}

func newBench() *bench {
	return &bench{did: map[string]int{}, end: map[string]chan any{}, stopped: map[string]bool{}}
}

func (b *bench) perform(ctx context.Context, call protocol.Call, _ time.Duration) (any, error) {
	b.mu.Lock()
	b.did[call.ID]++
	b.busy++
	b.most = max(b.most, b.busy)
	end := make(chan any, 1)
	b.end[call.ID] = end
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.busy--; b.mu.Unlock() }()
	select {
	case result := <-end:
		if err, failed := result.(error); failed {
			return nil, err
		}
		return result, nil
	case <-ctx.Done():
		b.mu.Lock()
		b.stopped[call.ID] = true
		b.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (b *bench) finish(id string, result any) {
	b.mu.Lock()
	end := b.end[id]
	b.mu.Unlock()
	end <- result
	synctest.Wait()
}

func (b *bench) times(id string) int { b.mu.Lock(); defer b.mu.Unlock(); return b.did[id] }
func (b *bench) wasStopped(id string) bool {
	synctest.Wait()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stopped[id]
}

const work = "background_agent_status" // what a paused computer still does

// handing runs a scenario against an Agent whose lines are cut.
func handing(t *testing.T, scenario func(r *handoverRelay, b *bench, a *Agent), set ...func(*Agent)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r, b := newHandoverRelay(t), newBench()
		var agent *Agent
		ran := false
		live(t, r, activeBackground{}, func() bool {
			r.mu.Lock()
			connected := r.line != nil
			r.mu.Unlock()
			if connected && !ran {
				ran = true
				synctest.Wait()
				scenario(r, b, agent)
			}
			return ran
		}, func(a *Agent) {
			a.performs, agent = b.perform, a
			a.wallClock = func() time.Time { return time.Now().Add(time.Duration(b.slept.Load())) }
			for _, set := range set {
				set(a)
			}
		})
	})
}

func want[T any](t *testing.T, got, want T, about string) {
	t.Helper()
	if g, w := fmt.Sprintf("%#v", got), fmt.Sprintf("%#v", want); g != w {
		t.Fatalf("%s: %s, want %s", about, g, w)
	}
}

// Whatever is cut when, a call is done once at most, and "never" is only said of
// one that was not done.
func TestACallOutlivesItsConnection(t *testing.T) {
	t.Run("cut before it arrives", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.set(func(line *relayLine) { line.lossy = true })
			r.call("lost", work, 45*time.Second)
			r.cut()
			want(t, r.told("lost"), []string{"never"}, "what the Relay is told")
			// Then it must not run, should it still come.
			r.again("lost", work, 45*time.Second)
			want(t, b.times("lost"), 0, "times done")
			want(t, len(r.answered("lost")), 0, "answers")
		})
	})
	t.Run("cut during the work", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.cut()
			want(t, r.told("work"), []string{"running"}, "what the Relay is told")
			r.cut()
			b.finish("work", "made")
			want(t, r.told("work"), []string{"running", "running"}, "asked on each connection")
			want(t, r.answered("work"), []any{"made"}, "answers")
			want(t, b.times("work"), 1, "times done")
			want(t, r.line.run, r.lines[0].run, "one run of the Agent")
			want(t, len(r.line.run), 22, "length of its name")
		})
	})
	t.Run("cut when it is done and the answer is lost", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(line *relayLine) { line.deaf = true })
			b.finish("work", "made")
			want(t, len(r.answered("work")), 0, "answers before")
			r.cut()
			want(t, r.told("work"), []string{"done"}, "what the Relay is told")
			want(t, r.answered("work"), []any{"made"}, "answers")
			want(t, r.line.got, []string{"call_states", "result work"}, "in this order")
			want(t, b.times("work"), 1, "times done")
		})
	})
	t.Run("cut when it failed and the answer is lost", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(line *relayLine) { line.deaf = true })
			r.call("shown", work, 120*time.Second)
			b.finish("work", errors.New("no such folder"))
			b.finish("shown", protocol.Result{IsError: true})
			r.cut()
			want(t, r.told("work"), []string{"done with an error"}, "what the Relay is told")
			want(t, r.told("shown"), []string{"done with an error"}, "what the Relay is told of an error as a result")
			want(t, r.answered("work"), []any{"error: no such folder"}, "answers")
		})
	})
	t.Run("cut when it is done while there is no connection", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.line.conn.Close()
			time.Sleep(100 * time.Millisecond)
			b.finish("work", "made")
			time.Sleep(3 * time.Second)
			want(t, r.answered("work"), []any{"made"}, "answers")
			want(t, b.times("work"), 1, "times done")
		})
	})
	t.Run("cut when the answer arrived and nobody said so", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(line *relayLine) { line.noAck = true })
			b.finish("work", "made")
			want(t, r.answered("work"), []any{"made"}, "answers")
			r.cut()
			want(t, r.answered("work"), []any{"made"}, "answers after: nobody waits for it")
			want(t, a.calls.bytes, 0, "bytes still kept")
			r.again("work", work, 45*time.Second)
			want(t, b.times("work"), 1, "times done, though it came twice")
		})
	})
}

// What nobody waits for is stopped, and has no answer to give afterwards.
func TestWhatEndsWithTheConnection(t *testing.T) {
	stopsAll := func(t *testing.T, r *handoverRelay, b *bench) {
		t.Helper()
		if !b.wasStopped("work") {
			t.Fatal("the work goes on")
		}
		want(t, len(r.answered("work")), 0, "answers")
	}
	t.Run("the Relay cannot ask", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.set(func(*relayLine) { r.silent = true })
			r.cut() // from here on it is an older one
			r.call("work", work, 120*time.Second)
			r.call("told", work, 120*time.Second)
			b.finish("told", "made")
			want(t, a.calls.bytes, 0, "bytes kept for a Relay that never says it has them")
			r.cut()
			stopsAll(t, r, b)
			want(t, r.line.got, []string(nil), "messages about calls")
			want(t, r.byes, []string(nil), "goodbyes")
		})
	})
	t.Run("the Relay said once that it can and does not any more", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(*relayLine) { r.silent = true })
			time.Sleep(helloEvery + time.Second) // its next clock says so
			r.set(func(*relayLine) { r.open = false })
			r.line.conn.Close()
			time.Sleep(100 * time.Millisecond)
			stopsAll(t, r, b) // before there is another connection to say so
		})
	})
	t.Run("the next Relay does not ask", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(*relayLine) { r.forgets = true })
			r.cut()
			stopsAll(t, r, b)
		})
	})
	t.Run("the Relay asks about another", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.call("other", work, 120*time.Second)
			r.set(func(*relayLine) { r.waiting = []string{"other"} })
			r.cut()
			stopsAll(t, r, b)
			want(t, r.told("other"), []string{"running"}, "what the Relay is told of the other")
			// Later clocks carry no list, which means nothing.
			r.call("new", work, 120*time.Second)
			time.Sleep(helloEvery + time.Second)
			want(t, b.wasStopped("other") || b.wasStopped("new"), false, "stopped by a later clock")
		})
	})
	t.Run("the computer slept", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 10*time.Minute)
			b.slept.Store(int64(5 * time.Minute))
			time.Sleep(5 * time.Second)
			r.set(func(*relayLine) {
				if len(r.lines) != 2 {
					t.Error("the sleep went unnoticed")
				}
			})
			stopsAll(t, r, b)
			want(t, r.told("work"), []string{"gone"}, "what the Relay is told")
		})
	})
	t.Run("its time is up while there is no connection", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.set(func(*relayLine) { r.open = false })
			r.line.conn.Close()
			time.Sleep(3 * time.Second)
			want(t, b.wasStopped("work"), false, "stopped at once")
			b.slept.Store(int64(3 * time.Minute)) // and no other clock says so
			time.Sleep(3 * time.Second)
			stopsAll(t, r, b)
		})
	})
	t.Run("a tool that its owner watches", func(t *testing.T) {
		for tool, stays := range map[string]bool{"desktop_act": true, "desktop_unlock": true, "browser_runner_act": true, "start_process": false, "write_file": false} {
			want(t, endsWithLine(tool), stays, tool)
		}
		book := &callBook{}
		line := &deviceCalls{}
		stopped := map[string]bool{}
		now := time.Now()
		held := map[string]*heldCall{}
		for _, id := range []string{"moves", "moved", "builds"} {
			held[id] = book.enter(id, now.Add(time.Minute), now, line, id != "builds", func() { stopped[id] = true })
		}
		book.finish(held["moved"], json.RawMessage(`"done"`), true)
		book.left(line, true)
		want(t, stopped["moves"], true, "a click under way is stopped")
		want(t, stopped["builds"], false, "a command is stopped")
		next := &deviceCalls{}
		states := book.answerFor(next, []string{"moves", "moved", "builds"}, now)
		want(t, states, []toldState{{ID: "moves", State: callGone}, {ID: "moved", State: callDone, OK: true}, {ID: "builds", State: callRunning}}, "states")
	})
}

// Whoever ends the computer's work while the line is down ends it for good: the
// next connection hears that there is no answer, never that it is done.
func TestWorkIsEndedWhileTheLineIsDown(t *testing.T) {
	down := func(r *handoverRelay, status int) {
		r.set(func(line *relayLine) { r.open, r.refuses = false, status; line.conn.Close() })
	}
	t.Run("paused at the computer", func(t *testing.T) {
		screen := &ownerScreen{}
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("click", "desktop_act", 120*time.Second)
			r.call("build", "start_process", 120*time.Second)
			want(t, b.times("click")+b.times("build"), 2, "begun")
			down(r, 0)
			time.Sleep(500 * time.Millisecond)
			a.SetAIPaused(true)
			want(t, b.wasStopped("click"), true, "the action on the screen is stopped")
			// This pause is about the screen: commands go on, as they do on a line that holds.
			want(t, b.wasStopped("build"), false, "the command is stopped")
			r.set(func(*relayLine) { r.open = true })
			time.Sleep(3 * time.Second)
			want(t, r.told("click"), []string{"gone"}, "what the Relay is told of the action")
			want(t, r.told("build"), []string{"running"}, "what the Relay is told of the command")
			want(t, len(r.answered("click")), 0, "answers of the action")
			want(t, a.Desktop.AIPaused(), true, "still paused")
		}, func(a *Agent) {
			// Not in terminal mode, or it would look for this machine's video encoder.
			a.WakeOnly, a.Core, a.Desktop = false, execution.New("developer"), desktop.NewOn(screen)
		})
	})
	t.Run("left out by the plan", func(t *testing.T) {
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			r.call("work", work, 120*time.Second)
			r.call("made", work, 120*time.Second)
			r.set(func(line *relayLine) { line.deaf = true })
			b.finish("made", "made")
			down(r, 402)
			time.Sleep(3 * time.Second)
			want(t, b.wasStopped("work"), true, "the work is stopped")
			want(t, a.calls.bytes, 0, "bytes still kept")
			r.set(func(*relayLine) { r.open = true })
			time.Sleep(time.Minute)
			want(t, r.told("work"), []string{"gone"}, "what the Relay is told of the work")
			want(t, r.told("made"), []string{"gone"}, "what the Relay is told of what was done")
		})
	})
	// 4001 and 4003, on a line that holds: nothing outlives those.
	for code, stops := range map[int]bool{closeRevoked: true, closePlanLimit: true, 4002: false, websocket.CloseGoingAway: false} {
		t.Run(fmt.Sprint("closed with ", code), func(t *testing.T) {
			handing(t, func(r *handoverRelay, b *bench, a *Agent) {
				r.call("work", work, 120*time.Second)
				r.set(func(line *relayLine) {
					r.open = false
					line.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
				})
				time.Sleep(100 * time.Millisecond)
				want(t, b.wasStopped("work"), stops, "stopped at once")
			})
		})
	}
	// The Agent itself ends when the computer was removed, on the website or here.
	for _, how := range []string{"removed by its owner", "unpaired at the computer"} {
		t.Run(how, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r, b := newHandoverRelay(t), newBench()
				var agent *Agent
				ended, end := begin(t, r, activeBackground{}, func(a *Agent) { a.performs, agent = b.perform, a })
				defer end()
				time.Sleep(time.Second)
				r.call("work", work, 120*time.Second)
				if how == "removed by its owner" {
					down(r, 401)
				} else {
					down(r, 0)
					if err := config.Save(config.Config{Origin: "http://relay.invalid", Mode: "managed"}); err != nil {
						t.Fatal(err)
					}
				}
				began := time.Now()
				want(t, errors.Is(<-ended, ErrRevoked), true, "how the Agent ended")
				if took := time.Since(began); took > 5*time.Second {
					t.Fatalf("it ended after %s", took)
				}
				want(t, b.wasStopped("work"), true, "the work is stopped")
				want(t, agent.calls.answerFor(&deviceCalls{}, []string{"work"}, time.Now())[0].State, callGone, "what there is to say of it")
			})
		})
	}
}

// A large answer can break a poor line each time, so it is sent once more only,
// and after the small ones.
func TestALargeAnswerIsSentOnceMore(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		r.set(func(line *relayLine) { line.deaf = true })
		for _, id := range []string{"big", "small", "larger"} {
			r.call(id, work, 125*time.Second)
		}
		b.finish("big", strings.Repeat("x", bigAnswer))
		b.finish("larger", strings.Repeat("x", 2*bigAnswer))
		b.finish("small", "made")
		r.cut()
		want(t, r.told("big"), []string{"done"}, "told")
		synctest.Wait()
		want(t, r.line.got, []string{"call_states", "result small", "result big", "result larger"}, "the small one first")

		r.set(func(*relayLine) { r.loses = true })
		for _, id := range []string{"big2", "small2"} {
			r.call(id, work, 125*time.Second)
		}
		b.finish("big2", strings.Repeat("x", bigAnswer))
		b.finish("small2", "made")
		for range 3 {
			r.cut()
		}
		want(t, r.told("big2"), []string{"done", "done", "done"}, "told of the big one")
		want(t, r.told("small2"), []string{"done", "done", "done"}, "told of the small one")
		r.set(func(*relayLine) { r.loses = false })
		r.cut()
		want(t, r.answered("big2"), []any{"error: " + resultTooLarge(bigAnswer+len(`{"id":"big2","result":"","type":"result"}`))}, "answers of the big one")
		want(t, r.answered("small2"), []any{"made"}, "answers of the small one")
	})
}

// While something is owed the next connection is not long in coming, however
// often the line was lost before; and when nothing is, the wait is as ever.
func TestTheNextConnectionComesSoonWhileSomethingIsOwed(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		for range 6 {
			r.cut()
		}
		if waited := r.cut(); waited < 25*time.Second {
			t.Fatalf("with nothing owed it came back after %s", waited)
		}
		r.call("work", work, 125*time.Second)
		for range 4 {
			if waited := r.cut(); waited > 2*time.Second+100*time.Millisecond {
				t.Fatalf("it came back after %s", waited)
			}
		}
		want(t, b.wasStopped("work"), false, "stopped")
	})
}

// lines gives each connection its own line, and the last one to all that follow.
func lines(a *Agent, each ...*slowLine) {
	straight, made := a.dial, 0
	a.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		line := each[min(made, len(each)-1)]
		made++
		return line.dial(straight)(ctx, network, address)
	}
}

// A line that dies under a large answer looks slower and slower, and the answer is
// given up as too large for it. When the computer is back in time on a line that is
// well, the AI gets the answer after all, and in any case one answer only.
func TestAnAnswerGivenUpOnADyingLineComesOverTheNext(t *testing.T) {
	const size = 3 * megabyte
	well := slowLine{speed: 256 << 10, delay: 20 * time.Millisecond} // 12 seconds for it
	dying := slowLine{speed: well.speed, delay: well.delay, freezes: size / 4}
	slow := slowLine{speed: 40 << 10, delay: well.delay}
	for name, c := range map[string]struct {
		lines []*slowLine
		want  string
	}{
		"which is well": {[]*slowLine{&dying, &well}, "whole"},
		"which dies as well, before one that is well": {[]*slowLine{&dying, &dying, &well}, "too large"},
		"which is slow": {[]*slowLine{&dying, &slow}, "too large"},
	} {
		t.Run(name, func(t *testing.T) {
			handing(t, func(r *handoverRelay, b *bench, a *Agent) {
				r.call("work", work, 60*time.Second)
				b.finish("work", strings.Repeat("x", size))
				for _, line := range c.lines {
					if line == &dying {
						time.Sleep(12 * time.Second)
						want(t, len(r.answered("work")), 0, "answers over a dying line")
						r.cut()
					}
				}
				time.Sleep(time.Minute)
				answers := r.answered("work")
				want(t, len(answers), 1, "answers")
				got := "whole"
				if text := fmt.Sprint(answers[0]); strings.HasPrefix(text, "error: RESULT_TOO_LARGE_FOR_CONNECTION") {
					got = "too large"
				} else if len(text) != size {
					t.Fatalf("%.200s", text)
				}
				want(t, got, c.want, "the answer")
				want(t, r.connections(), len(c.lines), "connections: giving an answer up ends none")
				want(t, a.calls.bytes, 0, "bytes still kept")
			}, func(a *Agent) { lines(a, c.lines...) })
		})
	}
}

// A large answer can wait for its turn until nobody waits for it. It then leaves
// the line to those behind it. A small one goes out late as well.
func TestAnAnswerThatIsTooLateLeavesTheLine(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		for id, waits := range map[string]time.Duration{"first": 120, "late": 15, "late small": 15, "next": 120} {
			r.call(id, work, waits*time.Second)
		}
		b.finish("first", strings.Repeat("x", 3*megabyte/2)) // 25 seconds on this line
		b.finish("late", strings.Repeat("x", 3*megabyte))
		b.finish("late small", "made")
		b.finish("next", "made")
		began := time.Now()
		for len(r.answered("next")) == 0 {
			time.Sleep(100 * time.Millisecond)
			if time.Since(began) > 30*time.Second {
				t.Fatal("the next answer waits behind one that nobody waits for")
			}
		}
		if took := time.Since(began); took < 15*time.Second {
			t.Fatalf("the line was free after %s, so nothing was late", took)
		}
		time.Sleep(time.Minute)
		want(t, len(r.answered("first")), 1, "answers of the first")
		want(t, len(r.answered("late")), 0, "answers of the late one")
		want(t, r.answered("late small"), []any{"made"}, "answers of the small one")
		want(t, a.calls.bytes, 0, "bytes still kept")
		want(t, r.connections(), 1, "connections")
	}, func(a *Agent) { a.dial = (&slowLine{speed: 60 << 10, delay: 50 * time.Millisecond}).dial(a.dial) })
}

// A Relay that asks a computer to wait is obeyed, whatever is owed.
func TestTheNextConnectionWaitsWhenItIsAskedTo(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		r.call("work", work, 125*time.Second)
		r.set(func(line *relayLine) { r.open, r.refuses = false, http.StatusTooManyRequests; line.conn.Close() })
		time.Sleep(3 * time.Second) // it was refused by now
		r.set(func(*relayLine) { r.open = true })
		time.Sleep(6 * time.Second)
		want(t, r.connections(), 1, "connections before the ten seconds are up")
		time.Sleep(6 * time.Second)
		want(t, r.connections(), 2, "connections once they are")
		want(t, r.told("work"), []string{"running"}, "what the Relay is told")
	})
	for header, waits := range map[string]time.Duration{"": 0, "10": 10 * time.Second, "-5": 0, "soon": 0, "86400": 30 * time.Second, "99999999999999999999": 30 * time.Second} {
		want(t, retryAfter(&http.Response{Header: http.Header{"Retry-After": {header}}}), waits, "Retry-After: "+header)
	}
}

type quietHelper struct{}

func (quietHelper) Stop() {}

// A routine keeps its computer awake for minutes at a time. A lost line does not
// let it sleep under the work that goes on, and does when nothing goes on.
func TestTheComputerStaysAwakeOverAConnectionThatIsHandedOver(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		a.awake.Platform = "linux"
		a.awake.Launch = func(string, []string) (power.Helper, error) { return quietHelper{}, nil }
		if _, err := a.awake.Set("routine", 180); err != nil {
			t.Fatal(err)
		}
		r.cut()
		want(t, a.awake.Status()["leased_tasks"], any(1), "leases after the line was lost")
		r.set(func(*relayLine) { r.silent = true })
		time.Sleep(helloEvery + time.Second)
		r.cut()
		want(t, a.awake.Status()["leased_tasks"], any(0), "leases after a line that cannot be handed over")
	})
}

// The Agent's end: what is done arrives, what is not has no answer, and the
// Relay need not wait.
func TestTheAgentSaysGoodbye(t *testing.T) {
	for _, updating := range []bool{false, true} {
		var relay *handoverRelay
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			relay = r
			a.updating.Store(updating)
			r.call("work", work, 120*time.Second)
			r.call("made", work, 120*time.Second)
			b.finish("made", "made")
		})
		reason := map[bool]string{false: "stop", true: "update"}[updating]
		want(t, relay.byes, []string{reason}, "goodbyes")
		want(t, relay.answers["work"] == nil, true, "no answer for what was stopped")
	}
}

// The places are the Agent's: calls that outlive a connection still take theirs.
func TestCallsKeepTheirPlacesOverAConnection(t *testing.T) {
	handing(t, func(r *handoverRelay, b *bench, a *Agent) {
		for i := range maxCalls {
			r.call(fmt.Sprint("first ", i), work, 120*time.Second)
		}
		r.cut()
		r.call("one more", work, 120*time.Second)
		want(t, r.answered("one more"), []any{"error: Too many concurrent device calls."}, "answers")
		b.finish("first 0", "made")
		r.call("then", work, 120*time.Second)
		want(t, b.times("then"), 1, "times done once there is room")
		want(t, b.most, maxCalls, "at once")
		// The refusal is an answer: the Relay that lost it is not told "never".
		r.set(func(line *relayLine) { line.deaf = true })
		r.call("refused", work, 120*time.Second)
		r.cut()
		want(t, r.told("refused"), []string{"done with an error"}, "told of the refusal")
		want(t, r.answered("refused"), []any{"error: Too many concurrent device calls."}, "answers")
	})
}

// The book has an end. While a call it forgot may still be asked about, it does
// not say "never" of one it does not know.
func TestTheBookNeverGuesses(t *testing.T) {
	book, line, now := &callBook{}, &deviceCalls{}, time.Now()
	stop := func() {}
	first := book.enter("first", now.Add(time.Minute), now, line, false, stop)
	book.finish(first, json.RawMessage(`1`), true)
	for i := range maxKnownCalls {
		book.finish(book.enter(fmt.Sprint(i), now.Add(30*time.Second), now, line, false, stop), json.RawMessage(`1`), true)
	}
	want(t, len(book.calls), maxKnownCalls, "calls it knows")
	said := func(id string, at time.Time) callState {
		book.steady = func() time.Time { return at }
		return book.answerFor(line, []string{id}, at)[0].State
	}
	want(t, said("first", now), callGone, "one it forgot")
	want(t, said("unknown", now.Add(59*time.Second)), callGone, "one it does not know, while the first may be asked about")
	want(t, said("unknown", now.Add(61*time.Second)), callNever, "one it does not know, later")
	if book.enter("unknown", now.Add(2*time.Minute), now, line, false, stop) != nil {
		t.Fatal("a call that never came is taken after all")
	}
	// One that is worked on is not forgotten, however many come after it, so what
	// its answer takes is given back.
	busy := &callBook{}
	long := busy.enter("long", now.Add(time.Minute), now, line, false, stop)
	for i := range maxKnownCalls + 10 {
		busy.finish(busy.enter(fmt.Sprint(i), now.Add(30*time.Second), now, line, false, stop), json.RawMessage(`1`), true)
	}
	want(t, len(busy.order), maxKnownCalls, "calls it knows")
	busy.finish(long, json.RawMessage(`"made"`), true)
	want(t, busy.answerFor(line, []string{"long"}, now)[0].State, callDone, "told of it")
	for id := range busy.calls {
		busy.arrived(id)
	}
	want(t, busy.bytes, 0, "bytes kept once all have arrived")
	// Calls are forgotten by themselves five minutes after their time was up.
	book.steady = func() time.Time { return now.Add(6 * time.Minute) }
	book.enter("later", now.Add(7*time.Minute), now.Add(6*time.Minute), line, false, stop)
	if len(book.calls) > 3 {
		t.Fatalf("%d calls are still known", len(book.calls))
	}
	// Answers that nobody has fetched take 32 MB at most, and the oldest goes first.
	book = &callBook{}
	big := json.RawMessage(strings.Repeat("x", 12<<20))
	for _, id := range []string{"a", "b", "c"} {
		book.finish(book.enter(id, now.Add(time.Minute), now, line, false, stop), big, true)
	}
	short := tooLargeAnswer("a", len(big))
	want(t, book.bytes, 24<<20+len(short), "bytes kept")
	want(t, book.answerFor(line, []string{"a", "b", "c"}, now), []toldState{{ID: "a", State: callDone, OK: true}, {ID: "b", State: callDone, OK: true}, {ID: "c", State: callDone, OK: true}}, "states")
	want(t, string(book.calls["a"].answer), string(short), "what the first is answered with: it is done, and its result too large")
	// Small ones have nothing shorter to say, so the oldest are gone.
	book = &callBook{}
	small := json.RawMessage(strings.Repeat("x", bigAnswer))
	for i := range maxAnswers/bigAnswer + 1 {
		book.finish(book.enter(fmt.Sprint(i), now.Add(time.Minute), now, line, false, stop), small, true)
	}
	want(t, book.bytes, maxAnswers, "bytes of small ones kept")
	want(t, book.answerFor(line, []string{"0", "1"}, now), []toldState{{ID: "0", State: callGone}, {ID: "1", State: callDone, OK: true}}, "states")
}

// Somebody sets the computer's clock, or it corrects itself, by any amount. A call
// that was read is never said not to have come for that.
func TestAChangedClockForgetsNoCall(t *testing.T) {
	for _, jump := range []time.Duration{6 * time.Minute, 3 * time.Hour, -3 * time.Hour, 100 * 365 * 24 * time.Hour} {
		for _, reconnects := range []bool{false, true} {
			t.Run(fmt.Sprint(jump, " reconnects ", reconnects), func(t *testing.T) {
				start := time.Now()
				steady := start
				book := &callBook{steady: func() time.Time { return steady }}
				first, second := &deviceCalls{}, &deviceCalls{}
				enter := func(id string, now time.Time) *heldCall {
					return book.enter(id, now.Add(2*time.Minute), now, first, id == "clicks", func() {})
				}
				book.finish(enter("made", start), json.RawMessage(`"made"`), true)
				enter("runs", start)
				enter("clicks", start)
				// The clock was set back just before this one came, so its end looks far off.
				book.finish(book.enter("odd", start.Add(3*time.Hour), start, first, false, func() {}), json.RawMessage(`"odd"`), true)
				steady = start.Add(10 * time.Second)
				now := steady.Add(jump)
				// Another call comes after the clock has changed, on the line that is about to break.
				book.finish(enter("newer", now), json.RawMessage(`"newer"`), true)
				book.left(first, true)
				if reconnects {
					book.expire(now)
				}
				ids := []string{"lost", "made", "lost too", "runs", "clicks", "newer", "lost"}
				told := map[string]callState{}
				for _, said := range book.answerFor(second, ids, now) {
					told[said.ID] = said.State
				}
				gone := reconnects && jump > 0
				want(t, told, map[string]callState{
					"lost": callNever, "lost too": callNever, "clicks": callGone, "newer": callDone,
					"made": map[bool]callState{true: callGone, false: callDone}[gone],
					"runs": map[bool]callState{true: callGone, false: callRunning}[gone],
				}, "states")
				// By the steady clock they are forgotten as ever.
				steady = start.Add(20 * time.Minute)
				enter("last", now.Add(20*time.Minute))
				if len(book.calls) > 2 {
					t.Errorf("%d calls are still known", len(book.calls))
				}
			})
		}
	}
}

// A large answer counts as sent once it goes out. While it waits for its turn a
// line that breaks says nothing about it. One that was given up goes out once
// more as well, when the Relay has not got the short answer in its place.
func TestALargeAnswerThatDidNotGoOut(t *testing.T) {
	now := time.Now()
	large := json.RawMessage(strings.Repeat("x", bigAnswer+1))
	kept := func(book *callBook) string { answer, _ := book.answer(book.calls["work"]); return string(answer) }
	again := func(book *callBook, from, to *deviceCalls) {
		t.Helper()
		book.left(from, true)
		want(t, book.answerFor(to, []string{"work"}, now), []toldState{{ID: "work", State: callDone, OK: true}}, "told")
		want(t, len(book.told(to)), 1, "answers that follow")
	}
	first, second, third, fourth := &deviceCalls{}, &deviceCalls{}, &deviceCalls{}, &deviceCalls{}
	book := &callBook{}
	call := book.enter("work", now.Add(time.Minute), now, first, false, func() {})
	book.finish(call, large, true)
	book.begun(call)
	again(book, first, second) // it broke this line
	again(book, second, third) // which broke before its turn came
	want(t, kept(book), string(large), "answer")
	book.begun(call)
	again(book, third, fourth)
	want(t, kept(book), string(tooLargeAnswer("work", len(large))), "answer once it broke two lines")

	// The writer says so when its turn comes, which never does on a line that broke.
	writer := newRelayWriter(nil)
	writer.turn <- struct{}{} // another message is going out
	over, end := context.WithCancel(t.Context())
	end()
	writer.ctx = over
	if err := writer.sendResult("work", large, time.Time{}, func() { t.Error("it counts as sent") }); err == nil {
		t.Error("it went out")
	}

	// The writer gave it up on a line that holds.
	agent := &Agent{}
	line := &deviceCalls{agent: agent, sendResult: func(_ string, _ json.RawMessage, _ time.Time, begins func()) error { begins(); return errGivenUp }}
	line.handsOver.Store(true)
	book = &agent.calls
	call = book.enter("work", now.Add(time.Minute), now, line, false, func() {})
	book.finish(call, large, true)
	line.deliver(call)
	again(book, line, second)
	want(t, kept(book), string(large), "answer once it was given up")
	book.begun(call)
	again(book, second, third)
	want(t, kept(book), string(tooLargeAnswer("work", len(large))), "answer once it was given up twice")
	want(t, book.bytes, len(tooLargeAnswer("work", len(large))), "bytes kept")
	book.arrived("work")
	want(t, book.bytes, 0, "bytes kept once the Relay has the short one")
}

// What happens in the moments between two steps, one at a time.
func TestTheBookBetweenTwoSteps(t *testing.T) {
	now := time.Now()
	old, next := &deviceCalls{}, &deviceCalls{}
	book := &callBook{}
	enter := func(id string, line *deviceCalls) *heldCall {
		return book.enter(id, now.Add(time.Minute), now, line, false, func() {})
	}
	made := json.RawMessage(`"made"`)

	// It ends after the Relay was told that it runs, and before that has gone out.
	call := enter("moved", old)
	book.left(old, true)
	want(t, book.answerFor(next, []string{"moved"}, now)[0].State, callRunning, "told of it")
	want(t, book.finish(call, made, true) == nil, true, "it waits for the states to go first")
	want(t, book.finish(enter("brought", next), made, true) == next, true, "one that this connection brought does not")
	due := book.told(next)
	want(t, len(due) == 1 && due[0] == call, true, "then it goes out, and only it")
	want(t, len(book.told(next)), 0, "once")

	// It arrived, or went to a Relay that did not say so, and is asked about.
	book.arrived("moved")
	book.left(next, true)
	want(t, book.answerFor(old, []string{"moved"}, now)[0].State, callGone, "told of one without an answer")

	// It ends by itself just as it is stopped.
	call = enter("stopped", old)
	book.left(old, false)
	want(t, book.finish(call, made, true) == nil, true, "nobody hears of it")
	want(t, book.answerFor(next, []string{"stopped"}, now)[0].State, callGone, "told of it")
}

// Lines that are cut at any moment, in either direction, under a clock that is
// changed now and then: each call is done once at most, and the Relay hears of
// each what is so.
func TestCutLinesNeverDoACallTwice(t *testing.T) {
	for seed := range uint64(40) {
		random := rand.New(rand.NewPCG(seed, 9))
		handing(t, func(r *handoverRelay, b *bench, a *Agent) {
			running := []string{}
			for step := range 40 {
				switch pick := random.IntN(11); {
				case pick < 5:
					id := fmt.Sprint("call ", step)
					r.call(id, work, 120*time.Second)
					if b.times(id) > 0 {
						running = append(running, id)
					}
				case pick < 7 && len(running) > 0:
					i := random.IntN(len(running))
					b.finish(running[i], running[i])
					running = slices.Delete(running, i, i+1)
				case pick == 7:
					r.set(func(line *relayLine) {
						line.deaf, line.lossy, line.noAck = random.IntN(2) == 0, random.IntN(2) == 0, random.IntN(2) == 0
					})
				case pick == 8:
					b.slept.Add(int64(random.IntN(41)-20) * int64(time.Minute))
				default:
					r.cut()
				}
				time.Sleep(time.Duration(random.IntN(1500)) * time.Millisecond)
			}
			r.cut()
			for id, did := range b.did {
				if did != 1 {
					t.Fatalf("seed %d: %s was done %d times", seed, id, did)
				}
				if told := r.told(id); slices.Contains(told, "never") {
					t.Fatalf("seed %d: %s was done and the Relay was told %v", seed, id, told)
				}
				for _, answer := range r.answered(id) {
					if answer != id {
						t.Fatalf("seed %d: %s was answered %v", seed, id, answer)
					}
				}
			}
			for id, told := range r.states {
				if b.times(id) > 0 || slices.Equal(told, []string{"never"}) {
					continue
				}
				// Or it was refused: by the changed clock its time was up when it came.
				answers := r.answered(id)
				if slices.Contains(told, "never") || slices.Contains(told, "running") ||
					len(answers) > 0 && answers[0] != any("error: "+errCallExpired.Error()) {
					t.Fatalf("seed %d: %s was not done and the Relay was told %v and answered %v", seed, id, told, answers)
				}
			}
		})
	}
}
