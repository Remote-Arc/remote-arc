//go:build !windows && !darwin

package kept

import "io/fs"

// onlineOnly: no file system here shows files whose content is elsewhere.
func onlineOnly(fs.FileInfo) bool { return false }
