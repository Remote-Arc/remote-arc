package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLinuxMountsKeepOneEntryPerLocalDisk(t *testing.T) {
	raw := `sysfs /sys sysfs rw 0 0
/dev/nvme0n1p2 / btrfs rw,subvol=/@ 0 0
/dev/nvme0n1p2 /home btrfs rw,subvol=/@home 0 0
/dev/nvme0n1p1 /boot/efi vfat rw 0 0
/dev/loop3 /snap/core/1 squashfs ro 0 0
tmpfs /run tmpfs rw 0 0
/dev/sdb1 /media/me/My\040Drive exfat rw 0 0
rpool/ROOT/ubuntu /srv zfs rw 0 0
rpool/data /srv/data zfs rw 0 0
C:\134 /mnt/c 9p rw 0 0
server:/export /mnt/nfs nfs4 rw 0 0
none /mnt/image ext4 rw 0 0
/dev/loop7 /mnt/disk-image ext4 rw 0 0
/dev/sdc1 /var/lib/docker/overlay ext4 rw 0 0
`
	got := linuxMounts(raw)
	want := []string{"/", "/media/me/My Drive", "/srv"}
	if len(got) != len(want) {
		t.Fatalf("mounts = %+v, want points %v", got, want)
	}
	for i, point := range want {
		if got[i].point != point {
			t.Fatalf("mount %d = %q, want %q", i, got[i].point, point)
		}
	}
	if got := unescapeMount(`/mnt/a\040b\777`); got != `/mnt/a b\777` {
		t.Fatalf("an escape past one byte stays as written: %q", got)
	}
}

func TestMacDisksListRootAndBrowsableVolumesOncePerContainer(t *testing.T) {
	mounts := []macMount{
		{point: "/", from: "/dev/disk3s1s1", fstype: "apfs", flags: macLocal | macReadOnly, totalMB: 494384, availableMB: 120000},
		{point: "/System/Volumes/Data", from: "/dev/disk3s5", fstype: "apfs", flags: macLocal | macDontBrowse, totalMB: 494384, availableMB: 120000},
		{point: "/System/Volumes/VM", from: "/dev/disk3s6", fstype: "apfs", flags: macLocal | macDontBrowse, totalMB: 494384, availableMB: 120000},
		{point: "/dev", from: "devfs", fstype: "devfs", flags: macLocal},
		{point: "/Volumes/Work", from: "/dev/disk5s2", fstype: "exfat", flags: macLocal, totalMB: 1907729, availableMB: 800000},
		{point: "/Volumes/Installer", from: "/dev/disk6s1", fstype: "hfs", flags: macLocal | macReadOnly, totalMB: 500, availableMB: 0},
		{point: "/Volumes/Share", from: "//me@nas/share", fstype: "smbfs", totalMB: 9000000, availableMB: 1},
		{point: "/Volumes/Photos", from: "/dev/disk7s1", fstype: "apfs", flags: macLocal, totalMB: 953000, availableMB: 400000},
		{point: "/Volumes/Backup", from: "/dev/disk7s2", fstype: "apfs", flags: macLocal, totalMB: 953000, availableMB: 400000},
	}
	got := macDisks(mounts)
	if len(got) != 3 || got[0].Name != "/" || !got[0].System || got[1].Name != "/Volumes/Work" || got[1].System || got[2].Name != "/Volumes/Photos" {
		t.Fatalf("mac disks = %+v", got)
	}
}

func TestDiskValuesPutTheSystemDiskFirstAndStayBounded(t *testing.T) {
	disks := []diskUsage{{Name: "D:", TotalMB: 100, AvailableMB: 50}, {Name: "C:", TotalMB: 200, AvailableMB: 20, System: true}, {Name: "E:", TotalMB: 0}, {Name: "F:", TotalMB: 10, AvailableMB: 11}}
	for i := 0; i < 10; i++ {
		disks = append(disks, diskUsage{Name: "Z" + string(rune('a'+i)), TotalMB: 10, AvailableMB: 1})
	}
	values := diskValues(disks)
	if len(values) != maxDisks || values[0]["name"] != "C:" || values[0]["system"] != true || values[1]["name"] != "D:" {
		t.Fatalf("disk values = %v", values)
	}
	if _, marked := values[1]["system"]; marked {
		t.Fatal("only the system disk is marked")
	}
	if diskValues(nil) != nil {
		t.Fatal("no disks is no list")
	}
}

func TestThisComputersDisksAreReported(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("checked on Linux CI")
	}
	values := diskValues(listDisks())
	if len(values) == 0 {
		t.Fatal("Linux has at least its root filesystem")
	}
	for _, disk := range values {
		total, available := disk["totalMB"].(uint64), disk["availableMB"].(uint64)
		if total == 0 || available > total {
			t.Fatalf("invalid disk %v", disk)
		}
	}
}

func TestBatteryReadings(t *testing.T) {
	laptop := map[string]map[string]string{
		"AC":                {"type": "Mains", "online": "0"},
		"BAT0":              {"type": "Battery", "capacity": "42", "status": "Discharging", "scope": "System"},
		"hidpp_battery_0":   {"type": "Battery", "capacity": "5", "status": "Discharging", "scope": "Device"},
		"ucsi-source-psy-1": {"type": "USB", "online": "0"},
	}
	if got := parseLinuxBattery(laptop); got == nil || got.Percent != 42 || got.PluggedIn {
		t.Fatalf("on battery = %+v", got)
	}
	laptop["AC"]["online"] = "1"
	if got := parseLinuxBattery(laptop); got == nil || !got.PluggedIn {
		t.Fatalf("on mains = %+v", got)
	}
	desktop := map[string]map[string]string{"hidpp_battery_0": {"type": "Battery", "capacity": "80", "scope": "Device"}}
	if parseLinuxBattery(desktop) != nil {
		t.Fatal("a mouse battery is not the computer's")
	}
	for _, capacity := range []string{"", "unknown", "-1", "140"} {
		if got := parseLinuxBattery(map[string]map[string]string{"BAT0": {"type": "Battery", "capacity": capacity}}); got != nil {
			t.Fatalf("capacity %q = %+v", capacity, got)
		}
	}

	charging := "Now drawing from 'AC Power'\n -InternalBattery-0 (id=4653155)\t87%; charging; 0:40 remaining present: true\n"
	if got := parseDarwinBattery(charging); got == nil || got.Percent != 87 || !got.PluggedIn {
		t.Fatalf("mac charging = %+v", got)
	}
	draining := "Now drawing from 'Battery Power'\n -InternalBattery-0 (id=4653155)\t9%; discharging; 0:31 remaining present: true\n"
	if got := parseDarwinBattery(draining); got == nil || got.Percent != 9 || got.PluggedIn {
		t.Fatalf("mac on battery = %+v", got)
	}
	if parseDarwinBattery("Now drawing from 'AC Power'\n") != nil {
		t.Fatal("a Mac mini has no battery")
	}
	if parseDarwinBattery(" -InternalBattery-0 (id=4653155)\t140%; charged; present: true\n") != nil {
		t.Fatal("a reading over 100% is not believed")
	}

	if got := windowsBattery(0, 2, 15); got == nil || got.Percent != 15 || got.PluggedIn {
		t.Fatalf("windows on battery = %+v", got)
	}
	if got := windowsBattery(1, 8, 60); got == nil || !got.PluggedIn {
		t.Fatalf("windows charging = %+v", got)
	}
	if windowsBattery(1, 128, 255) != nil || windowsBattery(255, 255, 255) != nil {
		t.Fatal("no battery, or unknown, is none")
	}
	if (*batteryState)(nil).value() != nil {
		t.Fatal("no battery has no value")
	}
	if got := (&batteryState{Percent: 50, PluggedIn: true}).value(); got["percent"] != 50 || got["pluggedIn"] != true {
		t.Fatalf("battery value = %v", got)
	}
}

func TestLinuxPowerSuppliesAreReadFromSysfs(t *testing.T) {
	dir := t.TempDir()
	write := func(supply, name, value string) {
		if err := os.MkdirAll(filepath.Join(dir, supply), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, supply, name), []byte(value+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("BAT1", "type", "Battery")
	write("BAT1", "capacity", "73")
	write("BAT1", "status", "Charging")
	got := parseLinuxBattery(linuxPowerSupplies(dir))
	if got == nil || got.Percent != 73 || !got.PluggedIn {
		t.Fatalf("sysfs battery = %+v", got)
	}
	if linuxPowerSupplies(filepath.Join(dir, "missing")) != nil {
		t.Fatal("no power_supply directory is no supplies")
	}
}

func TestSystemFactParsers(t *testing.T) {
	if got := parseOSRelease("NAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n"); got != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("os-release = %q", got)
	}
	if got := parseOSRelease("NAME=Alpine\nVERSION_ID=3.20.3\n"); got != "Alpine 3.20.3" {
		t.Fatalf("os-release without PRETTY_NAME = %q", got)
	}
	cpu := "processor\t: 0\nmodel name\t: Intel(R) Core(TM)  i7-10750H CPU @ 2.60GHz\nprocessor\t: 1\nmodel name\t: Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz\n"
	if got := parseCPUInfo(cpu); got != "Intel Core i7-10750H CPU @ 2.60GHz" {
		t.Fatalf("cpuinfo = %q", got)
	}
	if got := parseCPUInfo("processor\t: 0\nBogoMIPS\t: 108.00\nModel\t\t: Raspberry Pi 5 Model B Rev 1.0\n"); got != "Raspberry Pi 5 Model B Rev 1.0" {
		t.Fatalf("Raspberry Pi cpuinfo = %q", got)
	}
	if got := parseLinuxBootTime("cpu 1 2 3\nbtime 1764800000\nprocesses 9\n"); !got.Equal(time.Unix(1764800000, 0)) {
		t.Fatalf("btime = %v", got)
	}
	if got := parseDarwinBootTime("{ sec = 1764800000, usec = 512 } Thu Dec  4 10:13:20 2026\n"); !got.Equal(time.Unix(1764800000, 0)) {
		t.Fatalf("kern.boottime = %v", got)
	}
	if parseCPUInfo("processor\t: 0\nBogoMIPS\t: 108.00\n") != "" {
		t.Fatal("cpuinfo without a model names no processor")
	}
	if !parseDarwinBootTime("garbage").IsZero() || !parseDarwinBootTime("{ sec = 0, usec = 0 }").IsZero() || !parseLinuxBootTime("").IsZero() {
		t.Fatal("unreadable boot times are unknown")
	}
	if got := windowsOSName("Windows 10 Pro", "23H2", "22631"); got != "Windows 11 Pro 23H2" {
		t.Fatalf("Windows 11 = %q", got)
	}
	if got := windowsOSName("Microsoft Windows 10 Home", "22H2", "19045"); got != "Windows 10 Home 22H2" {
		t.Fatalf("Windows 10 = %q", got)
	}
	long := tidyName(strings.Repeat("Xeon ", 40))
	if len(long) > 100 {
		t.Fatalf("names are bounded: %d", len(long))
	}
}

func TestSystemFactsDescribeThisComputer(t *testing.T) {
	facts := machineFacts{OS: "Ubuntu 24.04.1 LTS", CPU: "AMD Ryzen 9 7950X", Cores: 32, Booted: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}.value()
	if facts["os"] != "Ubuntu 24.04.1 LTS" || facts["cpuCores"] != 32 || facts["bootedAt"] != "2026-12-01T08:00:00Z" {
		t.Fatalf("facts = %v", facts)
	}
	if (machineFacts{}).value() != nil {
		t.Fatal("nothing known is no facts")
	}
	if runtime.GOOS != "linux" {
		t.Skip("read on Linux CI")
	}
	read := readMachineFacts(context.Background())
	if read.Booted.IsZero() || read.Booted.After(time.Now()) {
		t.Fatalf("boot time = %v", read.Booted)
	}
	if live := systemFacts(); live["cpuCores"] != runtime.NumCPU() {
		t.Fatalf("system facts = %v", live)
	}
}
