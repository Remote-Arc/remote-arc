//go:build !windows

package lifeline

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Argument makes the Agent's program the process that waits for its end. Not in
// --help.
const Argument = "--end-with-agent"

// order is one line for that process. Later releases may add fields: it can be
// a newer program than the Agent that starts it.
type order struct {
	Hold  *Process `json:"hold,omitempty"`
	LetGo *Process `json:"let_go,omitempty"`
	// Done: the Agent stops in good order, and nothing is to be ended.
	Done bool `json:"done,omitempty"`
}

// grip is the process that waits, started with the first one there is to hold. Where
// somebody ends it, another takes its place at once.
type grip struct {
	mu      *sync.Mutex // the Line's, held in every call
	program string
	in      io.WriteCloser
	held    map[Process]bool
	short   int // how many in a row ended within shortLife
}

// One that ends right after its start may do so again, and is tried so often. The
// next thing to hold tries again.
const (
	shortLife = time.Second
	shortMost = 3
)

func newGrip(program string, mu *sync.Mutex) grip {
	return grip{mu: mu, program: program, held: map[Process]bool{}}
}

func (g *grip) say(o order) bool {
	return g.in != nil && json.NewEncoder(g.in).Encode(o) == nil
}

func (g *grip) hold(p Process) {
	g.held[p] = true
	if g.say(order{Hold: &p}) {
		return
	}
	g.start() // there is none yet, or it just ended
}

func (g *grip) letGo(p Process) {
	delete(g.held, p)
	g.say(order{LetGo: &p})
}

func (g *grip) release() {
	if g.say(order{Done: true}) {
		g.in.Close()
	}
	g.in = nil
	clear(g.held)
}

// ended is told that the one that read from in is gone. What was written to it as it
// was killed can have reached nobody, so that only this tells that nobody waits.
func (g *grip) ended(in io.WriteCloser, lived time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.in != in {
		return // released, or another has its place already
	}
	g.in = nil
	if g.short++; lived >= shortLife {
		g.short = 0
	}
	if len(g.held) > 0 && g.short < shortMost {
		g.start()
	}
}

// start brings one that waits for all there is to hold.
func (g *grip) start() {
	if g.in != nil {
		g.in.Close()
		g.in = nil
	}
	cmd := exec.Command(g.program, Argument)
	// Apart from this Agent: launchd ends a service's process group with the
	// service, and a terminal its session. And in no folder of anybody's.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Dir = "/"
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	began := time.Now()
	if err = cmd.Start(); err != nil {
		in.Close()
		return
	}
	g.in = in
	go func() { _ = cmd.Wait(); g.ended(in, time.Since(began)) }()
	for p := range g.held {
		g.say(order{Hold: &p})
	}
}

// Watch is the whole life of that process. The system closes the pipe with the
// Agent, however that ends.
func Watch(in io.Reader) int {
	signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	held := map[Process]bool{}
	for told := json.NewDecoder(in); ; {
		var o order
		if told.Decode(&o) != nil {
			break
		}
		switch {
		case o.Done:
			return 0
		case o.Hold != nil:
			held[*o.Hold] = true
		case o.LetGo != nil:
			delete(held, *o.LetGo)
		}
	}
	var all sync.WaitGroup
	for p := range held {
		all.Go(func() { p.end() })
	}
	all.Wait()
	return 0
}

// endTree ends a process group, by the number of the process that leads it.
func endTree(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	time.Sleep(300 * time.Millisecond)
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
