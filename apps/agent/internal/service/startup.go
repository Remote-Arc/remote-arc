package service

import (
	"context"
	"errors"
	"sync"
	"time"
)

// Whether this computer starts the Agent at the next sign-in is the person's to say.
// macOS (System Settings > General > Login Items) and Windows (Settings > Apps > Startup,
// and Task Manager) keep a switch of their own for every such program. launchctl and the
// Run key neither show it nor change it: with it off, the Agent runs when it is started
// now and is not there after a restart. So Enable alone cannot promise that it comes back.

// Startup asks the operating system about that switch, and remembers its answer a while.
// Nil is a system without one.
type Startup struct {
	// Off is whether the person has it off, or nil when the system does not say for sure.
	Off func() *bool
	// Open shows the page of the system's settings that has it.
	Open func() error

	mu     sync.Mutex
	last   *bool
	until  time.Time
	asking chan struct{} // closed when the question under way is answered
	round  int           // forget begins the next: an older question's answer is not kept
}

const (
	// The Agent reports itself every 30 seconds. While the switch is off, each report
	// asks again, so that turning it on shows; otherwise the last answer holds longer.
	startupOnFor      = 10 * time.Minute
	startupOffFor     = 20 * time.Second
	startupUnknownFor = time.Minute
	// startupLimit is how long a report waits for the system's answer.
	startupLimit = 5 * time.Second
)

func holdsFor(off *bool) time.Duration {
	switch {
	case off == nil:
		return startupUnknownFor
	case *off:
		return startupOffFor
	}
	return startupOnFor
}

// off is the person's switch as the system last said, or nil when it is not known.
func (s *Startup) off() *bool {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if time.Now().Before(s.until) {
		defer s.mu.Unlock()
		return s.last
	}
	asking := s.asking
	if asking == nil {
		asking = make(chan struct{})
		s.asking = asking
		go s.ask(asking, s.round)
	}
	s.mu.Unlock()
	limit := time.NewTimer(startupLimit)
	defer limit.Stop()
	select {
	case <-asking:
	case <-limit.C:
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

func (s *Startup) ask(asking chan struct{}, round int) {
	off := s.Off()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last, s.asking = off, nil
	if s.round == round {
		s.until = time.Now().Add(holdsFor(off))
	}
	close(asking)
}

// forget has the next report ask the system again.
func (s *Startup) forget() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.until = time.Time{}
	s.round++
}

// LookAtStartup asks the system now, whatever it said before.
func (c *Controller) LookAtStartup() *bool {
	c.Startup.forget()
	return c.Startup.off()
}

// OffersStartupSettings reports whether this system has such a page to show.
func (c *Controller) OffersStartupSettings() bool { return c.Startup != nil }

// OpenStartupSettings shows the page on this computer's screen. Only the person can turn
// the switch there, so nothing here does it for them.
func (c *Controller) OpenStartupSettings(ctx context.Context) error {
	if c.Startup == nil {
		return errors.New("STARTUP_SETTINGS_UNSUPPORTED: this system has no such setting")
	}
	opened := make(chan error, 1)
	go func() { opened <- c.Startup.Open() }()
	limit := time.NewTimer(2 * startupLimit)
	defer limit.Stop()
	select {
	case err := <-opened:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-limit.C:
		return errors.New("STARTUP_SETTINGS_UNCONFIRMED: this computer did not say that it opened them")
	}
}

// Warnings says what a person should know about this computer coming back by itself. The
// log has it, for someone who never opens the Dashboard.
func (s Status) Warnings() []string {
	warnings := []string{}
	for _, warning := range []string{s.LogoutWarning(), s.startupWarning()} {
		if warning != "" {
			warnings = append(warnings, warning)
		}
	}
	return warnings
}

// startupWarning says that the Agent is not there after a restart, or is empty.
func (s Status) startupWarning() string {
	if s.StartupOff == nil || !*s.StartupOff {
		return ""
	}
	where := "Settings > Apps > Startup"
	if s.Service == "launchd" {
		where = "System Settings > General > Login Items"
	}
	return "RemoteArc is connected now, but won't come back after a restart: it is off in this computer's settings. Turn it on in " + where + "."
}

// startupApproval reads Windows' own note of the switch (StartupApproved\Run). Without
// one the person never turned it, and Windows starts the program. Its first byte is 2 or
// 6 for on and 3 or 7 for off; anything else is not known.
func startupApproval(note []byte, found bool) *bool {
	off := false
	if !found {
		return &off
	}
	if len(note) == 0 {
		return nil
	}
	switch note[0] {
	case 2, 6:
		return &off
	case 3, 7:
		off = true
		return &off
	}
	return nil
}
