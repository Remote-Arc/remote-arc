package homefolders

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

var knownFolderIDs = map[string]*windows.KNOWNFOLDERID{
	"Desktop":   windows.FOLDERID_Desktop,
	"Documents": windows.FOLDERID_Documents,
	"Downloads": windows.FOLDERID_Downloads,
	"Pictures":  windows.FOLDERID_Pictures,
	"Music":     windows.FOLDERID_Music,
	"Videos":    windows.FOLDERID_Videos,
}

// systemFolder is where Windows keeps one of the home folders now, such as a
// Desktop OneDrive moved. It asks without creating the folder. Windows answers
// for the signed-in user, so a home folder set with REMOTEARC_HOME has no answer.
func systemFolder(name string) string {
	home, err := os.UserHomeDir()
	if err != nil || !strings.EqualFold(filepath.Clean(home), filepath.Clean(config.Home())) {
		return ""
	}
	path, err := windows.KnownFolderPath(knownFolderIDs[name], windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return path
}
