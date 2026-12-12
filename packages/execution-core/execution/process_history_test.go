package execution

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestProcessHistoryAcrossAgentLifetimes(t *testing.T) {
	dir := t.TempDir()
	open := func(scope string) *Processes { return NewWithProcessHistory("managed", dir, scope).Processes }
	p := open("device-a")
	defer p.Close()
	const secret = "never-save-secret"
	bg, err := p.BackgroundWithSecret(helper(t, "wait"), dir, 60, secret)
	if err != nil {
		t.Fatal(err)
	}
	id := bg["process_id"].(string)
	expect := func(err error, code string) {
		t.Helper()
		if err == nil || !strings.HasPrefix(err.Error(), code+":") {
			t.Fatalf("want %s, got %v", code, err)
		}
	}
	// Another process manager can explain a missing handle but cannot attach
	// to a PID or signal a job it did not start.
	restarted := open("device-a")
	_, err = restarted.Status(id)
	expect(err, "PROCESS_OUTCOME_UNKNOWN")
	_, err = restarted.Stop(id)
	expect(err, "PROCESS_OUTCOME_UNKNOWN")
	_, err = open("other").Status(id)
	expect(err, "PROCESS_NOT_FOUND")
	_, err = p.Output("unknown")
	expect(err, "PROCESS_NOT_FOUND")
	if live, e := p.Status(id); e != nil || live["status"] != "running" {
		t.Fatalf("real job changed %v %v", live, e)
	}
	if _, err = p.Stop(id); err != nil {
		t.Fatal(err)
	}
	_, err = open("device-a").Output(id)
	expect(err, "PROCESS_AGENT_RESTARTED")
	if _, e := p.Output(id); e != nil {
		t.Fatal("same Agent lost a retained job", e)
	}
	old := time.Now().Add(-31 * time.Minute)
	p.mu.Lock()
	m := p.items[id]
	m.mu.Lock()
	m.ended = &old
	m.mu.Unlock()
	p.mu.Unlock()
	_, err = p.Status(id)
	expect(err, "PROCESS_EXPIRED")
	_, err = open("device-a").Status(id)
	expect(err, "PROCESS_EXPIRED")
	raw, e := os.ReadFile(p.history.path)
	if e != nil {
		t.Fatal(e)
	}
	for _, canary := range []string{id, dir, secret, "device-a", "TestProcessHelper", "ready"} {
		if strings.Contains(string(raw), canary) {
			t.Fatal("private content in process history")
		}
	}
	if runtime.GOOS != "windows" {
		info, e := os.Stat(p.history.path)
		if e != nil || info.Mode().Perm() != 0600 {
			t.Fatal("process history must be private")
		}
	}
}

func TestBoundedProcessMarkersAndDamagedFile(t *testing.T) {
	p := NewProcesses()
	p.remember("in-flight", "running")
	for i := 0; i < maxProcessMarkers+10; i++ {
		p.remember(fmt.Sprint(i), "expired")
	}
	if len(p.history.records) != maxProcessMarkers {
		t.Fatal("unbounded process history")
	}
	if !strings.HasPrefix(p.missingProcess("in-flight").Error(), "PROCESS_OUTCOME_UNKNOWN:") {
		t.Fatal("evicted a live marker")
	}
	if !strings.HasPrefix(p.missingProcess("0").Error(), "PROCESS_NOT_FOUND:") {
		t.Fatal("old marker still retained")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "process-history.json")
	if e := os.WriteFile(path, []byte("{"), 0600); e != nil {
		t.Fatal(e)
	}
	clean := NewWithProcessHistory("managed", dir, "device-a").Processes
	if len(clean.history.records) != 0 {
		t.Fatal("accepted broken metadata")
	}
	// A failed history write after start must never make a caller retry a live job.
	broken := NewWithProcessHistory("managed", path, "device-a").Processes
	defer broken.Close()
	job, e := broken.Background(helper(t, "success"), "", 20)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = broken.Status(job["process_id"].(string)); e != nil {
		t.Fatal(e)
	}
}
