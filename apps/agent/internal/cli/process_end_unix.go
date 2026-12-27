//go:build !windows

package cli

import "os"

// waitForProcess has nothing to wait for: here a watcher has a session of its own.
func waitForProcess(*os.Process) {}
