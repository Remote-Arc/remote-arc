//go:build !windows

package agent

import "context"

func windowsCapacity(context.Context) (float64, uint64, uint64, bool) { return -1, 0, 0, false }
