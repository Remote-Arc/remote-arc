//go:build !windows

package kept

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// namesOf is how many names (hard links) a file has.
func namesOf(path string) (uint64, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Nlink), nil
}

// space is what is free for this user on the disk, and its size.
func space(dir string) (free, total uint64, err error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), uint64(st.Blocks) * uint64(st.Bsize), nil
}

// tryLock locks an open file until it is closed, which the system does when
// this process ends. It is false while another holder has it.
func tryLock(f *os.File) bool {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// hasContent: a file, and not a pipe or a device.
func hasContent(info fs.FileInfo) bool { return info.Mode().IsRegular() }
