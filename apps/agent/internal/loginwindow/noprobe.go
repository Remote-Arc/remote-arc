//go:build !windows && !(darwin && loginwindowprobe)

package loginwindow

import (
	"context"
	"io"
)

// Release builds install only the app Remote Arc's Developer ID signed, and
// offer no probe operations (probe.go).
const allowUnsigned = false

var (
	extraOps     func(ctx context.Context, b backend, req Request) (Response, bool)
	probeCommand func(ctx context.Context, c *Client, args []string, out io.Writer) (bool, error)
)
