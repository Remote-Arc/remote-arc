package agent

import (
	"context"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getSystemTimes       = kernel32.NewProc("GetSystemTimes")
	globalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
)

// MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// windowsCapacity asks Windows itself; it used to start a PowerShell.
func windowsCapacity(ctx context.Context) (float64, uint64, uint64, bool) {
	memory := memoryStatusEx{}
	memory.Length = uint32(unsafe.Sizeof(memory))
	if ctx.Err() != nil || globalMemoryStatusEx.Find() != nil {
		return -1, 0, 0, false
	}
	if ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memory))); ok == 0 {
		return -1, 0, 0, false
	}
	idle, total, ok := windowsCPUTimes()
	if !ok {
		return -1, memory.TotalPhys, memory.AvailPhys, true
	}
	select {
	case <-ctx.Done():
		return -1, memory.TotalPhys, memory.AvailPhys, true
	case <-time.After(150 * time.Millisecond):
	}
	idleAfter, totalAfter, ok := windowsCPUTimes()
	if !ok || totalAfter <= total || idleAfter < idle {
		return -1, memory.TotalPhys, memory.AvailPhys, true
	}
	return 100 * (1 - float64(idleAfter-idle)/float64(totalAfter-total)), memory.TotalPhys, memory.AvailPhys, true
}

// windowsCPUTimes is the idle and the whole time of all processors since start,
// in 100 ns. Windows counts idle time as kernel time too.
func windowsCPUTimes() (idle, total uint64, ok bool) {
	if getSystemTimes.Find() != nil {
		return 0, 0, false
	}
	var idleTime, kernelTime, userTime windows.Filetime
	if done, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idleTime)), uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&userTime))); done == 0 {
		return 0, 0, false
	}
	ticks := func(t windows.Filetime) uint64 { return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime) }
	return ticks(idleTime), ticks(kernelTime) + ticks(userTime), true
}
