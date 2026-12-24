package policy

import (
	"path/filepath"
	"testing"
)

// The spellings expandFor rewrites on Windows each have one meaning there; the
// same text is left alone on macOS and Linux, where it can name a real folder.
func TestExpandForWindowsSpellings(t *testing.T) {
	home := `C:\Users\ada`
	env := map[string]string{
		"APPDATA":      `C:\Users\ada\AppData\Roaming`,
		"LOCALAPPDATA": `C:\Users\ada\AppData\Local`,
		"TEMP":         `relative\temp`,
		"TMP":          `R:\`,
		"PATH":         `C:\Windows`,
	}
	getenv := func(k string) string { return env[k] }
	present := map[string]bool{}
	exists := func(p string) bool { return present[p] }
	for _, tc := range []struct{ in, want string }{
		{`"C:\Users\ada\notes.txt"`, `C:\Users\ada\notes.txt`},
		{` "C:\Program Files\App" `, `C:\Program Files\App`},
		{`'C:\Users\ada\a.txt'`, `C:\Users\ada\a.txt`},
		{`'\\server\share\a.txt'`, `\\server\share\a.txt`},
		// ' is allowed in a Windows name, so only an absolute path loses it.
		{`'notes'`, `'notes'`},
		{`%APPDATA%\Code\User`, `C:\Users\ada\AppData\Roaming\Code\User`},
		{`%appdata%/Code`, `C:\Users\ada\AppData\Roaming/Code`},
		{`%LOCALAPPDATA%`, `C:\Users\ada\AppData\Local`},
		{`$env:LOCALAPPDATA\Temp`, `C:\Users\ada\AppData\Local\Temp`},
		{`$ENV:USERPROFILE\Desktop`, `C:\Users\ada\Desktop`},
		{`%USERPROFILE%\Desktop`, `C:\Users\ada\Desktop`},
		// Not a folder variable, not set, not absolute or not at the start.
		{`%PATH%\x`, `%PATH%\x`},
		{`%PROGRAMDATA%\x`, `%PROGRAMDATA%\x`},
		{`%TEMP%\x`, `%TEMP%\x`},
		// A drive root stays the root, with or without a path after it.
		{`%TMP%`, `R:\`},
		{`%TMP%\`, `R:\`},
		{`%TMP%\x`, `R:\x`},
		{`$env:TMP/x`, `R:/x`},
		{`C:\x\%APPDATA%`, `C:\x\%APPDATA%`},
		{`%APPDATA%x`, `%APPDATA%x`},
		{`/c/Users/ada/a.txt`, `C:\Users\ada\a.txt`},
		{`/d`, `D:\`},
		{`/mnt/c/Users/ada`, `C:\Users\ada`},
		{`/home/ada`, `/home/ada`},
		{`/cd/x`, `/cd/x`},
		{`"/c/Users/ada"`, `C:\Users\ada`},
	} {
		if got := expandFor(tc.in, home, "windows", getenv, exists); got != tc.want {
			t.Errorf("windows %q: got %q, want %q", tc.in, got, tc.want)
		}
	}
	// A \c or \mnt folder at the drive's root keeps the path as written.
	present["/c"], present["/mnt"] = true, true
	for _, in := range []string{`/c/Users/ada`, `/mnt/c/Users/ada`} {
		if got := expandFor(in, home, "windows", getenv, exists); got != in {
			t.Errorf("windows %q with the folder present: got %q", in, got)
		}
	}
}

func TestExpandForLeavesOtherPlatformsAlone(t *testing.T) {
	home := "/home/ada"
	getenv := func(string) string { return `C:\nowhere` }
	exists := func(string) bool { t.Fatal("exists asked off Windows"); return false }
	for _, goos := range []string{"linux", "darwin"} {
		for _, in := range []string{`"/home/ada/a"`, `'/home/ada/a'`, `%APPDATA%/x`, `$env:APPDATA/x`, `/c/Users`, `/mnt/c/Users`} {
			if got := expandFor(in, home, goos, getenv, exists); got != in {
				t.Errorf("%s %q: got %q", goos, in, got)
			}
		}
		for in, want := range map[string]string{
			"~":                      home,
			"~/a":                    filepath.Join(home, "a"),
			"$HOME/a":                home + "/a",
			"%USERPROFILE%/a":        home + "/a",
			"  /tmp/x  ":             "/tmp/x",
			"/srv/$HOMEWORK/$HOME/a": "/srv/$HOMEWORK/" + home + "/a",
		} {
			if got := expandFor(in, home, goos, getenv, exists); got != want {
				t.Errorf("%s %q: got %q, want %q", goos, in, got, want)
			}
		}
	}
}
