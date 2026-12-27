package execution

// A background command of the paired Agent has a small process of its own, its
// watcher. It starts the command, collects the output, keeps the time and stops the
// command. The Agent is its guest: when a new release takes the Agent's place, the
// watcher and the command stay, and the new Agent finds them (process_watched.go).
//
// The watcher decides nothing. The Agent has checked the command (the delete guard,
// the approval, the plan's allowance) before there is a watcher, and hands it over
// once, on standard input. Whoever connects later can hear about the command, read
// its output and stop it, and cannot start another. The output stays in memory, as
// in the Agent: what is on the disk is only the socket.

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// WatchArgument makes the Agent's program a watcher. Not in --help.
const WatchArgument = "--watch-command"

// aloneFor is how long a watcher waits for an Agent before it stops the command.
// Shorter would end work of days when an Agent does not come back at once, and
// longer would leave a command that nobody can see.
var aloneFor = 24 * time.Hour

// watchOrder is the one command that a watcher is given.
type watchOrder struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	Cwd     string `json:"cwd,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
	Secret  string `json:"secret,omitempty"`
	// Deletes is the batch of deleted files that is settled when the command ends.
	Deletes string `json:"deletes,omitempty"`
	Socket  string `json:"socket"`
	Version string `json:"version,omitempty"`
	Device  string `json:"device,omitempty"`
}

// watchBegin is the second and last thing on standard input. Without it the command
// does not start, so an Agent that hears nothing before it may start it another way.
type watchBegin struct {
	Begin bool `json:"begin"`
}

// watchReply is what the watcher prints: ready, then started or an error.
type watchReply struct {
	Ready   bool   `json:"ready,omitempty"`
	Started bool   `json:"started,omitempty"`
	Error   string `json:"error,omitempty"`
}

// watchFrame is one message on the socket. A watcher outlives the release that
// started it, so later releases may add fields and types, and never change these.
//
// From the watcher: about, then out and err, then ended. To it: stop, and seen once
// the Agent has what the command ended with.
type watchFrame struct {
	Type string `json:"type"`

	About *watchAbout `json:"about,omitempty"`
	Data  []byte      `json:"data,omitempty"`
	// Cut: the command printed more than is kept.
	Cut   bool        `json:"cut,omitempty"`
	Ended *watchEnded `json:"ended,omitempty"`
}

type watchAbout struct {
	ID      string    `json:"id"`
	Command string    `json:"command"`
	Cwd     string    `json:"cwd,omitempty"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	Deletes string    `json:"deletes,omitempty"`
	// Version is the release whose program the watcher runs, so it is not removed.
	Version string `json:"version,omitempty"`
	// Device is the pairing that the command was started for.
	Device string `json:"device,omitempty"`
}

type watchEnded struct {
	At     time.Time `json:"at"`
	Code   *int      `json:"code"`
	Signal string    `json:"signal,omitempty"`
}

type watcher struct {
	order   watchOrder
	command *managed

	mu     sync.Mutex
	guests int
	// moved is told when a guest comes or goes.
	moved chan struct{}
	seen  chan struct{}
	once  sync.Once
}

// Watch is the whole life of a watcher. It returns the program's exit code.
func Watch(in io.Reader, out io.Writer) int {
	told, says := json.NewDecoder(in), json.NewEncoder(out)
	var order watchOrder
	if told.Decode(&order) != nil {
		return 1
	}
	listener, err := listenForAgent(order.Socket)
	if err != nil {
		_ = says.Encode(watchReply{Error: err.Error()})
		return 1
	}
	defer os.Remove(order.Socket)
	defer listener.Close()
	letGo, err := holdTree()
	if err != nil {
		_ = says.Encode(watchReply{Error: err.Error()})
		return 1
	}
	var begin watchBegin
	if says.Encode(watchReply{Ready: true}) != nil || told.Decode(&begin) != nil || !begin.Begin {
		return 1
	}
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, os.Interrupt, syscall.SIGTERM)
	// An Agent that ends now leaves a pipe that nobody reads. That must not end the
	// watcher. Ignored outright, the signal would be ignored in the command as well.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	w := &watcher{order: order, moved: make(chan struct{}, 1), seen: make(chan struct{})}
	if w.command, err = launch(context.Background(), order.Command, order.Cwd, order.Secret, true); err != nil {
		_ = says.Encode(watchReply{Error: err.Error()})
		return 1
	}
	w.command.id = order.ID
	go func() { w.command.collect(); close(w.command.done) }()
	if order.Seconds > 0 {
		go w.command.endAfter(time.Duration(order.Seconds) * time.Second)
	}
	go w.receive(listener)
	_ = says.Encode(watchReply{Started: true})
	itself := w.untilDone(stopped)
	listener.Close()
	os.Remove(order.Socket)
	if itself {
		// It ended by itself. A server that it left running is not the watcher's.
		letGo()
	}
	return 0
}

// untilDone returns when there is nothing left to watch or to tell. It reports
// whether the command ended without being stopped here.
func (w *watcher) untilDone(stopped <-chan os.Signal) bool {
	alone := time.NewTimer(aloneFor)
	defer alone.Stop()
	for {
		select {
		case <-w.moved:
			w.mu.Lock()
			guests := w.guests
			w.mu.Unlock()
			if alone.Stop(); guests == 0 {
				alone.Reset(aloneFor)
			}
			continue
		case <-w.seen:
		case <-alone.C:
			w.command.stopAndWait()
		case <-stopped:
			w.command.stopAndWait()
			// Whoever listens still hears how it ended.
			select {
			case <-w.seen:
			case <-time.After(time.Second):
			}
		}
		return !w.command.stopped.Load()
	}
}

func (w *watcher) receive(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go w.serve(conn)
	}
}

func (w *watcher) guest(change int) {
	w.mu.Lock()
	w.guests += change
	w.mu.Unlock()
	select {
	case w.moved <- struct{}{}:
	default:
	}
}

// serve tells one Agent about the command from its beginning, and stops it when asked.
func (w *watcher) serve(conn net.Conn) {
	defer conn.Close()
	w.guest(+1)
	defer w.guest(-1)
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for heard := json.NewDecoder(conn); ; {
			var frame watchFrame
			if heard.Decode(&frame) != nil {
				return
			}
			switch frame.Type {
			case "stop":
				go w.command.stopAndWait()
			case "seen":
				select {
				case <-w.command.done:
					w.once.Do(func() { close(w.seen) })
				default: // it has not ended, so nobody can have seen the end
				}
			}
		}
	}()
	m, says := w.command, json.NewEncoder(conn)
	about := &watchAbout{ID: m.id, Command: m.command, Cwd: m.cwd, PID: m.pid, Started: m.started, Deletes: w.order.Deletes, Version: w.order.Version, Device: w.order.Device}
	if says.Encode(watchFrame{Type: "about", About: about}) != nil {
		return
	}
	streams := []*watchedStream{{kind: "out", from: &m.out}, {kind: "err", from: &m.err}}
	for _, s := range streams {
		s.hide = secretIn(w.order.Secret)
	}
	for ended := false; !ended; {
		// Asked for before the output is read, so nothing is printed in between unseen.
		out, err := m.out.more(), m.err.more()
		select {
		case <-m.done:
			ended = true
		default:
		}
		for _, s := range streams {
			if s.send(says, ended) != nil {
				return
			}
		}
		if ended {
			break
		}
		select {
		case <-gone:
			return
		case <-m.done:
			continue
		case <-out:
		case <-err:
		}
		select { // what is printed together goes together
		case <-m.done:
		case <-time.After(watchPace):
		}
	}
	m.mu.Lock()
	end := &watchEnded{At: *m.ended, Code: m.code}
	end.Signal, _ = m.signal.(string)
	m.mu.Unlock()
	if says.Encode(watchFrame{Type: "ended", Ended: end}) == nil {
		<-gone
	}
}

// watchPace is how often new output goes to the Agent, at most.
const watchPace = 50 * time.Millisecond

// watchedStream is how much of one output an Agent has.
type watchedStream struct {
	kind string
	from *cappedBuffer
	sent int
	cut  bool
	hide hiding
}

func (s *watchedStream) send(says *json.Encoder, last bool) error {
	const most = 64 * 1024
	for {
		data, cut := s.from.after(s.sent, most)
		s.sent += len(data)
		more := len(data) == most
		shown := s.hide.next(data, last && !more)
		if len(shown) > 0 || cut != s.cut {
			s.cut = cut
			if err := says.Encode(watchFrame{Type: s.kind, Data: shown, Cut: cut}); err != nil {
				return err
			}
		}
		if !more {
			return nil
		}
	}
}
