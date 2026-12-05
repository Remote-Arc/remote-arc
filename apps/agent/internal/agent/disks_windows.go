package agent

import (
	"os"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// listDisks reports each fixed drive (C:, D:, ...), not removable, network or optical drives.
func listDisks() []diskUsage {
	buf := make([]uint16, 254)
	n, err := windows.GetLogicalDriveStrings(uint32(len(buf)), &buf[0])
	if err != nil || n == 0 || int(n) > len(buf) {
		return nil
	}
	system := strings.ToUpper(os.Getenv("SystemDrive"))
	var disks []diskUsage
	// The roots come as "C:\", "D:\", ... each ended by a NUL.
	for _, root := range strings.Split(string(utf16.Decode(buf[:n])), "\x00") {
		if root == "" {
			continue
		}
		path, err := windows.UTF16PtrFromString(root)
		if err != nil || windows.GetDriveType(path) != windows.DRIVE_FIXED {
			continue
		}
		var available, total, free uint64
		if windows.GetDiskFreeSpaceEx(path, &available, &total, &free) != nil {
			continue
		}
		name := strings.ToUpper(strings.TrimRight(root, `\`))
		disks = append(disks, diskUsage{Name: name, TotalMB: total / (1024 * 1024), AvailableMB: available / (1024 * 1024), System: name == system})
	}
	return disks
}
