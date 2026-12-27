package execution

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// These run real watchers: this test program is what the Agent's program is to them.

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == WatchArgument {
		if s := os.Getenv("REMOTEARC_TEST_ALONE"); s != "" {
			aloneFor, _ = time.ParseDuration(s)
		}
		slowWatcher()
		os.Exit(Watch(os.Stdin, os.Stdout))
	}
	if how := os.Getenv("REMOTEARC_TEST_AGENT"); how != "" {
		agentThatEnds(how)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// site is a computer on which one Agent follows another.
type site struct {
	t   *testing.T
	dir string
}

func newSite(t *testing.T) site {
	t.Helper()
	// Not t.TempDir: its path is too long for a socket on macOS.
	dir, err := os.MkdirTemp("", "ra")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_TEST_GO", filepath.Join(dir, "go"))
	t.Setenv("INVOCATION_ID", "") // the scope is tested with a real service (internal/cli)
	t.Cleanup(func() { StopLeftCommands(filepath.Join(dir, "run")); os.RemoveAll(dir) })
	return site{t, dir}
}

func (s site) run() string { return filepath.Join(s.dir, "run") }

// agent is the next Agent here, with the commands that it found.
func (s site) agent() (*Core, int) {
	c := NewWithProcessHistory("full", s.dir, "device")
	found := c.AdoptCommands(s.run(), "device")
	c.Processes.OutliveAgent(s.run(), os.Args[0], "1.2.3", "device", func(why error) { s.t.Log(why) })
	s.t.Cleanup(c.Close)
	return c, found
}

func (s site) start(c *Core, mode string) (id string, pid int) {
	s.t.Helper()
	r, err := c.Processes.BackgroundWithin(context.Background(), helper(s.t, mode), "", 0, "", 0)
	if err != nil {
		s.t.Fatal(err)
	}
	if c.Processes.StayCount() == 0 {
		s.t.Fatal("the command has no watcher")
	}
	return r["process_id"].(string), r["pid"].(int)
}

func (s site) until(what string, ok func() bool) {
	s.t.Helper()
	for end := time.Now().Add(30 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			s.t.Fatal("still waiting for ", what)
		}
	}
}

func (s site) prints(c *Core, id, want string) {
	s.t.Helper()
	got := ""
	defer func() {
		if s.t.Failed() {
			s.t.Logf("printed %q", got)
		}
	}()
	s.until("the output "+strconv.Quote(want), func() bool {
		r, err := c.Processes.Output(id)
		if err != nil {
			s.t.Fatal(err)
		}
		got, _ = r["stdout"].(string)
		return got == want
	})
}

func (s site) ends(pid int) {
	s.t.Helper()
	s.until("the end of the command", func() bool { return !runs(pid) })
}

func (s site) sockets() int {
	found, _ := filepath.Glob(filepath.Join(s.run(), "*"))
	return len(found)
}

func exitOf(status map[string]any) int {
	if code, _ := status["exit_code"].(*int); code != nil {
		return *code
	}
	return -1
}

// runs reports whether the shell of a command still runs. A command that is not this
// process's child is not a zombie for long.
func runs(pid int) bool {
	if runtime.GOOS == "windows" {
		out, _ := exec.Command("tasklist", "/NH", "/FI", "PID eq "+strconv.Itoa(pid)).Output()
		return strings.Contains(string(out), " "+strconv.Itoa(pid)+" ")
	}
	out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	state := strings.TrimSpace(string(out))
	return state != "" && !strings.HasPrefix(state, "Z")
}

func TestACommandGoesOnWhenAnotherAgentTakesOver(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	id, pid := s.start(first, "steps")
	s.prints(first, id, "one\n")
	first.Leave()
	if !runs(pid) {
		t.Fatal("the command ended with its Agent")
	}
	second, found := s.agent()
	if found != 1 || second.Processes.BackgroundCount() != 1 {
		t.Fatalf("found %d, counts %d", found, second.Processes.BackgroundCount())
	}
	// Under the plan's allowance of one, it is that one.
	if _, err := second.Processes.BackgroundWithin(context.Background(), helper(t, "wait"), "", 0, "", 1); err == nil {
		t.Fatal("a second command started where one is allowed")
	}
	s.prints(second, id, "one\n")
	if err := os.WriteFile(os.Getenv("REMOTEARC_TEST_GO"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := second.Processes.WaitStatus(context.Background(), id, 30000, "")
	for err == nil && r["status"] == "running" {
		r, err = second.Processes.WaitStatus(context.Background(), id, 30000, "")
	}
	if err != nil || exitOf(r) != 7 {
		t.Fatalf("ended with %v %v", r, err)
	}
	s.prints(second, id, "one\ntwo\n")
	s.until("the watcher to go", func() bool { return s.sockets() == 0 })
}

func TestTheNextAgentStopsACommand(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	id, pid := s.start(first, "wait")
	first.Leave()
	second, _ := s.agent()
	if _, err := second.Processes.Stop(id); err != nil {
		t.Fatal(err)
	}
	s.ends(pid)
	s.until("the watcher to go", func() bool { return s.sockets() == 0 })
}

func TestACommandThatEndedBetweenTwoAgentsIsCollected(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	id, pid := s.start(first, "steps")
	s.prints(first, id, "one\n")
	first.Leave()
	if err := os.WriteFile(os.Getenv("REMOTEARC_TEST_GO"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	s.ends(pid)
	second, _ := s.agent()
	s.prints(second, id, "one\ntwo\n")
	s.until("its exit code", func() bool {
		r, err := second.Processes.Status(id)
		return err == nil && exitOf(r) == 7
	})
}

func TestAnAgentThatEndsStopsItsCommands(t *testing.T) {
	s := newSite(t)
	c, _ := s.agent()
	_, pid := s.start(c, "wait")
	c.Close()
	s.ends(pid)
	s.until("the watcher to go", func() bool { return s.sockets() == 0 })
}

// The reason goes to the Agent's log, so it has neither the command nor a path.
func TestACommandWithoutAWatcherDoesNotOutliveTheAgent(t *testing.T) {
	for _, c := range []struct{ name, dir, program, broken, why string }{
		{"the path is too long", strings.Repeat("long", 30), os.Args[0], "", "characters, and 103 are the most"},
		{"there is no folder", filepath.Join("file", "run"), os.Args[0], "", "its folder: "},
		{"there is no program", "run", filepath.Join(t.TempDir(), "missing-program"), "", "its program: "},
		{"it ends at once", "run", os.Args[0], "ends", "exit status 66"},
		{"it says something else", "run", os.Args[0], "chatters", "invalid character 'h'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, why := newSite(t), []string{}
			t.Setenv(brokenWatcher, c.broken)
			if err := os.WriteFile(filepath.Join(s.dir, "file"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			agent := NewWithProcessHistory("full", s.dir, "device")
			defer agent.Close()
			agent.Processes.OutliveAgent(filepath.Join(s.dir, c.dir), c.program, "1.2.3", "device", func(e error) { why = append(why, e.Error()) })
			r, err := agent.Processes.BackgroundWithin(context.Background(), helper(t, "wait"), "", 0, "", 0)
			if err != nil {
				t.Fatal(err)
			}
			if agent.Processes.ActiveCount() != 1 || agent.Processes.StayCount() != 0 {
				t.Fatalf("%d run, %d stay", agent.Processes.ActiveCount(), agent.Processes.StayCount())
			}
			if len(why) != 1 || !strings.Contains(why[0], c.why) {
				t.Fatalf("the reason: %q", why)
			}
			for _, private := range []string{"TestProcessHelper", filepath.Base(s.dir), filepath.Base(c.program)} {
				if strings.Contains(why[0], private) {
					t.Fatalf("the reason has %q: %q", private, why[0])
				}
			}
			t.Log(why[0])
			agent.Leave()
			s.ends(r["pid"].(int))
		})
	}
}

func TestACommandOfAnotherPairingIsStopped(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	id, pid := s.start(first, "wait")
	first.Leave()
	other := NewWithProcessHistory("full", s.dir, "another device")
	defer other.Close()
	if found := other.AdoptCommands(s.run(), "another device"); found != 0 {
		t.Fatalf("took over %d", found)
	}
	if _, err := other.Processes.Status(id); err == nil {
		t.Fatal("another pairing sees the command")
	}
	s.ends(pid)
}

func TestLeftCommandsAreStoppedWhereNothingMayRun(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	_, pid := s.start(first, "wait")
	first.Leave()
	if n := StopLeftCommands(s.run()); n != 1 {
		t.Fatalf("stopped %d", n)
	}
	s.ends(pid)
}

func TestACommandEndsWhenNoAgentComesForLong(t *testing.T) {
	s := newSite(t)
	t.Setenv("REMOTEARC_TEST_ALONE", "2s")
	first, _ := s.agent()
	_, pid := s.start(first, "wait")
	time.Sleep(3 * time.Second)
	if !runs(pid) {
		t.Fatal("it ended although its Agent was there")
	}
	first.Leave()
	s.ends(pid)
	s.until("the watcher to go", func() bool { return s.sockets() == 0 })
}

// Somebody ends the watcher in the task manager. The command must not go on where
// nobody sees it, and nobody can say how it ended.
func TestACommandEndsWithItsWatcher(t *testing.T) {
	s := newSite(t)
	c, _ := s.agent()
	id, pid := s.start(c, "wait")
	watcher, err := os.FindProcess(watcherOf(t, pid))
	if err != nil {
		t.Fatal(err)
	}
	if err = watcher.Kill(); err != nil {
		t.Fatal(err)
	}
	s.ends(pid)
	s.until("the news", func() bool { _, err = c.Processes.Status(id); return err != nil })
	if !strings.HasPrefix(err.Error(), "PROCESS_OUTCOME_UNKNOWN") {
		t.Fatal(err)
	}
	if c.Processes.BackgroundCount() != 0 {
		t.Fatal("it still counts")
	}
	next, _ := s.agent()
	if n := s.sockets(); n != 0 {
		t.Fatalf("%d sockets are left", n)
	}
	if _, err = next.Processes.Status(id); err == nil || !strings.HasPrefix(err.Error(), "PROCESS_OUTCOME_UNKNOWN") {
		t.Fatal(err)
	}
}

func watcherOf(t *testing.T, pid int) int {
	t.Helper()
	command := exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(pid))
	if runtime.GOOS == "windows" {
		command = exec.Command("powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_Process -Filter 'ProcessId="+strconv.Itoa(pid)+"').ParentProcessId")
	}
	out, err := command.Output()
	parent, bad := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || bad != nil || parent == os.Getpid() {
		t.Fatalf("the parent of %d: %q %v", pid, out, err)
	}
	return parent
}

func TestTheNextAgentNeverHearsASecret(t *testing.T) {
	const secret = "correct horse battery staple"
	s := newSite(t)
	first, _ := s.agent()
	t.Setenv("REMOTEARC_TEST_STAY", "1")
	r, err := first.Processes.BackgroundWithin(context.Background(), helper(t, "stdin"), "", 0, secret, 0)
	if err != nil {
		t.Fatal(err)
	}
	id := r["process_id"].(string)
	s.prints(first, id, "got [secret] ok")
	first.Leave()
	second, _ := s.agent()
	s.prints(second, id, "got [secret] ok")
	socket, _ := filepath.Glob(filepath.Join(s.run(), "*.sock"))
	conn, err := net.Dial("unix", socket[0])
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	said, _ := io.ReadAll(conn)
	if len(said) == 0 || strings.Contains(string(said), "horse") {
		t.Fatalf("the watcher said %s", said)
	}
}

func TestHidingASecretThatComesInPieces(t *testing.T) {
	const secret, text = "s3cr3t", "a s3cr3t, s3cr and s3cr3s3cr3t."
	for size := 1; size < len(text); size++ {
		h, got := secretIn(secret), ""
		for at := 0; at < len(text); at += size {
			end := min(at+size, len(text))
			got += string(h.next([]byte(text[at:end]), end == len(text)))
		}
		if want := "a [secret], s3cr and s3cr3[secret]."; got != want {
			t.Fatalf("in pieces of %d: %q", size, got)
		}
	}
}

// Whoever finds the socket can listen and stop, and not start anything.
func TestAWatcherStartsNoOtherCommand(t *testing.T) {
	s := newSite(t)
	c, _ := s.agent()
	id, _ := s.start(c, "wait")
	socket, _ := filepath.Glob(filepath.Join(s.run(), "*.sock"))
	conn, err := net.Dial("unix", socket[0])
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mark := filepath.Join(s.dir, "mark")
	for _, kind := range []string{"start", "begin", "run", "about", ""} {
		_ = json.NewEncoder(conn).Encode(map[string]any{"type": kind, "begin": true, "id": "x", "command": "echo x > " + mark, "about": map[string]any{"command": "echo x > " + mark}})
	}
	time.Sleep(time.Second)
	if _, err = os.Stat(mark); err == nil {
		t.Fatal("it ran a command")
	}
	if r, err := c.Processes.Status(id); err != nil || r["status"] != "running" {
		t.Fatalf("its own command: %v %v", r, err)
	}
	if info, err := os.Stat(s.run()); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		t.Fatalf("the folder: %v %v", info, err)
	}
}

func TestAWatchedCommandKeepsItsTimeWithoutAnAgent(t *testing.T) {
	s := newSite(t)
	first, _ := s.agent()
	r, err := first.Processes.BackgroundWithin(context.Background(), helper(t, "wait"), "", 3, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	first.Leave()
	s.ends(r["pid"].(int))
}

func TestWhatACommandDeletesAfterItsAgentLeftIsKept(t *testing.T) {
	d, s := newDesk(t), newSite(t)
	d.put("w/plan.md", "w/later.md")
	d.core.Processes.OutliveAgent(s.run(), os.Args[0], "1.2.3", "device", func(why error) { t.Log(why) })
	command, mark := "rm plan.md; while [ ! -e go ]; do sleep 0.1; done; rm later.md", "go"
	if runtime.GOOS == "windows" {
		command = "del /q plan.md & for /l %i in (1,1,600) do (if exist go (del /q later.md & exit) else (ping -n 2 127.0.0.1 >nul))"
	}
	id := d.must("start_process", map[string]any{"command": command, "cwd": d.path("w"), "background": true})["process_id"].(string)
	s.until("the first delete", func() bool { return len(d.there("w/plan.md")) == 0 })
	d.core.Leave()
	d.core = New("full")
	if found := d.core.AdoptCommands(s.run(), "device"); found != 1 {
		t.Fatalf("found %d", found)
	}
	if _, err := d.core.Call(context.Background(), "list_undo_actions", nil, d.policy); err != nil {
		t.Fatal(err)
	}
	d.put("w/" + mark)
	s.until("the end", func() bool { return d.must("process_status", map[string]any{"process_id": id})["status"] != "running" })
	d.must("undo_change", map[string]any{"action_id": said(t, d.must("process_status", map[string]any{"process_id": id, "wait_ms": 5000.0}))["undo_id"]})
	if got := d.there("w/plan.md", "w/later.md"); len(got) != 2 {
		t.Fatalf("came back: %v", got)
	}
}

// The Agent is cut off right after it has said "begin". The command is there, and the
// next Agent finds it.
func TestAWatcherOutlivesAnAgentThatEndsWhileItStarts(t *testing.T) {
	s := newSite(t)
	if err := os.MkdirAll(s.run(), 0700); err != nil {
		t.Fatal(err)
	}
	cmd, in, out, err := startWatcher(os.Args[0], "early")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })
	says, told := json.NewEncoder(in), json.NewDecoder(out)
	var reply watchReply
	_ = says.Encode(watchOrder{ID: "early", Command: helper(t, "wait"), Socket: filepath.Join(s.run(), "early.sock"), Device: "device"})
	if err = told.Decode(&reply); err != nil || !reply.Ready {
		t.Fatalf("%+v %v", reply, err)
	}
	out.Close()
	_ = says.Encode(watchBegin{Begin: true})
	in.Close()
	s.until("the command", func() bool {
		m, err := meetWatcher(filepath.Join(s.run(), "early.sock"))
		if err == nil {
			m.link.leave()
		}
		return err == nil
	})
	time.Sleep(300 * time.Millisecond)
	next, found := s.agent()
	if found != 1 {
		t.Fatalf("found %d", found)
	}
	if _, err = next.Processes.Stop("early"); err != nil {
		t.Fatal(err)
	}
}
