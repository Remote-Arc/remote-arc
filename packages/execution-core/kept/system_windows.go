package kept

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// namesOf is how many names (hard links) a file has.
func namesOf(path string) (uint64, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	h, err := windows.CreateFile(name, 0, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return 0, err
	}
	return uint64(info.NumberOfLinks), nil
}

// space is what is free for this user on the disk, and its size.
func space(dir string) (free, total uint64, err error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var all uint64
	err = windows.GetDiskFreeSpaceEx(name, &free, &total, &all)
	return free, total, err
}

// tryLock locks an open file until it is closed, which the system does when
// this process ends. It is false while another holder has it.
func tryLock(f *os.File) bool {
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, new(windows.Overlapped)) == nil
}

// hasContent: a file. Programs such as OneDrive mark the files they look after, and Go
// calls those irregular, as it does a junction, which leads to a folder.
func hasContent(info fs.FileInfo) bool {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode().IsRegular() || ok && info.Mode()&fs.ModeType == fs.ModeIrregular &&
		data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0
}

// onlineOnly: OneDrive and others show files whose content is not here yet.
func onlineOnly(info fs.FileInfo) bool {
	const notHere = windows.FILE_ATTRIBUTE_OFFLINE | windows.FILE_ATTRIBUTE_RECALL_ON_OPEN | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&notHere != 0
}
