package execution

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

const processRetention = 30 * time.Minute
const maxProcessMarkers = maxActiveProcessesCeiling + 2*maxFinishedProcesses

// These markers can explain a missing handle. They never authorize a signal,
// restore a command or claim to know its result. Never persist a PID, process
// handle, command, working directory, output or input.
type processMarker struct {
	Key   string `json:"key"`
	State string `json:"state"`
	At    int64  `json:"at"`
	live  bool
}
type processHistory struct {
	path    string
	scope   string
	records []processMarker
}

// NewWithProcessHistory is for the paired Agent. Embedded execution, local
// MCP and one-shot foreground commands do not need persistent process history.
func NewWithProcessHistory(mode, dir, deviceID string) *Core {
	core := New(mode)
	if deviceID == "" || dir == "" {
		return core
	}
	h := &core.Processes.history
	h.scope = deviceID
	h.path = filepath.Join(dir, "process-history.json")
	info, err := os.Lstat(h.path)
	const maxBytes = 128 * 1024
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return core
	}
	f, err := os.Open(h.path)
	if err != nil {
		return core
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	var records []processMarker
	if err != nil || len(raw) > maxBytes || json.Unmarshal(raw, &records) != nil || len(records) > maxProcessMarkers {
		return core
	}
	for _, m := range records {
		if _, err := hex.DecodeString(m.Key); err != nil || len(m.Key) != 64 || m.At <= 0 ||
			(m.State != "running" && m.State != "finished" && m.State != "expired") {
			return core
		}
	}
	h.records = records
	return core
}

func (h *processHistory) key(id string) string {
	sum := sha256.Sum256([]byte(h.scope + "\x00" + id))
	return hex.EncodeToString(sum[:])
}

// Caller holds p.mu. Protect live handles from a burst of short jobs.
func (p *Processes) remember(id, state string) {
	h := &p.history
	key := h.key(id)
	for i, m := range h.records {
		if m.Key == key {
			h.records = append(h.records[:i], h.records[i+1:]...)
			break
		}
	}
	if len(h.records) >= maxProcessMarkers {
		for i, m := range h.records {
			if !m.live {
				h.records = append(h.records[:i], h.records[i+1:]...)
				break
			}
		}
	}
	if len(h.records) < maxProcessMarkers {
		h.records = append(h.records, processMarker{Key: key, State: state, At: time.Now().UnixMilli(), live: state == "running"})
	}
}

func (h *processHistory) save() {
	if h.path == "" {
		return
	}
	// The job may already be running. A history I/O error must not turn a
	// successful start into a failure that invites the caller to start it again.
	if data, err := json.Marshal(h.records); err == nil {
		_ = config.AtomicWriteWithDurability(h.path, data, 0600, "atomic")
	}
}

func (p *Processes) missingProcess(id string) error {
	key := p.history.key(id)
	for _, m := range p.history.records {
		if m.Key != key {
			continue
		}
		if m.State == "running" {
			return errors.New("PROCESS_OUTCOME_UNKNOWN: The previous Agent lost contact with this job before recording its exit. Inspect its effects before deciding whether to run it again.")
		}
		if m.State == "expired" || time.Since(time.UnixMilli(m.At)) > processRetention {
			return errors.New("PROCESS_EXPIRED: The process exited and its retained output expired. Verify its result on this device before repeating it.")
		}
		return errors.New("PROCESS_AGENT_RESTARTED: This job exited under a previous Agent. Its output is no longer available. Check the result before repeating it.")
	}
	return errors.New("PROCESS_NOT_FOUND: Managed process not found. Check the device and process ID. This does not establish whether the command ran.")
}

func (p *Processes) cleanup() {
	type completed struct {
		id string
		at time.Time
	}
	var finished []completed
	for id, m := range p.items {
		m.mu.Lock()
		if m.ended != nil {
			finished = append(finished, completed{id, *m.ended})
		}
		m.mu.Unlock()
	}
	sort.Slice(finished, func(i, j int) bool { return finished[i].at.Before(finished[j].at) })
	now := time.Now()
	changed := false
	for i, job := range finished {
		if len(finished)-i <= maxFinishedProcesses && now.Sub(job.at) <= processRetention {
			break
		}
		if p.items[job.id].background {
			p.remember(job.id, "expired")
			changed = true
		}
		delete(p.items, job.id)
	}
	if changed {
		p.history.save()
	}
}
