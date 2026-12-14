//go:build !windows

package loginwindow

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// backend is what the helper does on the computer (server_darwin.go).
type backend interface {
	// AtLoginWindow is true while the login window is on the screen: nobody
	// is signed in at the console.
	AtLoginWindow() bool
	// Capture returns a PNG of the main display.
	Capture(ctx context.Context) ([]byte, error)
	// SignIn selects the owner's account and types password, then Return.
	SignIn(ctx context.Context, password string) error
	// Update replaces the helper's copy of the app with app, a Remote Arc
	// app no older than its own, so an Agent update needs no sudo.
	Update(ctx context.Context, app string) error
}

// signInMax bounds a password, as the Relay's unlock route does.
const signInMax = 1024

// connTimeout bounds one connection: a sign-in waits for the login window.
const connTimeout = time.Minute

type server struct {
	owner int
	b     backend
	// peer is the account on the other end of a connection.
	peer func(net.Conn) (int, error)
	// extra serves operations only a test build has (probe.go).
	extra func(ctx context.Context, b backend, req Request) (Response, bool)
	// exit ends the helper after an update; launchd starts the new copy.
	exit func()
	// lock runs one operation at a time across every account the helper
	// serves: a picture is never taken while a password is being typed,
	// and sign-ins never overlap, so two passwords never mix in one field.
	lock *sync.Mutex
}

// serveOwners serves each account on its own listener, from listen, with
// the server newServer makes for it, until ctx ends. Every account's
// server shares one lock. An account whose socket another helper answers on
// (errSocketTaken) is served once that helper stops (waitToClaim).
func serveOwners(ctx context.Context, owners []int, listen func(owner int) (net.Listener, error), newServer func(owner int) *server) error {
	var listeners []net.Listener
	closeAll := func() {
		for _, l := range listeners {
			if l != nil {
				_ = l.Close()
			}
		}
	}
	for _, owner := range owners {
		l, err := listen(owner)
		if err != nil && !errors.Is(err, errSocketTaken) {
			closeAll()
			return err
		}
		listeners = append(listeners, l)
	}
	lock := new(sync.Mutex)
	var served sync.WaitGroup
	for i, owner := range owners {
		s := newServer(owner)
		s.lock = lock
		served.Add(1)
		go func() {
			defer served.Done()
			l := listeners[i]
			if l == nil {
				if l = waitToClaim(ctx, owner, listen); l == nil {
					return
				}
				defer context.AfterFunc(ctx, func() { _ = l.Close() })()
			}
			_ = s.serve(ctx, l)
		}()
	}
	<-ctx.Done()
	closeAll()
	served.Wait()
	return ctx.Err()
}

// serve answers connections until l closes.
func (s *server) serve(ctx context.Context, l net.Listener) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				return ctx.Err()
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go s.handle(ctx, conn)
	}
}

// handle answers one request from the owner's account. Anyone else gets no
// answer at all. It checks the account, not the program: any program the
// owner's account runs is answered (docs/live-computer.md).
func (s *server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(connTimeout))
	if uid, err := s.peer(conn); err != nil || uid != s.owner {
		return
	}
	var req Request
	if err := read(conn, &req); err != nil {
		return
	}
	resp := s.do(ctx, req)
	_ = write(conn, resp)
	if req.Op == OpUpdate && resp.OK && s.exit != nil {
		s.exit()
	}
}

func refuse(code, message string) Response {
	return Response{Code: code, Message: message}
}

func (s *server) do(ctx context.Context, req Request) Response {
	s.lock.Lock()
	defer s.lock.Unlock()
	switch req.Op {
	case OpHello:
		return Response{OK: true, Protocol: Protocol}
	case OpFrame:
		if !s.b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "someone is signed in at the screen")
		}
		png, err := s.b.Capture(ctx)
		if err != nil {
			return refuse(ErrCaptureFailed, err.Error())
		}
		// Someone signed in while it was taken: the picture may show them.
		if !s.b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "someone signed in at the screen")
		}
		return Response{OK: true, PNG: png}
	case OpSignIn:
		if req.Password == "" || len(req.Password) > signInMax {
			return refuse(ErrBadRequest, "no password, or one that is too long")
		}
		if !s.b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "someone is signed in at the screen")
		}
		if err := s.b.SignIn(ctx, req.Password); err != nil {
			return refuse(ErrSignInFailed, err.Error())
		}
		return Response{OK: true}
	case OpUpdate:
		if req.App == "" {
			return refuse(ErrBadRequest, "no app to update from")
		}
		if err := s.b.Update(ctx, req.App); err != nil {
			return refuse(ErrUpdateFailed, err.Error())
		}
		return Response{OK: true}
	}
	if s.extra != nil {
		if resp, ok := s.extra(ctx, s.b, req); ok {
			return resp
		}
	}
	return refuse(ErrBadRequest, "unknown operation")
}
