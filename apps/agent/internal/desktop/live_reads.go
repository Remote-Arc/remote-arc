package desktop

import "sync"

// frameReads is what a Live Desktop frame reads before its capture.
type frameReads struct {
	displays    []Display
	displaysErr error
	cx, cy      int
	cursorErr   error
	windows     []Window
	windowsErr  error
}

// readFrame reads the displays, the pointer and the window list at the same
// time. On a Mac each read starts a process and takes tens of milliseconds,
// so reading them together shortens every frame; Windows serves them one
// after another on its own thread anyway. All three finish before the
// capture starts, so the window list still comes from before it, as
// captureMasked needs.
func (m *Manager) readFrame() frameReads {
	var r frameReads
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		r.displays, r.displaysErr = m.p.Displays()
	}()
	go func() {
		defer wg.Done()
		r.cx, r.cy, r.cursorErr = m.p.Cursor()
	}()
	r.windows, r.windowsErr = m.p.Windows()
	wg.Wait()
	return r
}
