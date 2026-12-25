package execution

import "golang.org/x/sys/windows"

func systemLongPath(path string) (string, bool) {
	from, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetLongPathName(from, &buffer[0], uint32(len(buffer)))
	if err != nil || length == 0 || int(length) > len(buffer) {
		return "", false
	}
	return windows.UTF16ToString(buffer[:length]), true
}
