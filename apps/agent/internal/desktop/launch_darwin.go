//go:build darwin

package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Opening and quitting apps on a Mac (launch.go). The installed apps are the
// .app bundles in the folders Launchpad shows, each with the name Finder
// gives it in the person's language (照片 for Photos), read in one script.
// open(1) starts them and opens web addresses in the default browser. Quit
// asks the app to quit, as Quit in its menu does.

const openTool = "/usr/bin/open"

func macAppFolders() []string {
	folders := []string{"/Applications", "/Applications/Utilities", "/System/Applications", "/System/Applications/Utilities"}
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders, filepath.Join(home, "Applications"))
	}
	return folders
}

func (p *macPlatform) InstalledApps() ([]App, error) {
	apps := []App{}
	seen := map[string]bool{}
	add := func(path string) {
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		if !seen[strings.ToLower(name)] {
			seen[strings.ToLower(name)] = true
			apps = append(apps, App{Name: name, ID: path})
		}
	}
	for _, folder := range macAppFolders() {
		entries, _ := os.ReadDir(folder)
		for _, e := range entries {
			path := filepath.Join(folder, e.Name())
			if strings.HasSuffix(e.Name(), ".app") {
				add(path)
			} else if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				// One folder down, as Microsoft Office and others install.
				inner, _ := os.ReadDir(path)
				for _, i := range inner {
					if strings.HasSuffix(i.Name(), ".app") {
						add(filepath.Join(path, i.Name()))
					}
				}
			}
		}
	}
	if len(apps) == 0 {
		return nil, fmt.Errorf("no apps found in %s", strings.Join(macAppFolders(), ", "))
	}
	for i, name := range macDisplayNames(apps) {
		if name != "" && name != apps[i].Name {
			apps[i].Aliases = []string{name}
		}
	}
	return apps, nil
}

// macDisplayNames are the names Finder shows for apps, in the person's
// language, or nil when they cannot be read.
func macDisplayNames(apps []App) []string {
	const script = `ObjC.import("Foundation"); function run(argv) { var fm = $.NSFileManager.defaultManager; return JSON.stringify(argv.map(function (p) { return ObjC.unwrap(fm.displayNameAtPath(p)).replace(/\.app$/, ""); })); }`
	args := []string{"-l", "JavaScript", "-e", script}
	for _, app := range apps {
		args = append(args, app.ID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, osascript, args...).Output()
	var names []string
	if err != nil || json.Unmarshal(out, &names) != nil || len(names) != len(apps) {
		return nil
	}
	return names
}

func (p *macPlatform) Launch(app App) error {
	return runQuick(openTool, "-a", app.ID)
}

func (p *macPlatform) OpenURL(address string) error {
	return runQuick(openTool, address)
}

// Quit asks each app the windows belong to to quit.
func (p *macPlatform) Quit(windows []Window) error {
	done := map[uint32]bool{}
	for _, w := range windows {
		if done[w.PID] || w.PID == 0 {
			continue
		}
		done[w.PID] = true
		script := `ObjC.import("AppKit"); var app = $.NSRunningApplication.runningApplicationWithProcessIdentifier(` + strconv.Itoa(int(w.PID)) + `); app && !app.isNil() ? app.terminate : false;`
		if err := runQuick(osascript, "-l", "JavaScript", "-e", script); err != nil {
			return err
		}
	}
	return nil
}
