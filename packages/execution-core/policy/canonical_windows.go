package policy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var compareStringOrdinal = windows.NewLazySystemDLL("kernel32.dll").NewProc("CompareStringOrdinal")

// spelled returns the path to open: real, if Windows takes it and checked, its
// lower case, for one name. Go's lower case also joins a few characters that
// Windows tells apart, such as the Kelvin sign and "k". There the checked path
// is opened, so a look-alike name cannot lead out of a trusted folder.
func spelled(real, checked string) string {
	a, err := windows.UTF16FromString(real)
	if err != nil {
		return checked
	}
	b, err := windows.UTF16FromString(checked)
	if err != nil {
		return checked
	}
	const ignoreCase, equal = 1, 2
	result, _, _ := compareStringOrdinal.Call(uintptr(unsafe.Pointer(&a[0])), uintptr(len(a)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), ignoreCase)
	if result != equal {
		return checked
	}
	return real
}

// Resolve each existing path from a fresh handle. EvalSymlinks walks and case-
// normalizes every ancestor on Windows, multiplying syscalls for each policy
// root. The handle follows junctions/symlinks; no resolved path is cached.
func canonicalExisting(path string) (string, error) {
	// Keep device namespaces and alternate-stream semantics on the old path.
	if strings.HasPrefix(path, `\\.\`) || strings.Contains(path[len(filepath.VolumeName(path)):], ":") {
		return filepath.EvalSymlinks(path)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return "", &os.PathError{Op: "canonical", Path: path, Err: err}
		}
		return filepath.EvalSymlinks(path)
	}
	defer windows.CloseHandle(h)
	buffer := make([]uint16, 512)
	for {
		// FILE_NAME_NORMALIZED | VOLUME_NAME_DOS are both zero. Unsupported
		// providers/permissions fall back to the existing resolver.
		n, err := windows.GetFinalPathNameByHandle(h, &buffer[0], uint32(len(buffer)), 0)
		if err != nil || n == 0 || n > 32768 {
			break
		}
		if n >= uint32(len(buffer)) {
			buffer = make([]uint16, n+1)
			continue
		}
		resolved := windows.UTF16ToString(buffer[:n])
		if strings.HasPrefix(resolved, `\\?\UNC\`) {
			return `\\` + resolved[len(`\\?\UNC\`):], nil
		}
		if strings.HasPrefix(resolved, `\\?\`) {
			resolved = resolved[len(`\\?\`):]
			if len(filepath.VolumeName(resolved)) == 2 && filepath.IsAbs(resolved) {
				return resolved, nil
			}
		}
		break
	}
	return filepath.EvalSymlinks(path)
}
