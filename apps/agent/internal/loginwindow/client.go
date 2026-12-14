//go:build !windows

package loginwindow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
)

// Client is the owner's Agent's side of the helper.
type Client struct {
	Socket string
	// Dir holds Socket. It must belong to RootUID and be writable by it
	// alone, so the socket is the helper's and not one planted to collect
	// the password.
	Dir     string
	RootUID int
	Timeout time.Duration
}

// NewClient is the Client for the installed helper's socket for the
// account uid, normally the caller's own (os.Getuid).
func NewClient(uid int) *Client {
	return &Client{Socket: SocketFor(uid), Dir: RunDir, RootUID: 0, Timeout: 20 * time.Second}
}

// ErrNotInstalled: no helper is listening, because it is not installed or
// the login window is not on the screen.
var ErrNotInstalled = errors.New("the login window helper is not running")

// trusted checks that Dir and Socket are the helper's.
func (c *Client) trusted() error {
	info, err := os.Lstat(c.Dir)
	if err != nil {
		return ErrNotInstalled
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || int(stat.Uid) != c.RootUID || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is not the login window helper's folder", c.Dir)
	}
	sock, err := os.Lstat(c.Socket)
	if err != nil {
		return ErrNotInstalled
	}
	if sock.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s is not the login window helper's socket", c.Socket)
	}
	return nil
}

func (c *Client) call(ctx context.Context, req Request, timeout time.Duration) (Response, error) {
	var resp Response
	if err := c.trusted(); err != nil {
		return resp, err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return resp, ErrNotInstalled
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := write(conn, req); err != nil {
		return resp, err
	}
	if err := read(conn, &resp); err != nil {
		return resp, fmt.Errorf("the login window helper did not answer: %v", err)
	}
	if !resp.OK {
		return resp, &Error{Code: resp.Code, Message: resp.Message}
	}
	return resp, nil
}

// Hello returns the running helper's protocol version.
func (c *Client) Hello(ctx context.Context) (int, error) {
	resp, err := c.call(ctx, Request{Op: OpHello}, 3*time.Second)
	return resp.Protocol, err
}

// Frame returns a PNG of the login window.
func (c *Client) Frame(ctx context.Context) ([]byte, error) {
	resp, err := c.call(ctx, Request{Op: OpFrame}, c.Timeout)
	return resp.PNG, err
}

// Update has the helper replace its copy of the app with app.
func (c *Client) Update(ctx context.Context, app string) error {
	_, err := c.call(ctx, Request{Op: OpUpdate, App: app}, 2*time.Minute)
	return err
}

// SignIn signs in at the login window as the owner. It returns once the
// password was typed; the caller checks that the owner's session came back.
func (c *Client) SignIn(ctx context.Context, password string) error {
	_, err := c.call(ctx, Request{Op: OpSignIn, Password: password}, c.Timeout)
	return err
}
