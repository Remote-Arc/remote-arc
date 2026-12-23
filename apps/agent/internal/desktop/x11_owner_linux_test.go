//go:build linux

package desktop

import (
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// On a real X11 screen the owner drags from Live Desktop while the mouse at the
// computer moves. A move between the two steps of the release used to keep the
// button down for good, also after the connection had ended.
func TestTheOwnersButtonComesUpWhileTheMouseMoves(t *testing.T) {
	ownX11Display(t)
	p := &x11Platform{}
	if err := p.Ready(); err != nil {
		t.Skip(err)
	}
	mouse, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := xtest.Init(mouse); err != nil {
		t.Fatal(err)
	}
	root := xproto.Setup(mouse).DefaultScreen(mouse).Root
	held := func() bool {
		at, err := xproto.QueryPointer(mouse, root).Reply()
		return err == nil && at.Mask&xproto.ButtonMask1 != 0
	}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
				xtest.FakeInput(mouse, xproto.MotionNotify, 0, 0, root, int16(300+i%200), 300, 0)
				mouse.Sync()
			}
		}
	}()
	m := newManager(p, time.Now)
	stuck := 0
	for range 100 {
		m.QueueInput("s", 1, map[string]any{"kind": "down", "x": 0.2, "y": 0.2, "display": 0.0}, false)
		m.QueueInput("s", 2, map[string]any{"kind": "up", "x": 0.6, "y": 0.6, "display": 0.0}, false)
		m.QueueInput("s", 0, nil, true) // the viewer leaves
		time.Sleep(15 * time.Millisecond)
		<-m.EndAllInput() // and the connection ends
		if held() {
			stuck++
			xtest.FakeInput(mouse, xproto.ButtonRelease, 1, 0, root, 0, 0, 0)
			mouse.Sync()
		}
	}
	close(stop)
	<-stopped
	if stuck > 0 {
		t.Fatalf("%d of 100 times the left button was still down", stuck)
	}
}
