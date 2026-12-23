package execution

import "golang.org/x/sys/windows"

var knownFolderIDs = map[string]*windows.KNOWNFOLDERID{
	"Desktop":   windows.FOLDERID_Desktop,
	"Documents": windows.FOLDERID_Documents,
	"Downloads": windows.FOLDERID_Downloads,
	"Pictures":  windows.FOLDERID_Pictures,
	"Music":     windows.FOLDERID_Music,
	"Videos":    windows.FOLDERID_Videos,
}

// knownFolder is where Windows keeps one of the home folders now, such as a
// Desktop OneDrive moved. It asks without creating the folder.
func knownFolder(name string) string {
	id := knownFolderIDs[name]
	if id == nil {
		return ""
	}
	path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return path
}
