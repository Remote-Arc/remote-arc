package lifeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The process of each coding agent is written down while it runs, for the Agent
// after one that was killed together with its grip.

// Process names one process and no other: a system gives the same number again,
// but not with the same start.
type Process struct {
	PID     int    `json:"pid"`
	Started string `json:"started"`
}

func (p Process) runs() bool {
	started := StartedAt(p.PID)
	return started != "" && started == p.Started
}

// endWithin is how long one may take to be gone.
const endWithin = 5 * time.Second

// end ends it and what it started, and reports whether it is gone.
func (p Process) end() bool {
	if !p.runs() {
		return true
	}
	endTree(p.PID)
	for limit := time.Now().Add(endWithin); p.runs(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			return false
		}
	}
	return true
}

func notesDir() string { return filepath.Join(config.Dir(), "agent-sessions") }

func noteFile(name string) string { return filepath.Join(notesDir(), name+".json") }

func note(name string, p Process) {
	if os.MkdirAll(notesDir(), 0o700) == nil {
		body, _ := json.Marshal(p)
		_ = os.WriteFile(noteFile(name), body, 0o600)
	}
}

func forget(name string) { _ = os.Remove(noteFile(name)) }

// EndLeft ends the coding agents that an Agent before this one left running, and
// says how many. Only the one Agent that may run commands here calls it, before
// it starts any itself.
func EndLeft() (ended int) {
	entries, _ := os.ReadDir(notesDir())
	var all sync.WaitGroup
	for _, entry := range entries {
		name, isNote := strings.CutSuffix(entry.Name(), ".json")
		if !isNote || !entry.Type().IsRegular() {
			continue
		}
		body, err := os.ReadFile(noteFile(name))
		var p Process
		if err != nil || json.Unmarshal(body, &p) != nil || p.PID <= 1 || !p.runs() {
			forget(name)
			continue
		}
		ended++
		all.Go(func() {
			if p.end() {
				forget(name)
			} // else it is written down still, for the Agent after this one
		})
	}
	all.Wait()
	return ended
}
