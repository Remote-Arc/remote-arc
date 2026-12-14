//go:build darwin

package loginwindow

import (
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

// restartRunning stops a helper that is serving the login window now, so
// launchd (KeepAlive) starts it again from the copy and settings install or
// uninstall has just put in place. Without it a change would wait for the
// next login window. It looks for it on the sockets of owners, the accounts
// it may be serving, and signals only the root process listening on one in
// the folder only root can write.
func restartRunning(out io.Writer, owners []int) {
	for _, owner := range owners {
		if restartOn(out, owner) {
			return
		}
	}
}

// restartOn signals the helper listening on owner's socket, and reports
// whether one did.
func restartOn(out io.Writer, owner int) bool {
	if err := NewClient(owner).trusted(); err != nil {
		return false
	}
	conn, err := net.DialTimeout("unix", SocketFor(owner), 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	if uid, err := peerUID(conn); err != nil || uid != 0 {
		return false
	}
	pid, err := peerPID(conn)
	if err != nil || pid <= 1 {
		return false
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		_, _ = fmt.Fprintf(out, "Could not restart the running helper: %v\n", err)
		return true
	}
	_, _ = fmt.Fprintln(out, "Restarted the running helper, so the login window uses the change now.")
	return true
}
