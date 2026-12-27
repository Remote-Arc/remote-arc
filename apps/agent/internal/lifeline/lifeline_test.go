package lifeline

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// This program plays every part: as FAKE says an Agent, a coding agent or what
// that one started, and as Argument says the process that waits for the Agent's
// end. Nothing here writes to the home of whoever runs it.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args[1:], Argument) {
		os.Exit(Watch(os.Stdin))
	}
	switch os.Getenv("FAKE") {
	case "agent":
		fakeAgent()
	case "coding agent":
		started, _ := fake("its server")
		fmt.Println(started.Process.Pid)
		time.Sleep(time.Minute)
	case "its server":
		time.Sleep(time.Minute)
	case "":
		home, err := os.MkdirTemp("", "lifeline-test-")
		if err != nil {
			panic(err)
		}
		os.Setenv("REMOTEARC_HOME", home)
		code := m.Run()
		_ = os.RemoveAll(home)
		os.Exit(code)
	}
	os.Exit(0)
}

func fake(part string) (cmd *exec.Cmd, out io.Reader) {
	cmd = exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "FAKE="+part)
	if part == "coding agent" {
		inItsOwnGroup(cmd)
	}
	out, _ = cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		panic(err)
	}
	return cmd, out
}

// fakeAgent does what it is told, one word a line: "start" a coding agent and hold
// it, "let go" of the last one, "finish" in good order.
func fakeAgent() {
	line := New(os.Args[0])
	letGo := func() {}
	for in := bufio.NewScanner(os.Stdin); in.Scan(); {
		switch in.Text() {
		case "start":
			cmd, out := fake("coding agent")
			letGo = line.Hold(fmt.Sprint("as_", cmd.Process.Pid), cmd.Process.Pid)
			var server int
			fmt.Fscan(out, &server)
			fmt.Println(cmd.Process.Pid, server)
		case "let go":
			letGo()
			fmt.Println("done")
		case "finish":
			line.Release()
			os.Exit(0)
		}
	}
}

// theAgent is one that a test speaks to.
type theAgent struct {
	t    *testing.T
	cmd  *exec.Cmd
	in   io.Writer
	out  *bufio.Scanner
	gone chan struct{}
}

func newAgent(t *testing.T) *theAgent {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "FAKE=agent")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	a := &theAgent{t: t, cmd: cmd, in: in, out: bufio.NewScanner(out), gone: make(chan struct{})}
	t.Cleanup(a.killed)
	return a
}

func (a *theAgent) told(word string) string {
	a.t.Helper()
	fmt.Fprintln(a.in, word)
	if !a.out.Scan() {
		a.t.Fatalf("no answer to %q", word)
	}
	return a.out.Text()
}

// starts returns a coding agent and what that one started.
func (a *theAgent) starts() (both []Process) {
	a.t.Helper()
	var one, two int
	fmt.Sscan(a.told("start"), &one, &two)
	for _, pid := range []int{one, two} {
		p := Process{pid, StartedAt(pid)}
		if p.Started == "" {
			a.t.Fatalf("%d does not run", pid)
		}
		both = append(both, p)
		a.t.Cleanup(func() {
			if process, err := os.FindProcess(pid); err == nil && p.runs() {
				_ = process.Kill()
			}
		})
	}
	return both
}

// killed ends it without a word. On every system that is what Kill does.
func (a *theAgent) killed() { _ = a.cmd.Process.Kill(); _ = a.cmd.Wait() }

func running(all []Process) (n int) {
	for _, p := range all {
		if p.runs() {
			n++
		}
	}
	return n
}

// ended waits until all of them are gone, and says how long that took.
func ended(t *testing.T, all []Process) {
	t.Helper()
	began := time.Now()
	for running(all) > 0 {
		if time.Since(began) > 10*time.Second {
			t.Fatalf("%d of %d run on without their Agent", running(all), len(all))
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("%d were gone %v after their Agent", len(all), time.Since(began).Round(10*time.Millisecond))
}

func goOn(t *testing.T, all []Process, why string) {
	t.Helper()
	time.Sleep(1500 * time.Millisecond) // longer than it takes to end them
	if n := running(all); n != len(all) {
		t.Fatalf("%s: %d of %d still run", why, n, len(all))
	}
}

func TestWhatAnAgentStartedEndsWithIt(t *testing.T) {
	a := newAgent(t)
	all := append(a.starts(), a.starts()...)
	goOn(t, all, "while the Agent runs")
	a.killed()
	ended(t, all)
	if n := EndLeft(); n != 0 {
		t.Fatalf("%d were left for the next Agent", n)
	}
}

// An update stops the Agent in good order. What that leaves running, and the
// server that a coding agent started and left, are not its to end.
func TestAnAgentThatStopsInGoodOrderEndsNothingHere(t *testing.T) {
	a := newAgent(t)
	all := a.starts()
	fmt.Fprintln(a.in, "finish")
	if err := a.cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	goOn(t, all, "after it stopped")
	if n := EndLeft(); n != 0 || running(all) != len(all) {
		t.Fatalf("the next Agent ended %d", n)
	}
}

func TestWhatIsLetGoRunsOn(t *testing.T) {
	a := newAgent(t)
	free := a.starts()
	a.told("let go")
	all := a.starts()
	a.killed()
	ended(t, all)
	goOn(t, free, "after the Agent was killed")
}

// Where both were killed at once, the next Agent ends what is left.
func TestTheNextAgentEndsWhatIsLeft(t *testing.T) {
	a := newAgent(t)
	if EndLeft() != 0 {
		t.Fatal("something was left before anything was started")
	}
	all := a.starts()
	entries, err := os.ReadDir(notesDir())
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if info, err := entries[0].Info(); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	// The number of one that ended is another program's by now.
	other := a.starts()
	file := noteFile(fmt.Sprint("as_", other[0].PID))
	body, _ := json.Marshal(Process{other[0].PID, "9" + other[0].Started})
	for name, text := range map[string][]byte{file: body, noteFile("as_4"): []byte("{"),
		noteFile("as_5"): []byte(`{"pid":0,"started":""}`), noteFile("as_6"): []byte(`{"pid":1,"started":""}`)} {
		if err := os.WriteFile(name, text, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if n := EndLeft(); n != 1 || running(all) != 0 {
		t.Fatalf("%d were ended, and %d of the first run on", n, running(all))
	}
	goOn(t, other, "that only have the same number")
	if entries, _ = os.ReadDir(notesDir()); len(entries) != 0 {
		t.Fatalf("still written down: %v", entries)
	}
}

// In a container nobody may ever ask how one ended whose Agent is gone: the
// system then keeps its number.
func TestAnEndedProcessHasNoStart(t *testing.T) {
	cmd, _ := fake("its server")
	pid := cmd.Process.Pid
	started := StartedAt(pid)
	time.Sleep(50 * time.Millisecond)
	if started == "" || StartedAt(pid) != started {
		t.Fatalf("it started at %q, and then at %q", started, StartedAt(pid))
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(10 * time.Second); StartedAt(pid) != ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("it still counts as running")
		}
	}
	_ = cmd.Wait()
	if letGo := New(os.Args[0]).Hold("as_late", pid); letGo == nil {
		t.Fatal("one that has ended cannot be let go of")
	}
	if _, err := os.Stat(filepath.Join(notesDir(), "as_late.json")); !os.IsNotExist(err) {
		t.Fatalf("it is written down: %v", err)
	}
	if strings.TrimSpace(started) == "" {
		t.Fatal("no start")
	}
}
