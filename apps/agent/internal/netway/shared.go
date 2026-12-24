package netway

import (
	"path/filepath"
	"sync"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// Shared is this program's Router: what one part of it learns about the way, all
// others know.
var Shared = sync.OnceValue(func() *Router {
	return &Router{
		Read: readSystem, Script: askWindows,
		File: func() string { return filepath.Join(config.Dir(), "agent", "network-way.json") },
	}
})
