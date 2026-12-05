package agent

import "golang.org/x/sys/unix"

func listDisks() []diskUsage {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || count <= 0 {
		return nil
	}
	buf := make([]unix.Statfs_t, count)
	count, err = unix.Getfsstat(buf, unix.MNT_NOWAIT)
	if err != nil {
		return nil
	}
	mounts := make([]macMount, 0, count)
	for _, st := range buf[:count] {
		size := uint64(st.Bsize)
		mounts = append(mounts, macMount{
			point:       unix.ByteSliceToString(st.Mntonname[:]),
			from:        unix.ByteSliceToString(st.Mntfromname[:]),
			fstype:      unix.ByteSliceToString(st.Fstypename[:]),
			flags:       st.Flags,
			totalMB:     st.Blocks * size / (1024 * 1024),
			availableMB: st.Bavail * size / (1024 * 1024),
		})
	}
	return macDisks(mounts)
}
