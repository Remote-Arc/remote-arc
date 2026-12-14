package screensharing

import (
	"context"
	"errors"
	"image/color"
	"io"
	"strings"
	"testing"
	"time"
)

// serveMessages signs in, takes the viewer's setup and then sends the
// given server messages as a Mac would, unencrypted, and reads whatever the
// viewer sends back until it disconnects.
func serveMessages(messages ...[]byte) func(m *fakeMac) {
	return func(m *fakeMac) {
		if !m.greet("alice", "secret", true) {
			return
		}
		m.recv(202)
		m.send(append(be.AppendUint16(nil, 3), 0, 0, 0))
		for _, n := range []int{66, 4, 8, 12, 20, 12, 10} {
			m.recv(n)
		}
		for _, message := range messages {
			m.send(message)
		}
		_, _ = io.Copy(io.Discard, m.c)
	}
}

// waitEnded waits for the connection to end and returns why.
func waitEnded(t *testing.T, own *Own) error {
	t.Helper()
	select {
	case <-own.Done():
		return own.Err()
	case <-time.After(5 * time.Second):
		t.Fatal("the connection stayed open")
		return nil
	}
}

func TestOwnSkipsWhatIsNotAPictureAndKeepsShowingIt(t *testing.T) {
	notPictures := [][]byte{
		{1, 0, 0, 0, 0, 2, 1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2}, // a colour map of two entries
		{2, 0x04, 0x07}, // the bell, and Apple's messages without a body
		append([]byte{3, 0, 0, 0, 0, 0, 0, 5}, "hello"...), // the other person's clipboard
		{0x14, 9, 0, 2, 9, 9},                              // Apple's state messages
		{0x23, 0, 1, 9},
		{0x51, 0, 0},
		{0x20, 0, 0, 0, 0, 0, 0, 0, 3, 1, 2, 3},
	}
	picture := append([]byte{0, 0, 0, 1}, rawRect(4, 2, 0x10, 0x20, 0x30)...)
	own, err, served := openPipe(t, serveMessages(append(notPictures, picture)...), "alice", "secret", 0x04, 0x05)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if img, n := own.Frame(0); img != nil {
			if got := img.RGBAAt(3, 1); n != 1 || got != (color.RGBA{0x10, 0x20, 0x30, 0xff}) {
				t.Fatalf("picture %d with %v, want the update after the other messages", n, got)
			}
			break
		}
		select {
		case <-own.Done():
			t.Fatalf("ended on a message that is not a picture: %v", own.Err())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("no picture after the other messages")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if w, h := own.Size(); w != 4 || h != 2 {
		t.Fatalf("size %dx%d, want the session's 4x2", w, h)
	}
	// Typing waits for encryption like every key, so nothing is typed yet.
	if err := own.Type("hi"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("typed before encryption: %v", err)
	}
	_ = own.Close()
	<-served
}

func TestOwnEndsOnAMessageItCannotRead(t *testing.T) {
	for _, tc := range []struct {
		name    string
		message []byte
		want    string
	}{
		{"unknown", []byte{0x99}, "unknown message (0x99)"},
		{"oversized clipboard", []byte{3, 0, 0, 0, 0x7f, 0xff, 0xff, 0xff}, "oversized message"},
		{"unusable screen size", oneRect(0, 0, encDesktopSize), "unusable screen size"},
		{"encoding not asked for", oneRect(4, 2, 7), "encoding it was not asked for"},
		{"unknown encryption", append(oneRect(0, 0, encSessionEncryption), append(be.AppendUint32(nil, 2), make([]byte, 32)...)...), "session encryption version 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			own, err, served := openPipe(t, serveMessages(tc.message), "alice", "secret", 0x04, 0x05)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := own.Wait(ctx); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Wait: %v, want %q", err, tc.want)
			}
			if err := waitEnded(t, own); !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ended with %v, want %q", err, tc.want)
			}
			_ = own.Close()
			<-served
		})
	}
}

// oneRect is a picture update of one rectangle header at 0,0.
func oneRect(w, h int, encoding int32) []byte {
	b := []byte{0, 0, 0, 1, 0, 0, 0, 0}
	b = be.AppendUint16(be.AppendUint16(b, uint16(w)), uint16(h))
	return be.AppendUint32(b, uint32(encoding))
}

func TestOwnFollowsTheSessionsScreenSize(t *testing.T) {
	// The other person's display settings or the session's own can change
	// its size: the picture is then the new size.
	update := []byte{0, 0, 0, 2, 0, 0, 0, 0, 0, 6, 0, 3}
	desktopSize := int32(encDesktopSize)
	update = be.AppendUint32(update, uint32(desktopSize))
	update = append(update, rawRect(6, 3, 0x40, 0x50, 0x60)...)
	own, err, served := openPipe(t, serveMessages(update), "alice", "secret", 0x04, 0x05)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if img, _ := own.Frame(0); img != nil {
			if img.Rect.Dx() != 6 || img.Rect.Dy() != 3 || img.RGBAAt(5, 2) != (color.RGBA{0x40, 0x50, 0x60, 0xff}) {
				t.Fatalf("picture %v with %v, want 6x3 in the update's colour", img.Rect, img.RGBAAt(5, 2))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no picture after the size changed: %v", own.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if w, h := own.Size(); w != 6 || h != 3 {
		t.Fatalf("size %dx%d", w, h)
	}
	_ = own.Close()
	<-served
}
