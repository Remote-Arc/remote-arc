package browserrunner

import "testing"

func TestInventoryFingerprintFollowsWhatTheDashboardLists(t *testing.T) {
	m := New()
	if got := m.InventoryFingerprint(); got != "" {
		t.Fatalf("no tasks must give an empty fingerprint, got %q", got)
	}
	task := &session{m: m, cp: &Checkpoint{SessionID: "task-1", State: StateActive, LastURL: "https://jobs.example.com/apply?id=1"}, conn: &staticViewClient{}}
	m.mu.Lock()
	m.sessions["task-1"] = task
	m.mu.Unlock()
	first := m.InventoryFingerprint()
	if first == "" {
		t.Fatal("an open task must change the fingerprint")
	}

	// The AI's steps on the same site change nothing the Dashboard shows.
	task.cp.LastURL = "https://jobs.example.com/apply/step-2#top"
	if got := m.InventoryFingerprint(); got != first {
		t.Fatalf("a new path on the same site must not count as a change: %q != %q", got, first)
	}

	changes := []struct {
		name   string
		change func()
	}{
		{"another site", func() { task.cp.LastURL = "https://login.example.org/" }},
		{"needs the person", func() { task.cp.State = StateNeedsUser }},
		{"browser closed", func() { task.conn = nil }},
		{"paused", func() { task.cp.State = StatePaused }},
		{"starting", func() { task.starting.Store(true) }},
		{"second task", func() {
			m.mu.Lock()
			m.sessions["task-2"] = &session{m: m, cp: &Checkpoint{SessionID: "task-2", State: StateActive}}
			m.mu.Unlock()
		}},
		{"task gone", func() {
			m.mu.Lock()
			delete(m.sessions, "task-1")
			m.mu.Unlock()
		}},
	}
	previous := first
	for _, c := range changes {
		c.change()
		got := m.InventoryFingerprint()
		if got == previous {
			t.Fatalf("%s: the fingerprint must change", c.name)
		}
		previous = got
	}
}

func TestStatusListIsUnchangedByTheSharedHelper(t *testing.T) {
	m := New()
	m.mu.Lock()
	m.sessions["b"] = &session{m: m, cp: &Checkpoint{SessionID: "b", State: StateActive, LastURL: "https://b.example/"}, conn: &staticViewClient{}}
	m.sessions["a"] = &session{m: m, cp: &Checkpoint{SessionID: "a", State: StateClosed}}
	m.mu.Unlock()
	items, ok := m.list()["sessions"].([]map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("browser_runner_status must still list every open task: %#v", m.list()["sessions"])
	}
	if items[0]["session_id"] != "a" || items[1]["session_id"] != "b" {
		t.Fatalf("tasks must stay sorted by id: %#v", items)
	}
	if items[1]["state"] != StateActive || items[1]["last_url"] != "https://b.example/" || items[1]["browser_running"] != true {
		t.Fatalf("a running task keeps its fields: %#v", items[1])
	}
	if items[0]["browser_running"] != false {
		t.Fatalf("a task without a browser is not running: %#v", items[0])
	}
}
