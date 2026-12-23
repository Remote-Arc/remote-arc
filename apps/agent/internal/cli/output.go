package cli

import (
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
)

// synchronizedWriter is the Agent's output: one line at a time, whoever writes.
type synchronizedWriter struct {
	sync.Mutex
	io.Writer
	colored bool
}

func (s *synchronizedWriter) TerminalColor() bool { return s.colored }

func (s *synchronizedWriter) Write(b []byte) (int, error) {
	s.Lock()
	defer s.Unlock()
	return s.Writer.Write(b)
}

// outliveOutput keeps the Agent running when nobody reads its output any more:
// the desktop app that started it has quit, or a log collector has gone. Go
// otherwise ends a program that writes to a broken standard output or error
// (os/signal, "SIGPIPE"), here in the middle of a call and without releasing
// the execution lease. The write returns an error instead, and the log file
// goes on. Windows has no such signal. Commands the Agent starts still get the
// signal's default: only a signal ignored outright is inherited, and this one
// is received.
//
// What Go's log package prints, which is what starting a browser task does,
// waits for nobody either: Windows holds writes to a console window while text
// is selected in it (journal.Unblocked). events is the Agent's own log, which
// gets a moment to finish at the end.
func outliveOutput(events *journal.Journal) (stop func()) {
	broken := make(chan os.Signal, 1)
	signal.Notify(broken, syscall.SIGPIPE)
	usual := log.Writer()
	log.SetOutput(journal.Unblocked(usual))
	return func() {
		events.Settle()
		signal.Stop(broken)
		log.SetOutput(usual)
	}
}
