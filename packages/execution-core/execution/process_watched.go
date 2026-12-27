package execution

// The Agent's side of a watcher (process_watcher.go): starting a command under one,
// and finding those that an Agent before this one left.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// watchers is how this Agent starts commands that outlive it.
type watchers struct {
	dir, program, version, device string
	missing                       func(why error)
}

// errNoWatcher: no watcher could be started, and the command has not been either.
// It then runs as the Agent's own process, and an update waits for it.
var errNoWatcher = errors.New("no watcher")

// noWatcher says why, without the command and without a path of this computer: it goes
// to the Agent's log, whose last lines the owner can open in the Dashboard.
func noWatcher(why string) error { return fmt.Errorf("%w: %s", errNoWatcher, why) }

// withoutPath is what the system said, and not about which file.
func withoutPath(e error) string {
	var file *fs.PathError
	var program *exec.Error
	switch {
	case errors.As(e, &file):
		return file.Err.Error()
	case errors.As(e, &program):
		return program.Err.Error()
	}
	return e.Error()
}

const (
	// watcherReady is how long a watcher may take before it asks for its command.
	watcherReady = 10 * time.Second
	// watcherAnswer is how long one that is found may take to say what it watches.
	watcherAnswer = 5 * time.Second
	// longestSocket is what every system takes as the path of a socket.
	longestSocket = 103
)

// OutliveAgent gives background commands a watcher from now on. dir is where the
// sockets are, for this user alone; program is the Agent's own, of release version;
// device is the pairing, whose next Agent may have the commands. missing hears why a
// command has no watcher all the same.
func (p *Processes) OutliveAgent(dir, program, version, device string, missing func(why error)) {
	p.watchers = &watchers{dir: dir, program: program, version: version, device: device, missing: missing}
}

// watcherName is short, because the path of a socket may not be long.
func watcherName(id string) string { return strings.ReplaceAll(id, "-", "")[:16] }

// setsOut notes a watcher that is on its way to its command, so that this Agent's end
// ends it. It is false when that has come: then nothing begins any more.
func (p *Processes) setsOut(watcher *os.Process) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.onTheirWay = append(p.onTheirWay, watcher)
	}
	return !p.closed
}

// arrives is for a watcher that is met, or will not be.
func (p *Processes) arrives(watcher *os.Process) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onTheirWay = slices.DeleteFunc(p.onTheirWay, func(w *os.Process) bool { return w == watcher })
}

func (p *Processes) ending() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.closed }

func (p *Processes) launchWatched(ctx context.Context, o order) (*managed, error) {
	w := p.watchers
	if e := checkFolder(o.cwd); e != nil {
		return nil, e
	}
	id := randomID()
	socket := filepath.Join(w.dir, watcherName(id)+".sock")
	if len(socket) > longestSocket {
		return nil, noWatcher(fmt.Sprintf("the path of its socket has %d characters, and %d are the most", len(socket), longestSocket))
	}
	if e := os.MkdirAll(w.dir, 0700); e != nil {
		return nil, noWatcher("its folder: " + withoutPath(e))
	}
	cmd, stdin, stdout, e := startWatcher(w.program, watcherName(id))
	if e != nil {
		return nil, noWatcher("its program: " + withoutPath(e))
	}
	gone := make(chan struct{})
	leave := sync.OnceFunc(func() { stdin.Close(); go func() { _ = cmd.Wait(); close(gone) }() })
	defer leave()
	if !p.setsOut(cmd.Process) {
		endWatcher(cmd.Process)
		return nil, errCoreClosed
	}
	defer p.arrives(cmd.Process)
	says, told := json.NewEncoder(stdin), json.NewDecoder(stdout)
	slow := time.AfterFunc(watcherReady, func() { _ = cmd.Process.Kill() })
	var reply watchReply
	_ = says.Encode(watchOrder{ID: id, Command: o.command, Cwd: o.cwd, Seconds: o.seconds, Secret: o.secret, Deletes: o.deletes, Socket: socket, Version: w.version, Device: w.device})
	e = told.Decode(&reply)
	switch inTime := slow.Stop(); {
	case !inTime:
		return nil, noWatcher("it was not ready after " + watcherReady.String())
	case e != nil:
		leave()
		how := "still running"
		select {
		case <-gone:
			how = cmd.ProcessState.String()
		case <-time.After(time.Second):
		}
		return nil, noWatcher("it did not get ready (" + e.Error() + ", " + how + ")")
	case !reply.Ready:
		return nil, noWatcher(strings.ReplaceAll(reply.Error, socket, "its socket"))
	}
	// The caller may have been told by now that the result is unknown, and
	// have started the command again.
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	// From here on the command may run, so nothing starts it another way.
	reply = watchReply{}
	if says.Encode(watchBegin{Begin: true}) != nil || told.Decode(&reply) != nil {
		endWatcher(cmd.Process)
		return nil, errOutcomeUnknown
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	m, e := meetWatcher(socket)
	if e != nil {
		endWatcher(cmd.Process)
		return nil, errOutcomeUnknown
	}
	return m, nil
}

// endWatcher ends one that cannot be spoken to, and its command with it: a signal
// tells it to, and on Windows, which has none, its job does.
func endWatcher(watcher *os.Process) {
	if watcher.Signal(syscall.SIGTERM) != nil {
		_ = watcher.Kill()
	}
}

// WatchersSince is the first release that takes over what another left running.
const WatchersSince = "2.0.0-rc.2"

// startWatcher starts the program as a watcher, apart from this Agent, in the first
// way that works here (watcherCommands).
func startWatcher(program, name string) (cmd *exec.Cmd, in io.WriteCloser, out io.ReadCloser, e error) {
	for _, cmd = range watcherCommands(program, name) {
		if in, e = cmd.StdinPipe(); e != nil {
			continue
		}
		if out, e = cmd.StdoutPipe(); e != nil {
			continue
		}
		if e = cmd.Start(); e == nil {
			return cmd, in, out, nil
		}
	}
	return nil, nil, nil, e
}

// watchLink is this Agent's connection to one watcher.
type watchLink struct {
	conn  net.Conn
	about watchAbout
	heard *json.Decoder
	mu    sync.Mutex // one message at a time
	left  chan struct{}
	once  sync.Once
}

func (l *watchLink) say(what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.conn.SetWriteDeadline(time.Now().Add(watcherAnswer))
	_ = json.NewEncoder(l.conn).Encode(watchFrame{Type: what})
}

// leftBehind is closed when this Agent leaves the command to the next one.
func (m *managed) leftBehind() <-chan struct{} {
	if m.link == nil {
		return nil
	}
	return m.link.left
}

// leave ends the connection, not the command.
func (l *watchLink) leave() {
	l.once.Do(func() { close(l.left); l.conn.Close() })
}

// meetWatcher asks the watcher at socket what it watches.
func meetWatcher(socket string) (*managed, error) {
	conn, e := net.DialTimeout("unix", socket, watcherAnswer)
	if e != nil {
		return nil, e
	}
	l := &watchLink{conn: conn, heard: json.NewDecoder(conn), left: make(chan struct{})}
	var first watchFrame
	_ = conn.SetReadDeadline(time.Now().Add(watcherAnswer))
	if e = l.heard.Decode(&first); e == nil && (first.About == nil || first.About.ID == "") {
		e = errors.New("not a watcher")
	}
	if e != nil {
		conn.Close()
		return nil, e
	}
	_ = conn.SetReadDeadline(time.Time{})
	l.about = *first.About
	return &managed{id: l.about.ID, command: l.about.Command, cwd: l.about.Cwd, pid: l.about.PID, started: l.about.Started,
		link: l, background: true, done: make(chan struct{})}, nil
}

// followWatcher takes in what the watcher says until the command has ended. It is
// false when this Agent left before that.
func followWatcher(m *managed) bool {
	for {
		var frame watchFrame
		if m.link.heard.Decode(&frame) != nil {
			select {
			case <-m.link.left:
				return false
			default:
			}
			// Somebody ended the watcher. The command must not go on unseen.
			m.link.conn.Close()
			endLeft(m.pid)
			now := time.Now()
			m.mu.Lock()
			m.ended, m.lost = &now, true
			m.mu.Unlock()
			return true
		}
		switch {
		case frame.Type == "out":
			m.out.take(frame.Data, frame.Cut)
		case frame.Type == "err":
			m.err.take(frame.Data, frame.Cut)
		case frame.Type == "ended" && frame.Ended != nil:
			m.mu.Lock()
			m.ended, m.code = &frame.Ended.At, frame.Ended.Code
			if frame.Ended.Signal != "" {
				m.signal = frame.Ended.Signal
			}
			m.mu.Unlock()
			m.link.say("seen")
			// The watcher closes the connection once its socket is gone. Whoever is told
			// that the command has ended finds nothing of it any more.
			_ = m.link.conn.SetReadDeadline(time.Now().Add(watcherAnswer))
			_, _ = io.Copy(io.Discard, m.link.conn)
			m.link.conn.Close()
			return true
		}
	}
}

func (m *managed) isLost() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.lost }

// AdoptCommands lists the commands that an Agent before this one left in dir as this
// one's own, under the names they have. They count from here on, so call it before
// anything is started, reported or tidied. It says how many go on.
func (c *Core) AdoptCommands(dir, device string) int {
	found := findWatched(dir)
	mine := []*managed{}
	p := c.Processes
	p.mu.Lock()
	for _, m := range found {
		if m.link.about.Device != device {
			continue // of a pairing that is over, so nobody may see it
		}
		mine = append(mine, m)
		p.items[m.id] = m
		p.remember(m.id, "running")
	}
	p.unlock()
	c.resumeDeletes(mine)
	for _, m := range found {
		if m.link.about.Device == device {
			go p.follow(m)
		}
	}
	stopWatched(slices.DeleteFunc(found, func(m *managed) bool { return m.link.about.Device == device }))
	return len(mine)
}

// StopLeftCommands stops what an Agent that ended without a word left running in
// dir, for a computer on which nothing may run now. It says how many there were.
func StopLeftCommands(dir string) int {
	found := findWatched(dir)
	stopWatched(found)
	return len(found)
}

func stopWatched(found []*managed) {
	var stopping sync.WaitGroup
	for _, m := range found {
		stopping.Go(func() {
			go func() { followWatcher(m); close(m.done) }()
			m.stopAndWait()
		})
	}
	stopping.Wait()
}

// findWatched meets the watchers in dir, and clears what one that is gone left.
func findWatched(dir string) (found []*managed) {
	entries, _ := os.ReadDir(dir)
	met := make(chan *managed, len(entries))
	var meeting sync.WaitGroup
	for _, entry := range entries {
		name, isSocket := strings.CutSuffix(entry.Name(), ".sock")
		if !isSocket {
			continue
		}
		meeting.Go(func() {
			socket := filepath.Join(dir, entry.Name())
			if m, e := meetWatcher(socket); e == nil {
				met <- m
			} else if nobodyListens(e) {
				endScope(name)
				_ = os.Remove(socket)
			}
		})
	}
	meeting.Wait()
	close(met)
	for m := range met {
		found = append(found, m)
	}
	return found
}

// StayCount is how many of the running commands (ActiveCount) go on when another
// release takes this Agent's place.
func (p *Processes) StayCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	stay := 0
	for _, m := range p.items {
		select {
		case <-m.done:
		default:
			if m.link != nil {
				stay++
			}
		}
	}
	return stay
}

// WatcherVersions names the releases whose program a watcher still runs.
func (p *Processes) WatcherVersions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	versions := []string{}
	for _, m := range p.items {
		if m.link != nil {
			versions = append(versions, m.link.about.Version)
		}
	}
	return versions
}
