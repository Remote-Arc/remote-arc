package agent

import (
	"context"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
)

// computerStateWait is how long a hello waits for this computer's state. A
// collection that takes longer goes on by itself: the hello carries the last
// result with its age, and another follows once the new one is there. Tests
// shorten it.
var computerStateWait = 3 * time.Second

// computerSample is what a hello says about this computer that takes system
// commands to learn: its background service and its load.
type computerSample struct {
	background   service.Status
	backgroundAt time.Time // zero until the first collection ends
	capacity     map[string]any
	capacityAt   time.Time
}

// computerState collects samples, one collection at a time. On a slow computer,
// or one whose service manager does not answer, one takes up to a minute.
// Nothing that keeps the connection alive may wait for it.
type computerState struct {
	mu      sync.Mutex
	last    computerSample
	running chan struct{} // closed when the collection under way ends; nil when none is
	missed  bool          // a hello stopped waiting for the collection under way
	late    chan struct{}
}

// ready receives once for each collection that ended after a hello had
// stopped waiting for it.
func (s *computerState) ready() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lateLocked()
}

func (s *computerState) lateLocked() chan struct{} {
	if s.late == nil {
		s.late = make(chan struct{}, 1)
	}
	return s.late
}

func (s *computerState) latest() computerSample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// refresh starts a collection unless one is under way, waits for it up to
// computerStateWait and returns the latest sample there is.
func (s *computerState) refresh(ctx context.Context, collect func() computerSample) computerSample {
	s.mu.Lock()
	running := s.running
	if running == nil {
		running = make(chan struct{})
		s.running = running
		go s.collect(running, collect)
	}
	s.mu.Unlock()
	timer := time.NewTimer(computerStateWait)
	defer timer.Stop()
	select {
	case <-running:
	case <-ctx.Done():
	case <-timer.C:
		s.mu.Lock()
		s.missed = s.missed || s.running == running
		s.mu.Unlock()
	}
	return s.latest()
}

// know records the background service's status after the Agent changed it. A
// collection that began before the change does not undo it.
func (s *computerState) know(status service.Status) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last.background, s.last.backgroundAt = status, time.Now()
}

// startsAgain records that the person turned on the system's own switch for the Agent
// (startup.go), and has the connection say so now.
func (s *computerState) startsAgain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last.backgroundAt.IsZero() {
		return // the first hello with a sample says it
	}
	on := false
	s.last.background.StartupOff, s.last.backgroundAt = &on, time.Now()
	select {
	case s.lateLocked() <- struct{}{}:
	default:
	}
}

func (s *computerState) collect(running chan struct{}, collect func() computerSample) {
	began := time.Now()
	sample := collect()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last.backgroundAt.After(began) {
		sample.background, sample.backgroundAt = s.last.background, s.last.backgroundAt
	}
	s.last, s.running = sample, nil
	close(running)
	if s.missed {
		s.missed = false
		select {
		case s.lateLocked() <- struct{}{}:
		default:
		}
	}
}

// computer is this computer's state for a hello or heartbeat.
func (a *Agent) computer(ctx context.Context) computerSample {
	// Not the connection's context: a sample outlives a connection that drops.
	collectCtx := context.WithoutCancel(ctx)
	return a.state.refresh(ctx, func() computerSample {
		sample := computerSample{background: a.Background.Status(collectCtx), backgroundAt: time.Now()}
		sample.capacity, sample.capacityAt = a.capacity.measure(collectCtx)
		return sample
	})
}
