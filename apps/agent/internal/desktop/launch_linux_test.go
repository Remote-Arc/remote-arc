package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStartQuickReturnsWhenALauncherHasStartedItsApp(t *testing.T) {
	// The shell exits at once and leaves sleep running, as gio launch leaves
	// the app it started: holding its output must not make it seem to run on.
	start := time.Now()
	if err := startQuick("sh", "-c", "sleep 2 &"); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waited %v for the app the launcher started", took)
	}
	if err := startQuick("sh", "-c", "exit 3"); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("a launcher that fails says so: %v", err)
	}
	if err := startQuick(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a program that is not there is an error")
	}
}

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func TestLinuxInstalledAppsAreTheMenus(t *testing.T) {
	home, system := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_DATA_DIRS", system)
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "zh_CN.UTF-8")
	apps := filepath.Join(system, "applications")
	writeFile(t, filepath.Join(apps, "org.gnome.Calculator.desktop"), "# a comment\n[Desktop Entry]\nType=Application\nName=Calculator\nName[zh_CN]=计算器\nExec=gnome-calculator %U\n[Desktop Action new]\nName=Other\n", 0o644)
	writeFile(t, filepath.Join(apps, "org.x.Flat.desktop"), "[Desktop Entry]\nType=Application\nName=Flat\nExec=/usr/bin/flatpak run org.x.Flat\n", 0o644)
	writeFile(t, filepath.Join(apps, "hidden.desktop"), "[Desktop Entry]\nType=Application\nName=Hidden\nExec=hidden\nNoDisplay=true\n", 0o644)
	writeFile(t, filepath.Join(apps, "link.desktop"), "[Desktop Entry]\nType=Link\nName=Docs\nURL=https://example.com\n", 0o644)
	// The person's own folder comes first: its file with the same ID wins.
	writeFile(t, filepath.Join(home, "applications", "org.x.Flat.desktop"), "[Desktop Entry]\nType=Application\nName=My Flat\nExec=env A=1 flat\n", 0o644)
	got, err := (&x11Platform{}).InstalledApps()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]App{}
	for _, app := range got {
		byName[app.Name] = app
	}
	if calc := byName["Calculator"]; !reflect.DeepEqual(calc.Aliases, []string{"计算器", "gnome-calculator"}) {
		t.Fatalf("its translation and its program: %+v", calc)
	}
	if flat := byName["My Flat"]; flat.ID != filepath.Join(home, "applications", "org.x.Flat.desktop") || len(flat.Aliases) != 0 {
		t.Fatalf("the person's own file, without env as a name: %+v", flat)
	}
	for _, name := range []string{"Flat", "Hidden", "Docs"} {
		if _, ok := byName[name]; ok {
			t.Fatalf("%s is not in the menu: %+v", name, got)
		}
	}
	if folders := linuxAppFolders(); folders[0] != filepath.Join(home, "applications") || folders[2] != apps {
		t.Fatalf("folders in the menu's order: %v", folders)
	}
	// Without XDG_DATA_DIRS the system's own folders are read.
	t.Setenv("XDG_DATA_DIRS", "")
	if folders := strings.Join(linuxAppFolders(), " "); !strings.Contains(folders, "/usr/share/applications") {
		t.Fatalf("default folders: %v", folders)
	}

	for values, want := range map[string][]string{
		"|C|en_US.UTF-8@euro": {"en_US", "en"},
		"POSIX|de":            {"de"},
		"|":                   nil,
	} {
		if got := desktopLanguages(strings.Split(values, "|")...); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: want %v, got %v", values, want, got)
		}
	}
	for line, want := range map[string][]string{
		`"/opt/My App/bin/app" --name="x y" %U 100%%`: {"/opt/My App/bin/app", "--name=x y", "100%"},
		`run\ me	-v %f`: {"run me", "-v"},
		``:              {},
	} {
		if got := execWords(line); !reflect.DeepEqual(got, want) {
			t.Fatalf("%q: want %q, got %q", line, want, got)
		}
	}
	if desktopEntry(filepath.Join(system, "missing.desktop")) != nil {
		t.Fatal("a missing file has no entry")
	}
}

func TestLinuxInstalledAppsSaysWhenThereAreNone(t *testing.T) {
	for _, folder := range []string{"/var/lib/flatpak/exports/share/applications", "/var/lib/snapd/desktop/applications"} {
		if files, _ := filepath.Glob(filepath.Join(folder, "*.desktop")); len(files) > 0 {
			t.Skip("this computer has Flatpak or Snap apps")
		}
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	if _, err := (&x11Platform{}).InstalledApps(); err == nil || !strings.Contains(err.Error(), "no apps found") {
		t.Fatalf("want no apps found, got %v", err)
	}
}

// fakeTools puts programs that log how they were run first on PATH. Each
// exits with the status its entry gives.
func fakeTools(t *testing.T, exits map[string]int) (string, func() string) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "ran.log")
	for name, status := range exits {
		writeFile(t, filepath.Join(dir, name), "#!/bin/sh\necho \"${0##*/} $*\" >> '"+log+"'\nexit "+string(rune('0'+status))+"\n", 0o755)
	}
	t.Setenv("PATH", dir)
	return dir, func() string {
		out, _ := os.ReadFile(log)
		return strings.TrimSpace(string(out))
	}
}

func TestLinuxLaunchesAsTheMenuDoes(t *testing.T) {
	p := &x11Platform{}
	app := App{Name: "Calculator", ID: "/usr/share/applications/org.gnome.Calculator.desktop"}

	// GLib's launcher, in a systemd scope of the person's own.
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	_, ran := fakeTools(t, map[string]int{"gio": 0, "systemd-run": 0})
	if err := p.Launch(app); err != nil || ran() != "systemd-run --user --scope --collect --quiet -- "+filepathJoinLookPath(t, "gio")+" launch "+app.ID {
		t.Fatalf("gio in a scope: %v %q", err, ran())
	}
	// Without systemd, as it is; when gio fails, gtk-launch with the file's ID.
	t.Setenv("XDG_RUNTIME_DIR", "")
	_, ran = fakeTools(t, map[string]int{"gio": 1, "gtk-launch": 0})
	if err := p.Launch(app); err != nil || ran() != "gio launch "+app.ID+"\ngtk-launch org.gnome.Calculator" {
		t.Fatalf("gtk-launch after gio: %v %q", err, ran())
	}
	// Without either, the file's own program, without a shell.
	dir, ran := fakeTools(t, map[string]int{"calc": 0})
	file := filepath.Join(t.TempDir(), "calc.desktop")
	writeFile(t, file, "[Desktop Entry]\nType=Application\nName=Calc\nExec="+filepath.Join(dir, "calc")+" --new %U\n", 0o644)
	if err := p.Launch(App{Name: "Calc", ID: file}); err != nil || ran() != "calc --new" {
		t.Fatalf("its own program: %v %q", err, ran())
	}
	if err := p.Launch(App{Name: "Gone", ID: filepath.Join(dir, "gone.desktop")}); err == nil {
		t.Fatal("a file with no program cannot start")
	}
	// A scope that cannot start still starts the program.
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	_, ran = fakeTools(t, map[string]int{"systemd-run": 1, "xdg-open": 0})
	if err := p.OpenURL("https://example.com/a"); err != nil || !strings.HasSuffix(ran(), "xdg-open https://example.com/a") {
		t.Fatalf("the address in the default browser: %v %q", err, ran())
	}
	fakeTools(t, map[string]int{})
	if err := p.OpenURL("https://example.com"); err == nil || !strings.Contains(err.Error(), "xdg-open") {
		t.Fatalf("without xdg-open: %v", err)
	}
}

func filepathJoinLookPath(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0], name)
}

func TestRunQuickReportsWhatFailed(t *testing.T) {
	if err := runQuick("sh", "-c", "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := runQuick("sh", "-c", "echo no such app; exit 2"); err == nil || !strings.Contains(err.Error(), "no such app") {
		t.Fatalf("its output says why: %v", err)
	}
}
