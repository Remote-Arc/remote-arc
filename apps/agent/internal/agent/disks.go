package agent

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// One local disk as the owner sees it: where it is mounted (a drive letter on
// Windows) and how much of it is free. Only local disks are listed, never
// network shares, and only their size: nothing about the files on them.
type diskUsage struct {
	Name        string
	TotalMB     uint64
	AvailableMB uint64
	// System holds the operating system: "/" on a Mac or Linux, the system drive on Windows.
	System bool
}

const maxDisks = 8

// diskValues orders the disks (the system disk first) and keeps at most maxDisks.
func diskValues(disks []diskUsage) []map[string]any {
	kept := make([]diskUsage, 0, len(disks))
	for _, disk := range disks {
		if disk.Name != "" && disk.TotalMB > 0 && disk.AvailableMB <= disk.TotalMB {
			kept = append(kept, disk)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].System != kept[j].System {
			return kept[i].System
		}
		return kept[i].Name < kept[j].Name
	})
	if len(kept) > maxDisks {
		kept = kept[:maxDisks]
	}
	if len(kept) == 0 {
		return nil
	}
	values := make([]map[string]any, len(kept))
	for i, disk := range kept {
		values[i] = map[string]any{"name": disk.Name, "totalMB": disk.TotalMB, "availableMB": disk.AvailableMB}
		if disk.System {
			values[i]["system"] = true
		}
	}
	return values
}

type mountEntry struct{ source, point, fstype string }

// Filesystems that hold a person's own files on Linux. 9p and drvfs (Windows
// drives inside WSL), overlay, tmpfs and network filesystems are left out.
var linuxDiskTypes = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "f2fs": true,
	"zfs": true, "bcachefs": true, "jfs": true, "ntfs": true, "ntfs3": true, "fuseblk": true,
	"vfat": true, "exfat": true,
}

// Mount points that are part of the system's plumbing rather than a disk to watch.
var linuxSkippedMounts = []string{"/boot", "/efi", "/snap", "/var/snap", "/var/lib/docker", "/run", "/proc", "/sys", "/dev"}

var mountEscape = regexp.MustCompile(`\\[0-7]{3}`)

// linuxMounts reads /proc/self/mounts: one entry per local disk, the first
// mount point of each (btrfs subvolumes and bind mounts share their disk).
func linuxMounts(raw string) []mountEntry {
	seen := map[string]bool{}
	var entries []mountEntry
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !linuxDiskTypes[fields[2]] {
			continue
		}
		source, point := fields[0], unescapeMount(fields[1])
		key := source
		if fields[2] == "zfs" {
			key = "zfs:" + strings.SplitN(source, "/", 2)[0] // one pool
		} else if !strings.HasPrefix(source, "/dev/") || strings.HasPrefix(source, "/dev/loop") {
			continue
		}
		if seen[key] || skippedMount(point) {
			continue
		}
		seen[key] = true
		entries = append(entries, mountEntry{source: source, point: point, fstype: fields[2]})
	}
	return entries
}

func skippedMount(point string) bool {
	for _, prefix := range linuxSkippedMounts {
		if point == prefix || strings.HasPrefix(point, prefix+"/") {
			return true
		}
	}
	return false
}

// The kernel writes a space in a mount point as \040.
func unescapeMount(point string) string {
	return mountEscape.ReplaceAllStringFunc(point, func(code string) string {
		value, err := strconv.ParseUint(code[1:], 8, 8)
		if err != nil {
			return code
		}
		return string(rune(value))
	})
}

// A mounted filesystem as getfsstat reports it on a Mac.
type macMount struct {
	point, from, fstype  string
	flags                uint32
	totalMB, availableMB uint64
}

// The getfsstat flags this needs, which only macOS's unix package defines.
const (
	macReadOnly   = 0x00000001
	macLocal      = 0x00001000
	macDontBrowse = 0x00100000
)

var apfsContainer = regexp.MustCompile(`^/dev/(disk[0-9]+)`)

var macDiskTypes = map[string]bool{"apfs": true, "hfs": true, "exfat": true, "msdos": true, "ntfs": true}

// macDisks keeps "/" and the drives Finder shows under /Volumes. APFS volumes
// share their container's space, so each container is listed once.
func macDisks(mounts []macMount) []diskUsage {
	seen := map[string]bool{}
	var disks []diskUsage
	for _, mount := range mounts {
		if !macDiskTypes[mount.fstype] || mount.flags&macLocal == 0 {
			continue
		}
		system := mount.point == "/"
		if !system && (!strings.HasPrefix(mount.point, "/Volumes/") || mount.flags&(macReadOnly|macDontBrowse) != 0) {
			continue
		}
		key := mount.from
		if match := apfsContainer.FindStringSubmatch(mount.from); mount.fstype == "apfs" && match != nil {
			key = match[1]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		disks = append(disks, diskUsage{Name: mount.point, TotalMB: mount.totalMB, AvailableMB: mount.availableMB, System: system})
	}
	return disks
}
