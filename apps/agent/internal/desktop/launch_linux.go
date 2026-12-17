//go:build linux

package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jezek/xgb/xproto"
)

// Opening and quitting apps on Linux (launch.go). The installed apps are the
// ones the desktop's menu shows: the .desktop files in the XDG application
// folders, Flatpak's and Snap's included, with their names in the person's
// language and the program they run. GLib starts them as the menu does; a
// started app goes in a systemd scope of its own where there is one, so
// restarting the Agent does not close it. Quit asks the window manager to
// close each window, as its close button does.

func linuxAppFolders() []string {
	home, _ := os.UserHomeDir()
	dataHome := os.Getenv("XDG_DATA_HOME")
	if dataHome == "" && home != "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	folders := []string{}
	if dataHome != "" {
		folders = append(folders, filepath.Join(dataHome, "applications"), filepath.Join(dataHome, "flatpak", "exports", "share", "applications"))
	}
	for _, dir := range filepath.SplitList(dataDirs) {
		if dir != "" {
			folders = append(folders, filepath.Join(dir, "applications"))
		}
	}
	return append(folders, "/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications")
}

func (p *x11Platform) InstalledApps() ([]App, error) {
	langs := desktopLanguages(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	apps, seen := []App{}, map[string]bool{}
	for _, folder := range linuxAppFolders() {
		files, _ := filepath.Glob(filepath.Join(folder, "*.desktop"))
		for _, file := range files {
			// The first folder holding an ID wins, as in the menu.
			id := filepath.Base(file)
			if seen[id] {
				continue
			}
			seen[id] = true
			if app, ok := readDesktopFile(file, langs); ok {
				apps = append(apps, app)
			}
		}
	}
	if len(apps) == 0 {
		return nil, fmt.Errorf("no apps found in %s", strings.Join(linuxAppFolders(), ", "))
	}
	return apps, nil
}

// desktopLanguages are the locale keys a .desktop file may translate Name
// into for this person, most exact first: zh_CN, then zh.
func desktopLanguages(values ...string) []string {
	for _, v := range values {
		v = strings.SplitN(strings.SplitN(v, ".", 2)[0], "@", 2)[0]
		if v == "" || v == "C" || v == "POSIX" {
			continue
		}
		if lang := strings.SplitN(v, "_", 2)[0]; lang != v {
			return []string{v, lang}
		}
		return []string{v}
	}
	return nil
}

// desktopEntry is the [Desktop Entry] group of a .desktop file, or nil.
func desktopEntry(path string) map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	keys, inEntry := map[string]string{}, false
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if strings.HasPrefix(line, "[") {
			if inEntry {
				break
			}
			inEntry = line == "[Desktop Entry]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); inEntry && ok && !strings.HasPrefix(line, "#") {
			keys[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return keys
}

// readDesktopFile reads an app a menu would show from a .desktop file.
func readDesktopFile(path string, langs []string) (App, bool) {
	keys := desktopEntry(path)
	if keys["Type"] != "Application" || keys["Name"] == "" || keys["Exec"] == "" || keys["NoDisplay"] == "true" || keys["Hidden"] == "true" {
		return App{}, false
	}
	app, have := App{Name: keys["Name"], ID: path}, map[string]bool{appKey(keys["Name"]): true}
	alias := func(name string) {
		if name != "" && !have[appKey(name)] {
			have[appKey(name)] = true
			app.Aliases = append(app.Aliases, name)
		}
	}
	for _, lang := range langs {
		alias(keys["Name["+lang+"]"])
	}
	if words := execWords(keys["Exec"]); len(words) > 0 && !strings.HasSuffix(words[0], "flatpak") && !strings.HasSuffix(words[0], "env") {
		alias(filepath.Base(words[0])) // the program, which names its windows' process
	}
	return app, true
}

// execWords splits a .desktop Exec line into the program and its arguments,
// without the field codes the menu would fill in (%f, %U and the rest).
func execWords(line string) []string {
	words, word, quoted, escaped, has := []string{}, strings.Builder{}, false, false, false
	flush := func() {
		if has {
			w := word.String()
			if !(len(w) == 2 && w[0] == '%' && strings.ContainsRune("fFuUdDnNickvm", rune(w[1]))) {
				words = append(words, strings.ReplaceAll(w, "%%", "%"))
			}
		}
		word.Reset()
		has = false
	}
	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped, has = true, true
		case r == '"':
			quoted, has = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			flush()
		default:
			word.WriteRune(r)
			has = true
		}
	}
	flush()
	return words
}

func (p *x11Platform) Launch(app App) error {
	if gio, err := exec.LookPath("gio"); err == nil {
		if err := startInScope(gio, "launch", app.ID); err == nil {
			return nil
		}
	}
	if gtk, err := exec.LookPath("gtk-launch"); err == nil {
		if err := startInScope(gtk, strings.TrimSuffix(filepath.Base(app.ID), ".desktop")); err == nil {
			return nil
		}
	}
	words := execWords(desktopEntry(app.ID)["Exec"])
	if len(words) == 0 {
		return errors.New("its .desktop file has no program to run")
	}
	return startInScope(words[0], words[1:]...)
}

func (p *x11Platform) OpenURL(address string) error {
	open, err := exec.LookPath("xdg-open")
	if err != nil {
		return errors.New("xdg-open is not installed")
	}
	return startInScope(open, address)
}

// startInScope starts a program the person will use, in a systemd scope of
// its own when the session has systemd, and returns once it has started:
// an error when it fails within three seconds, else nil.
func startInScope(name string, args ...string) error {
	if run, err := exec.LookPath("systemd-run"); err == nil && os.Getenv("XDG_RUNTIME_DIR") != "" {
		if startQuick(run, append([]string{"--user", "--scope", "--collect", "--quiet", "--", name}, args...)...) == nil {
			return nil
		}
	}
	return startQuick(name, args...)
}

// startQuick starts a program and waits up to three seconds for it to fail.
// One still running then is left running; it is reaped when it ends. Its
// output goes nowhere: a pipe would be passed on to the app a launcher
// starts, so the launcher would seem to run as long as the app.
func startQuick(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		if err != nil {
			return fmt.Errorf("%s: %v", filepath.Base(name), err)
		}
		return nil
	case <-time.After(3 * time.Second):
		return nil
	}
}

// Quit asks the window manager to close each window.
func (p *x11Platform) Quit(windows []Window) error {
	for _, w := range windows {
		event := xproto.ClientMessageEvent{
			Format: 32,
			Window: xproto.Window(w.Handle),
			Type:   p.atom("_NET_CLOSE_WINDOW"),
			Data:   xproto.ClientMessageDataUnionData32New([]uint32{0, 2, 0, 0, 0}), // now, from a pager acting for the user
		}
		mask := uint32(xproto.EventMaskSubstructureRedirect | xproto.EventMaskSubstructureNotify)
		if err := xproto.SendEventChecked(p.conn, false, p.root, mask, string(event.Bytes())).Check(); err != nil {
			return err
		}
	}
	return nil
}
