package execution

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"
)

// startCommand is the system call that starts a command. Tests hold it up.
var startCommand = (*exec.Cmd).Start

// order is a command to start. limit, when above zero, is how many background
// tasks this computer may run under the account's plan; a new one beyond it is
// refused before anything starts. seconds, when above zero, is how long a background
// one may run. deletes is the batch of deleted files that it settles when it ends.
type order struct {
	command, cwd, secret, deletes string
	seconds, limit                int
	background                    bool
}

// start launches a managed process.
//
// The system takes as long as it likes to find a folder on a drive that is gone
// or to start a program that antivirus looks at, so p.mu is not held meanwhile:
// every other command, and what the Agent reports on itself, needs it.
func (p *Processes) start(ctx context.Context, o order) (*managed, error) {
	if e := p.admit(o.background, o.limit); e != nil {
		return nil, e
	}
	defer p.launches.Done()
	m, e := p.launch(ctx, o)
	closed := p.launched(m, o.background)
	if e != nil {
		return nil, e
	}
	go p.follow(m)
	if o.seconds > 0 && m.link == nil {
		go m.endAfter(time.Duration(o.seconds) * time.Second)
	}
	if closed {
		m.kill()
		return nil, errCoreClosed
	}
	return m, nil
}

var errCoreClosed = errors.New("Execution core is closed.")

// admit takes a place for a command that is about to start.
func (p *Processes) admit(background bool, backgroundLimit int) error {
	p.mu.Lock()
	defer p.unlock()
	if p.closed {
		return errCoreClosed
	}
	p.cleanup()
	if background && backgroundLimit > 0 {
		if running := p.backgroundCountLocked(); running >= backgroundLimit {
			return fmt.Errorf("BACKGROUND_TASK_LIMIT: this account's plan allows no more background tasks right now (%d running on this computer). Wait for one to finish with process_status, or stop one with stop_process, then start this again.", running)
		}
	}
	if active, limit := p.activeCountLocked(), activeProcessLimit(); active >= limit {
		return fmt.Errorf("Remote Arc already has the maximum number of managed background processes on this device. Running: %d; limit: %d. Finished tasks do not count. Set REMOTEARC_MAX_ACTIVE_PROCESSES to 1-256 to change the limit.", active, limit)
	}
	p.starting++
	if background {
		p.startingBackground++
	}
	p.launches.Add(1)
	return nil
}

// launched turns the place admit took into the command m that now runs, or
// gives it back when m is nil. It reports whether the core closed meanwhile.
func (p *Processes) launched(m *managed, background bool) (closed bool) {
	p.mu.Lock()
	defer p.unlock()
	p.starting--
	if background {
		p.startingBackground--
	}
	if m != nil {
		p.items[m.id] = m
		if background {
			p.remember(m.id, "running")
		}
	}
	return p.closed
}

// awaitLaunches gives commands that are starting while the core closes a
// moment to start and be stopped.
func (p *Processes) awaitLaunches() {
	launched := make(chan struct{})
	go func() { defer close(launched); p.launches.Wait() }()
	select {
	case <-launched:
	case <-time.After(5 * time.Second):
	}
}

// launch starts a background command under a watcher where there are any, and any
// other command as this process's own.
func (p *Processes) launch(ctx context.Context, o order) (*managed, error) {
	if o.background && p.watchers != nil {
		m, e := p.launchWatched(ctx, o)
		if !errors.Is(e, errNoWatcher) {
			return m, e
		}
		if p.ending() {
			return nil, errCoreClosed
		}
		p.watchers.missing(e)
	}
	return launch(ctx, o.command, o.cwd, o.secret, o.background)
}

// checkFolder: os.StartProcess checks the working directory only when SysProcAttr
// is unset, and Windows always sets it. Check it here so a missing or wrong cwd is
// reported the same way on every platform.
func checkFolder(cwd string) error {
	if cwd == "" {
		return nil
	}
	info, e := os.Stat(cwd)
	if e != nil {
		if pathErr, ok := e.(*fs.PathError); ok {
			pathErr.Op = "chdir"
		}
		return e
	}
	if !info.IsDir() {
		return &fs.PathError{Op: "chdir", Path: cwd, Err: errNotADirectory}
	}
	return nil
}

func launch(ctx context.Context, command, cwd, secret string, background bool) (*managed, error) {
	if e := checkFolder(cwd); e != nil {
		return nil, e
	}
	// The caller may have been told by now that the result is unknown, and
	// have started the command again.
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	cmd := shellCommand(command)
	cmd.Dir = cwd
	cmd.WaitDelay = 3 * time.Second
	m := &managed{id: randomID(), command: command, cwd: cwd, cmd: cmd, started: time.Now(), secret: secret, background: background, done: make(chan struct{})}
	cmd.Stdout = &m.out
	cmd.Stderr = &m.err
	if secret != "" {
		cmd.Stdin = strings.NewReader(secret)
	}
	if e := startCommand(cmd); e != nil {
		return nil, e
	}
	m.pid = cmd.Process.Pid
	return m, nil
}

// collect waits for the command's end and notes it.
func (m *managed) collect() {
	e := m.cmd.Wait()
	m.mu.Lock()
	now := time.Now()
	m.ended = &now
	code := 0
	if e != nil {
		code = m.cmd.ProcessState.ExitCode()
		m.signal = processSignal(m.cmd.ProcessState)
		if code < 0 {
			m.code = nil
		} else {
			m.code = &code
		}
	} else {
		m.code = &code
	}
	m.mu.Unlock()
}

// follow records how the command ended.
func (p *Processes) follow(m *managed) {
	if m.link == nil {
		m.collect()
	} else if !followWatcher(m) {
		return // it goes on without this Agent
	}
	p.mu.Lock()
	if m.lost {
		p.lose(m.id)
	} else if m.background && p.items[m.id] == m {
		p.remember(m.id, "finished")
	}
	p.unlock() // before m.done, so that whoever waits for it finds the marker saved
	close(m.done)
	p.mu.Lock()
	p.cleanup()
	p.unlock()
}

// endAfter stops a command that is still running when its time is used up.
func (m *managed) endAfter(deadline time.Duration) {
	t := time.NewTimer(deadline)
	defer t.Stop()
	select {
	case <-m.done:
	case <-t.C:
		m.err.Write([]byte("\nRemote Arc: authorized process time budget exhausted."))
		m.kill()
	}
}
