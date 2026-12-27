//go:build !windows

package netway

import "context"

// The settings of other systems are not read: there the Agent goes as it always has.
var (
	readSystem func() (Setting, error)
	askWindows func(ctx context.Context, script, target string) ([]string, error)
)
