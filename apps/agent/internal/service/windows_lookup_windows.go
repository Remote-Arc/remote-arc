package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func nativeWindowsLookup() WindowsLookup {
	return WindowsLookup{StartupEntry: startupEntry, FindProcess: findProcess}
}

func startupEntry() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, _ := key.GetStringValue("Remote Arc Agent")
	return value
}

func findProcess(binary, role string) *int {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	name, longName := filepath.Base(binary), filepath.Base(longPath(binary))
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		// Only a process of the same file name can match, so no other is opened.
		// A name with "~" is a short one (REMOTE~1.EXE) and says too little.
		program := windows.UTF16ToString(entry.ExeFile[:])
		if !strings.EqualFold(program, name) && !strings.EqualFold(program, longName) && !strings.Contains(program, "~") {
			continue
		}
		args, err := windows.DecomposeCommandLine(commandLine(entry.ProcessID))
		if err == nil && len(args) > 1 && args[1] == role && sameProgram(args[0], binary) {
			pid := int(entry.ProcessID)
			return &pid
		}
	}
	return nil
}

// sameProgram reports whether two paths name one file, however each is written:
// in another case, or with short names (C:\PROGRA~1\...).
func sameProgram(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// longPath is path with its short names written out, or path itself when
// Windows cannot tell.
func longPath(path string) string {
	from, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return path
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetLongPathName(from, &buffer[0], uint32(len(buffer)))
	if err != nil || length == 0 || int(length) > len(buffer) {
		return path
	}
	return windows.UTF16ToString(buffer[:length])
}

// commandLine is how a process was started; "" when it has ended or belongs to
// someone this user may not ask about.
func commandLine(pid uint32) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	var size uint32
	// The first call only says how much room the answer needs.
	windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, nil, 0, &size)
	if size < uint32(unsafe.Sizeof(windows.NTUnicodeString{})) {
		return ""
	}
	// uint64 keeps the header aligned; its text follows it in the same room.
	buffer := make([]uint64, (size+7)/8)
	if windows.NtQueryInformationProcess(process, windows.ProcessCommandLineInformation, unsafe.Pointer(&buffer[0]), size, &size) != nil {
		return ""
	}
	text := (*windows.NTUnicodeString)(unsafe.Pointer(&buffer[0])).String()
	runtime.KeepAlive(buffer)
	return text
}
