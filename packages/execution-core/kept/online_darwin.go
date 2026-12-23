package kept

import (
	"io/fs"
	"syscall"
)

// onlineOnly: iCloud Drive and others show files whose content is not here yet.
func onlineOnly(info fs.FileInfo) bool {
	const dataless = 0x40000000 // SF_DATALESS
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Flags&dataless != 0
}
