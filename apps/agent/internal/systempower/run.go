package systempower

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

// outputLimit is how much of a command's output is kept.
const outputLimit = 4096

// runCommand runs name with stdin as its whole input and returns how it
// ended within wait. keep leaves a program still running after wait (one
// holding a restart for its delay); otherwise it is stopped then, or when
// ctx ends.
func runCommand(ctx context.Context, stdin []byte, wait time.Duration, keep bool, name string, args ...string) (result, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = commandEnv
	cmd.Stdin = bytes.NewReader(stdin)
	out := &output{}
	cmd.Stdout, cmd.Stderr = out, out
	// A stopped program's children may hold its output open; stop waiting
	// for them.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return result{}, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var cancelled <-chan struct{}
	if !keep {
		cancelled = ctx.Done()
	}
	select {
	case err := <-done:
		var exit *exec.ExitError
		switch {
		case err == nil:
			return result{output: out.String()}, nil
		case errors.As(err, &exit):
			return result{code: exit.ExitCode(), output: out.String()}, nil
		case errors.Is(err, exec.ErrWaitDelay):
			// It ended well and left a child holding its output, as
			// fdesetup authrestart leaves shutdown(8) holding the restart.
			return result{output: out.String()}, nil
		}
		return result{}, err
	case <-timer.C:
	case <-cancelled:
	}
	if !keep {
		_ = cmd.Process.Kill()
		<-done
	}
	return result{running: true, output: out.String()}, nil
}

// output keeps the first outputLimit bytes a command writes.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if room := outputLimit - o.buf.Len(); room > 0 {
		o.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}
