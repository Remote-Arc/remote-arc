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

// readFrame reads the displays, the pointer and, with windows, the window
// list at the same time. A read can take tens of milliseconds where it
// starts a process, so reading them together shortens every frame; Windows
// serves them one after another on its own thread anyway. All three finish
// before the capture starts, so the window list still comes from before it,
// as captureMasked needs. A streamed frame checks its own windows
// (live_stream.go).
func (m *Manager) readFrame(windows bool) frameReads {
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
	if windows {
		r.windows, r.windowsErr = m.p.Windows()
	}
	wg.Wait()
	return r
}
