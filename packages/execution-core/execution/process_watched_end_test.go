package execution

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// An Agent that ends while a watcher is still on its way to its command, as with a
// slow disk or an antivirus program that looks at every program first.

const (
	slowReady = "REMOTEARC_TEST_SLOW_READY" // before the watcher asks for its command
	slowBegun = "REMOTEARC_TEST_SLOW_BEGUN" // after the command runs, before the Agent hears so
	begunMark = "REMOTEARC_TEST_BEGUN"      // the file that then has the command's process id
	// brokenWatcher is "ends" or "chatters", for one that never gets ready.
	brokenWatcher = "REMOTEARC_TEST_BROKEN"
)

// slowWatcher makes this watcher as slow, or as broken, as the test wants it.
func slowWatcher() {
	switch os.Getenv(brokenWatcher) {
	case "ends":
		os.Exit(66)
	case "chatters":
		fmt.Println("hello")
	}
	pause := func(name string) {
		wait, _ := time.ParseDuration(os.Getenv(name))
		time.Sleep(wait)
	}
	usual, mark := startCommand, os.Getenv(begunMark)
	startCommand = func(cmd *exec.Cmd) error {
		err := usual(cmd)
		if err == nil && mark != "" {
			_ = os.WriteFile(mark+".new", []byte(strconv.Itoa(cmd.Process.Pid)), 0600)
			_ = os.Rename(mark+".new", mark)
		}
		pause(slowBegun)
		return err
	}
	pause(slowReady)
}

// agentThatEnds is a whole Agent that ends, closed or replaced, once its command runs.
func agentThatEnds(how string) {
	dir := os.Getenv("REMOTEARC_TEST_AGENT_DIR")
	c := NewWithProcessHistory("full", dir, "device")
	c.Processes.OutliveAgent(filepath.Join(dir, "run"), os.Args[0], "1.2.3", "device", func(why error) { fmt.Println(why) })
	command := os.Getenv("REMOTEARC_TEST_AGENT_COMMAND")
	_ = os.Unsetenv("REMOTEARC_TEST_AGENT")
	go c.Processes.BackgroundWithin(context.Background(), command, "", 0, "", 0)
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(os.Getenv(begunMark)); err == nil {
			break
		}
	}
	if how == "replaced" {
		c.Leave()
	} else {
		c.Close()
	}
}

func TestNoCommandBeginsInAnAgentThatEnds(t *testing.T) {
	s := newSite(t)
	mark := filepath.Join(s.dir, "begun")
	t.Setenv(begunMark, mark)
	t.Setenv(slowReady, "1s")
	c, _ := s.agent()
	answer, command := make(chan error, 1), helper(t, "wait")
	go func() {
		_, err := c.Processes.BackgroundWithin(context.Background(), command, "", 0, "", 0)
		answer <- err
	}()
	s.until("the watcher", func() bool {
		c.Processes.mu.Lock()
		defer c.Processes.mu.Unlock()
		return c.Processes.starting == 1
	})
	time.Sleep(200 * time.Millisecond)
	c.Close()
	if err := <-answer; err != errCoreClosed {
		t.Fatalf("the caller hears %v", err)
	}
	time.Sleep(1500 * time.Millisecond) // the watcher would be ready by now
	if pid, err := os.ReadFile(mark); err == nil {
		t.Fatalf("the command began, as process %s", pid)
	}
}

// The Agent waits five seconds for what is starting, and the watcher takes longer. The
// command would go on for a minute.
func TestACommandThatIsJustStartingIsStoppedWithItsAgent(t *testing.T) {
	hows := []string{"closed", "replaced"}
	sites, agents := map[string]site{}, map[string]*exec.Cmd{}
	for _, how := range hows { // both at once, for the time they take
		s := newSite(t)
		agent := exec.Command(os.Args[0])
		agent.Env = append(os.Environ(), "REMOTEARC_TEST_AGENT="+how, "REMOTEARC_TEST_AGENT_DIR="+s.dir,
			"REMOTEARC_TEST_AGENT_COMMAND="+helper(t, "steps"), "REMOTEARC_TEST_HELPER=1", slowBegun+"=7s", begunMark+"="+filepath.Join(s.dir, "begun"))
		if err := agent.Start(); err != nil {
			t.Fatal(err)
		}
		sites[how], agents[how] = s, agent
	}
	for _, how := range hows {
		if err := agents[how].Wait(); err != nil {
			t.Fatal(how, err)
		}
		begun, err := os.ReadFile(filepath.Join(sites[how].dir, "begun"))
		if err != nil {
			t.Fatal(how, ": the command never began: ", err)
		}
		pid, _ := strconv.Atoi(string(begun))
		t.Log(how, "process", pid)
		sites[how].ends(pid)
	}
}
