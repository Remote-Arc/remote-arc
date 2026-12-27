package agent

import (
	"context"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// processEndCapability tells the Relay that start_process takes `announce`
// here: the Agent says at once when that command ends, so a coding agent that
// runs as its own process is not found finished only at the next check. The
// messages are in apps/relay/src/agents/manager/contract.ts.
const processEndCapability = "agent_process_end_v1"

const (
	// maxProcessEnds bounds what waits for a Relay that never answers. The
	// Relay still checks by itself, so the oldest can go.
	maxProcessEnds = 256
	// processEndAge is as long as the Relay waits for a computer it cannot reach.
	processEndAge = 24 * time.Hour
)

type processEndedMessage struct {
	Type      string `json:"type"`
	Tag       string `json:"tag"`
	Turn      int    `json:"turn"`
	ProcessID string `json:"process_id"`
	ExitCode  *int   `json:"exit_code"`
}

type processEnd struct {
	message processEndedMessage
	at      time.Time
	// sentOn is the connection it last went out on; the first one is 1.
	sentOn uint64
}

// processEnds holds the ends the Relay has not answered yet, oldest first. Each
// goes out once on every connection until the Relay answers it.
type processEnds struct {
	mu      sync.Mutex
	waiting []processEnd
	now     func() time.Time // nil is time.Now
	// The connection that sends them now, and its word that there may be one more.
	connection uint64
	fresh      chan struct{}
}

func (p *processEnds) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}

// open makes this the connection that sends them; an earlier one, which may
// still be ending, gets no more.
func (p *processEnds) open(connection uint64) <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.connection, p.fresh = connection, make(chan struct{}, 1)
	return p.fresh
}

// add keeps an end for the Relay. It waits for nothing: the command's own
// bookkeeping calls it.
func (p *processEnds) add(end execution.Ended) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waiting = append(p.waiting, processEnd{at: p.clock(), message: processEndedMessage{
		Type: "agent_process_ended", Tag: end.Tag, Turn: end.Turn, ProcessID: end.ProcessID, ExitCode: end.ExitCode,
	}})
	if over := len(p.waiting) - maxProcessEnds; over > 0 {
		p.waiting = p.waiting[over:]
	}
	select {
	case p.fresh <- struct{}{}: // with no connection yet, it sends what waits when it opens
	default:
	}
}

// due is what this connection has not sent yet. Each is given once.
func (p *processEnds) due(connection uint64) []processEndedMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	if connection != p.connection {
		return nil
	}
	now, kept, out := p.clock(), []processEnd{}, []processEndedMessage{}
	for _, end := range p.waiting {
		if now.Sub(end.at) > processEndAge {
			continue
		}
		if end.sentOn != connection {
			end.sentOn = connection
			out = append(out, end.message)
		}
		kept = append(kept, end)
	}
	p.waiting = kept
	return out
}

// answered forgets the ends of a turn that the Relay has heard of.
func (p *processEnds) answered(tag string, turn int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	kept := []processEnd{}
	for _, end := range p.waiting {
		if end.message.Tag != tag || end.message.Turn != turn {
			kept = append(kept, end)
		}
	}
	p.waiting = kept
}

// forwardProcessEnds sends what waits, and every end after that, until ctx
// ends. Call it once the connection has said hello.
func (a *Agent) forwardProcessEnds(ctx context.Context, connection uint64, send func(any) error, cancel func()) {
	fresh := a.processEnds.open(connection)
	go func() {
		for {
			for _, end := range a.processEnds.due(connection) {
				if send(end) != nil {
					cancel()
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-fresh:
			}
		}
	}()
}
