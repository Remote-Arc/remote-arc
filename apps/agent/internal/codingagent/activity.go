package codingagent

import (
	"encoding/json"
	"strings"
	"time"
)

// What Claude Code says about its own work, in the lines it prints (checked
// against 2.1.358): `session_state_changed` running, requires_action (it waits
// for the person) or idle. It is idle while a command or an agent it started in
// the background still runs, so those are counted too, from
// `background_tasks_changed` (all of them, each time) or, in versions before
// that, from each task's start and end. A Claude Code that does not say its
// state is read by its turns: each begins with `init` and ends with `result`.

// sessionStateEnv asks Claude Code for its state. The lines are for this
// Agent alone and are not passed on, like those about its messages.
const sessionStateEnv = "CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS"

const (
	// settleFor is how long an idle session must have been quiet before it is
	// free: a task that ends begins a new turn by itself, and a reply is often
	// answered at once.
	settleFor = 5 * time.Second
	// takenUpWithin is how long Claude Code may take to begin on a message. One
	// it read during a turn can become part of that turn, and a version before
	// 2.1.207 never says so.
	takenUpWithin = time.Minute
)

// activity is what one session is doing. A new session works: it was opened
// with a message.
type activity struct {
	idle   bool            // its last turn is over
	states bool            // it says its state itself
	tasks  map[string]bool // what it runs in the background, by id

	messages []*sentMessage // what it was told (messages.go)
	confirms bool           // it says itself when it reads a message
	inTurn   bool           // a turn began, and its result is not here yet
	turned   bool           // what was held may go in now
	receipts []string       // lines for the Relay about its messages
	turn     int            // the Relay's count of the turn under way
	over     bool           // that turn has its reply, and nothing is left to read
	draft    draft          // what it is writing (draft.go)
	// The lines just heard are only thoughts: they go with what comes next.
	unhurried bool
}

type sessionLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	State   string `json:"state"`
	TaskID  string `json:"task_id"`
	Command string `json:"command_uuid"`
	Tasks   []struct {
		TaskID string `json:"task_id"`
	} `json:"tasks"`
	Patch struct {
		Status string `json:"status"`
	} `json:"patch"`
}

// saw reads a line Claude Code printed. It reports whether the line is for this
// Agent alone: its state, which this Agent asked for, or that of a message.
func (a *activity) saw(line string) (own bool) {
	// Most lines are neither, and one can hold megabytes.
	if !strings.Contains(line, `"system"`) && !strings.Contains(line, `"result"`) && !strings.Contains(line, `"command_lifecycle"`) {
		return false
	}
	var event sessionLine
	if json.Unmarshal([]byte(line), &event) != nil {
		return false
	}
	switch event.Type + "/" + event.Subtype {
	case "command_lifecycle/":
		a.turned = a.turned || !a.confirms
		a.confirms = true
		if event.State == "started" || event.State == "completed" {
			a.take(a.message(event.Command), a.turnNow())
		}
		return true
	case "system/session_state_changed":
		a.states, a.idle = true, event.State == "idle"
		a.turned = a.turned || a.idle
		return true
	case "system/init":
		if !a.confirms {
			a.takeWritten(false)
		}
		a.idle, a.inTurn = false, true
	case "system/background_tasks_changed":
		a.tasks = map[string]bool{}
		for _, task := range event.Tasks {
			a.tasks[task.TaskID] = true
		}
	case "system/task_started":
		if a.tasks == nil {
			a.tasks = map[string]bool{}
		}
		a.tasks[event.TaskID] = true
	case "system/task_notification":
		delete(a.tasks, event.TaskID)
	case "system/task_updated":
		switch event.Patch.Status {
		case "completed", "failed", "stopped", "killed":
			delete(a.tasks, event.TaskID)
		}
	default:
		if event.Type != "result" {
			break
		}
		if !a.confirms {
			a.takeWritten(true) // it answered without a turn, as it does to a command of its own
		}
		a.inTurn, a.turned = false, true
		a.replied()
		if !a.states {
			a.idle = true
		}
	}
	return false
}

// free reports whether nothing would be lost by ending the session now:
// its turn is over, no message waits, nobody is asked for anything, and it runs
// nothing in the background. quiet is how long it has neither said nor been
// told anything.
func (a *activity) free(quiet time.Duration) bool {
	return a.idle && len(a.tasks) == 0 && quiet >= settleFor && (!a.waits() || quiet >= takenUpWithin)
}
