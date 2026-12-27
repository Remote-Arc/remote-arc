// Package lifeline ends the coding agents that this Agent started when the Agent
// is gone without having ended them: killed, crashed, or out of memory. Left
// alone, Claude Code works its turn to the end with nobody to see it or to answer
// it, and the Agent that comes back starts another for the same conversation, in
// the same folder.
//
// They end at once, by what each system has for it: on Windows a job object that
// the system closes with the Agent (grip_windows.go), elsewhere a small process
// that holds the other end of a pipe (grip_unix.go). Linux can also signal a
// process when its parent dies, but means the thread that started it, and a Go
// program does not choose which one that is.
//
// Should that fail, the next Agent ends them before it connects (left.go).
//
// An Agent that stops in good order ends them itself, as it always did, and says
// so here (Release). Whatever it leaves running then goes on.
package lifeline

import "sync"

// Line is this Agent's hold on what it started.
type Line struct {
	mu   sync.Mutex
	grip grip
	held map[string]Process
}

// New makes the line of an Agent whose own program is at program.
func New(program string) *Line {
	l := &Line{held: map[string]Process{}}
	l.grip = newGrip(program, &l.mu)
	return l
}

// Hold ends the process and what it started together with this Agent, until letGo
// is called. It must have been started just now, by this Agent, in a process group
// of its own. name is a file's name, and one of its own.
func (l *Line) Hold(name string, pid int) (letGo func()) {
	p := Process{PID: pid, Started: StartedAt(pid)}
	if p.Started == "" {
		return func() {} // it has ended already
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.held[name] = p
	note(name, p)
	l.grip.hold(p)
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if _, held := l.held[name]; held {
			delete(l.held, name)
			forget(name)
			l.grip.letGo(p)
		}
	})
}

// Release is for an Agent that stops in good order: what still runs may go on.
func (l *Line) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for name := range l.held {
		forget(name)
	}
	clear(l.held)
	l.grip.release()
}
