package agent

import (
	"context"
	"fmt"
	"os"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/codingagent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lifeline"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// A coding agent does not outlive the Agent; the Relay goes on with its
// conversation. That is so for one in an open session (codingagent) and for a turn
// that is a command of its own, as Antigravity's are. Other commands, also those
// that a coding agent waits for, are not meant here.

type codingAgents struct {
	lifeline    *lifeline.Line // ends them with this Agent
	processEnds processEnds    // what ended and the Relay has not heard of yet
	ending      chan struct{}  // closed as this Agent ends
}

// holdCodingAgents sees to it for an Agent that ends without a word, and has the
// Relay told when a turn that is a command has ended (process_ends.go).
func (a *Agent) holdCodingAgents() {
	program, _ := os.Executable()
	a.lifeline = lifeline.New(program)
	a.Sessions.Hold = a.lifeline.Hold
	a.ending = make(chan struct{})
	a.Sessions.Ending = a.ending
	a.Core.Processes.OnEnd = func(end execution.Ended) {
		if !codingagent.IsRun(end.Tag) || end.ExitCode != nil && *end.ExitCode == 0 {
			a.processEnds.add(end)
			return
		}
		go func() { // the command's own bookkeeping waits for nothing
			if !codingagent.CutOff(a.ending) {
				a.processEnds.add(end)
			}
		}()
	}
	a.Core.Processes.OnStart = func(announced execution.Announce, pid int) (ended func()) {
		if !codingagent.IsRun(announced.Tag) {
			return func() {}
		}
		return a.lifeline.Hold(fmt.Sprintf("%s-%d", announced.Tag, announced.Turn), pid)
	}
}

// endLeftAgents ends those that the Agent before this one left running all the
// same, before the Relay can start them again. What it returns ends this one's own
// sessions, as it stops in good order. From the end of ctx on, the Relay is told of
// no coding agent that it ended.
func (a *Agent) endLeftAgents(ctx context.Context) (stop func()) {
	if left := lifeline.EndLeft(); left > 0 {
		a.log("info", fmt.Sprintf("Ended what the Agent before this one left running of its coding agents: %d.", left))
	}
	if a.Sessions == nil { // paused, so it starts none
		return func() {}
	}
	context.AfterFunc(ctx, func() { close(a.ending) })
	return func() {
		a.Sessions.StopAll()
		a.lifeline.Release()
	}
}
