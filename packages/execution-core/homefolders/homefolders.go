// Package homefolders says where this computer keeps the folders of the user's
// home. OneDrive or the user may have moved them, and a Linux desktop names
// them in the user's language, so ~/Desktop is only the usual place.
package homefolders

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// Names are the folders the computer can be asked about.
var Names = []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos"}

// system asks the operating system; tests stand in for another computer.
var system = systemFolder

// At is where the computer keeps the folder now, which may be its usual place.
// It is "" when the computer does not say: treat that as not moved.
func At(name string) string {
	if !slices.Contains(Names, name) {
		return ""
	}
	at := system(name)
	// A Linux desktop without such a folder names the home folder itself.
	if at == "" || filepath.Clean(at) == filepath.Clean(config.Home()) {
		return ""
	}
	return filepath.Clean(at)
}

// Places are all the folders that may be this one, its usual place first. Some
// may not exist. It is nil for a folder that is not one of Names.
func Places(name string) []string {
	if !slices.Contains(Names, name) {
		return nil
	}
	at := []string{filepath.Join(config.Home(), name)}
	for _, variable := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if drive := os.Getenv(variable); drive != "" {
			at = append(at, filepath.Join(drive, name))
		}
	}
	places := []string{}
	for _, place := range append(at, userDir(name), At(name)) {
		if place != "" && !slices.Contains(places, place) {
			places = append(places, place)
		}
	}
	return places
}

// userDirKeys are the names in user-dirs.dirs, where Downloads is singular.
var userDirKeys = map[string]string{
	"Desktop": "DESKTOP", "Documents": "DOCUMENTS", "Downloads": "DOWNLOAD",
	"Pictures": "PICTURES", "Music": "MUSIC", "Videos": "VIDEOS",
}

// userDir reads where a Linux desktop keeps the folder, such as ~/Bilder, from
// the file xdg-user-dirs writes. "$HOME/" there means that there is none.
func userDir(name string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(config.Home(), ".config")
	}
	list, err := os.ReadFile(filepath.Join(base, "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	key := "XDG_" + userDirKeys[name] + "_DIR="
	for _, line := range strings.Split(string(list), "\n") {
		value, ok := strings.CutPrefix(strings.TrimSpace(line), key)
		if !ok {
			continue
		}
		value = strings.Trim(value, `"`)
		if rest, ok := strings.CutPrefix(value, "$HOME/"); ok && rest != "" {
			return filepath.Join(config.Home(), rest)
		}
		if filepath.IsAbs(value) {
			return filepath.Clean(value)
		}
	}
	return ""
}
