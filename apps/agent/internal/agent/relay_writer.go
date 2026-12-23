package agent

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Tests shorten both.
var (
	// writeStall is how long the way to the Relay may take nothing before the
	// connection is given up.
	writeStall = 15 * time.Second
	// writeLimit is how long one message may take altogether, because reports
	// and other answers wait behind it.
	writeLimit = 60 * time.Second
)

const (
	// writeStep is how much of a message has writeStall to go out.
	writeStep = 32 * 1024
	// maxReplies is how many small answers may wait behind a large message.
	maxReplies = 256
)

// relayWriter sends one message at a time. A large result on a slow uplink
// takes a while: as long as it moves, the connection is well. With 15 seconds
// for the whole message, such a result ended the connection, was lost with
// every other call, and did the same each time the AI asked again.
type relayWriter struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (w *relayWriter) send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	last := time.Now().Add(writeLimit)
	message, err := w.conn.NextWriter(websocket.TextMessage)
	if err != nil {
		return err
	}
	for len(data) > 0 {
		step := data[:min(writeStep, len(data))]
		data = data[len(step):]
		until := time.Now().Add(writeStall)
		if until.After(last) {
			until = last
		}
		w.conn.SetWriteDeadline(until)
		if _, err := message.Write(step); err != nil {
			return err
		}
	}
	return message.Close()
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
