package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

// Tests shorten both.
var (
	// writeStall is how long the way to the Relay may take nothing before the
	// connection is given up.
	writeStall = 15 * time.Second
	// writeLimit is how long one message may take altogether, because reports
	// and other answers wait behind it. It must stay well below the 75 seconds
	// after which the Relay doubts a computer it hears nothing from.
	writeLimit = 60 * time.Second
)

const (
	// writeStep is how much of a message has writeStall to go out.
	writeStep = 32 * 1024
	// maxReplies is how many small answers may wait behind a large message.
	maxReplies = 256
)

// errGivenUp: a message was cut short, because the line cannot take it in time.
// The connection is well, and the Relay drops what is not a whole message.
var errGivenUp = errors.New("the message is too large for this connection")

// errTooLate: a message was not sent, because nobody waits for it any more.
var errTooLate = errors.New("the message is too late for whoever waited for it")

// errWriteStalled: the way to the Relay took nothing for writeStall.
var errWriteStalled = errors.New("the connection to the Relay takes nothing any more")

// relayWriter sends one message at a time. A large result on a slow uplink
// takes a while: as long as it moves, the connection is well. With 15 seconds
// for the whole message, such a result ended the connection, was lost with
// every other call, and did the same each time the AI asked again.
type relayWriter struct {
	turn    chan struct{} // taken while a message goes out
	conn    *websocket.Conn
	ctx     context.Context // the session's
	pace    *linePace
	stalled atomic.Bool
}

func newRelayWriter(conn *websocket.Conn) *relayWriter {
	return &relayWriter{turn: make(chan struct{}, 1), conn: conn, ctx: context.Background(), pace: newLinePace()}
}

// wait returns once the messages before are out, or the session is over.
func (w *relayWriter) wait() error {
	select {
	case w.turn <- struct{}{}:
		return nil
	case <-w.ctx.Done():
		return w.ctx.Err()
	}
}

// send sends a message. One that is given up is not missed: the next report
// or picture says more.
func (w *relayWriter) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := w.wait(); err != nil {
		return err
	}
	defer func() { <-w.turn }()
	if err := w.write(data, time.Now().Add(writeLimit)); !errors.Is(err, errGivenUp) {
		return err
	}
	return nil
}

// sendResult sends the answer to a call, whose caller waits until deadline when
// that is set. begins is called when it is this one's turn. When the line cannot
// take it in time, a short answer says so, and this returns errGivenUp. One whose
// time was up before its turn returns errTooLate and is not sent: others wait
// behind it. A small one goes out all the same. It costs the line nothing, and it
// may say that by this computer's clock every call comes too late.
func (w *relayWriter) sendResult(id string, data json.RawMessage, deadline time.Time, begins func()) error {
	if err := w.wait(); err != nil {
		return err
	}
	defer func() { <-w.turn }()
	if len(data) > writeStep && !deadline.IsZero() && !time.Now().Before(deadline) {
		return errTooLate
	}
	begins()
	last := time.Now().Add(writeLimit)
	if !deadline.IsZero() && deadline.Before(last) {
		last = deadline
	}
	if len(data) > aheadBytes {
		// The Relay sees a message once it is complete. A word before this one
		// starts the time anew after which it takes the computer for gone.
		if err := w.write([]byte(`{"type":"ping"}`), last); err != nil {
			return err
		}
	}
	if err := w.write(data, last); !errors.Is(err, errGivenUp) {
		return err
	}
	if err := w.write(tooLargeAnswer(id, len(data)), time.Now().Add(writeLimit)); err != nil {
		return err
	}
	return errGivenUp
}

// tooLargeAnswer is what stands for a result of size bytes that cannot go out.
func tooLargeAnswer(id string, size int) json.RawMessage {
	return answerOf(id, callOutcome{err: errors.New(resultTooLarge(size))})
}

// The Relay knows it by its start (mcp-errors.ts).
func resultTooLarge(size int) string {
	return fmt.Sprintf("RESULT_TOO_LARGE_FOR_CONNECTION: The computer finished this operation, but its result (%.1f MB) is too large for the computer's slow connection to send in time. Do not repeat an operation that changes something. Ask for a smaller part, for example fewer lines of a file or a shorter output.", float64(size)/(1<<20))
}

// write sends one message, or gives it up when it would not arrive by last.
// Call it when it is this one's turn.
func (w *relayWriter) write(data []byte, last time.Time) error {
	size := len(data)
	w.pace.begins(size)
	message, err := w.conn.NextWriter(websocket.TextMessage)
	if err != nil {
		return w.failed(err)
	}
	for first := true; len(data) > 0; first = false {
		stall, err := w.pace.room(w.ctx, func() bool { return !first && w.pace.late(len(data), last) })
		if errors.Is(err, errGivenUp) {
			w.conn.SetWriteDeadline(time.Now().Add(writeStall))
			if _, err := message.Write(restOfCharacter(data)); err != nil {
				return w.failed(err)
			}
			if err := message.Close(); err != nil {
				return w.failed(err)
			}
			w.pace.ends(size)
		}
		if err != nil {
			return err
		}
		step, began := data[:min(writeStep, len(data))], time.Now()
		data = data[len(step):]
		until := began.Add(stall)
		w.conn.SetWriteDeadline(until)
		if _, err = message.Write(step); err == nil && len(data) == 0 {
			err = message.Close()
		}
		if ask := w.pace.wrote(len(step), began, len(data) == 0); err == nil && ask != "" {
			err = w.conn.WriteControl(websocket.PingMessage, []byte(ask), until)
		}
		if err != nil {
			return w.failed(err)
		}
	}
	w.pace.ends(size)
	return nil
}

// restOfCharacter is what completes a character that data begins in the middle
// of. A message must be valid text even when it is cut short.
func restOfCharacter(data []byte) []byte {
	n := 0
	for n < len(data) && n < utf8.UTFMax && !utf8.RuneStart(data[n]) {
		n++
	}
	return data[:n]
}

// why is what ended the session: a stall here closes the connection, and the
// loop that reads from it only sees that it is closed.
func (w *relayWriter) why(err error) error {
	if w.stalled.Load() {
		return errWriteStalled
	}
	return err
}

// failed notes why the connection can no longer be written to.
func (w *relayWriter) failed(err error) error {
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		w.stalled.Store(true)
		return errWriteStalled
	}
	return err
}

// aside returns what sends the short answers of the loop that reads from the
// Relay, and a channel that closes once it has stopped, which it does when ctx
// ends. That loop must never wait for a large message on its way out: until it
// reads again no call is seen and no answer to a ping, and a connection that is
// well is given up. An answer that finds no room is dropped, and the Relay
// reports that none came. One that cannot be sent ends the connection.
func aside(ctx context.Context, send func(any) error, end func()) (reply func(any), stopped <-chan struct{}) {
	waiting, done := make(chan any, maxReplies), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case answer := <-waiting:
				if send(answer) != nil {
					end()
					return
				}
			}
		}
	}()
	return func(answer any) {
		select {
		case waiting <- answer:
		default:
		}
	}, done
}
