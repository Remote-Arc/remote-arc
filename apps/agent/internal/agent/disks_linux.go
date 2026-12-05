package agent

import (
	"os"

	"golang.org/x/sys/unix"
)

func listDisks() []diskUsage {
	raw, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		return nil
	}
	return linuxDisks(string(raw))
}

// linuxDisks measures each local disk in a mounts table.
func linuxDisks(mounts string) []diskUsage {
	var disks []diskUsage
	for _, mount := range linuxMounts(mounts) {
		if disk, ok := statDisk(mount.point); ok {
			disks = append(disks, disk)
		}
	}
	// A container or an unusual root (overlay) still has "/".
	if len(disks) == 0 {
		if disk, ok := statDisk("/"); ok {
			disks = append(disks, disk)
		}
	}
	return disks
}

func statDisk(point string) (diskUsage, bool) {
	var st unix.Statfs_t
	if unix.Statfs(point, &st) != nil {
		return diskUsage{}, false
	}
	size := uint64(st.Frsize)
	if size == 0 {
		size = uint64(st.Bsize)
	}
	return diskUsage{
		Name:        point,
		TotalMB:     st.Blocks * size / (1024 * 1024),
		AvailableMB: st.Bavail * size / (1024 * 1024),
		System:      point == "/",
	}, true
}
