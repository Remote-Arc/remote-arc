package cli

import "os"

// waitForProcess waits for any process here, not only for a child.
func waitForProcess(p *os.Process) { _, _ = p.Wait() }
