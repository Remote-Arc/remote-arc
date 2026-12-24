package policy

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// expandFor is Expand with the platform named, so tests can check Windows
// spellings anywhere. exists reports whether a path is there; it is asked only
// about the top folder of a Unix-style path on Windows.
//
// Every spelling it rewrites has one meaning on that platform. Anything that
// could name two places is left as it is: the error a missing path gets says
// what to try instead (execution's path hints). Expand runs inside resolve, so
// the result is what the policy checks and what a tool opens.
func expandFor(value, home, goos string, getenv func(string) string, exists func(string) bool) string {
	s := strings.TrimSpace(value)
	windows := goos == "windows"
	if windows {
		s = unquoteWindows(s)
	}
	if s == "~" {
		return home
	}
	if strings.HasPrefix(s, "~/") || strings.HasPrefix(s, "~\\") {
		return filepath.Join(home, s[2:])
	}
	s = homeVariable.ReplaceAllStringFunc(s, func(string) string { return home })
	for {
		lower := strings.ToLower(s)
		i := strings.Index(lower, "%userprofile%")
		if i < 0 {
			break
		}
		s = s[:i] + home + s[i+13:]
	}
	if windows {
		s = windowsVariable(s, home, getenv)
		s = unixDrive(s, exists)
	}
	return s
}

var homeVariable = regexp.MustCompile(`\$HOME\b`)

// unquoteWindows drops quotes around the whole path. Windows never allows " in
// a name, so a double-quoted path has one meaning. ' is allowed, so single
// quotes go only from an absolute path: no name starts with ' and holds a
// drive's colon.
func unquoteWindows(s string) string {
	if len(s) < 2 {
		return s
	}
	first, last := s[0], s[len(s)-1]
	if first == '"' && last == '"' {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	if first == '\'' && last == '\'' {
		if inner := strings.TrimSpace(s[1 : len(s)-1]); windowsAbsolute(inner) {
			return inner
		}
	}
	return s
}

// windowsAbsolute reports a drive path (C:\ or C:/) or a UNC path.
func windowsAbsolute(s string) bool {
	return windowsDrive.MatchString(s) || strings.HasPrefix(s, `\\`)
}

var windowsDrive = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// windowsFolders are the variables a Windows path starts with. Only these are
// read, only at the start of the path, and only when they hold an absolute
// path: %NAME% and $env:NAME name nothing else there, since a name cannot hold
// a colon and a folder called %APPDATA% is not one anybody makes.
var windowsFolders = []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "PUBLIC", "TEMP", "TMP", "ONEDRIVE", "SYSTEMROOT", "WINDIR"}

// WindowsFolderVariables lists the variables Expand reads on Windows.
func WindowsFolderVariables() []string { return append([]string(nil), windowsFolders...) }

var windowsVariableStart = regexp.MustCompile(`(?i)^(?:%([A-Z0-9_()]+)%|\$env:([A-Z0-9_()]+))(?:[\\/]|$)`)

func windowsVariable(s, home string, getenv func(string) string) string {
	m := windowsVariableStart.FindStringSubmatchIndex(s)
	if m == nil {
		return s
	}
	var name string
	if m[2] >= 0 {
		name = s[m[2]:m[3]]
	} else {
		name = s[m[4]:m[5]]
	}
	name = strings.ToUpper(name)
	known := false
	for _, n := range windowsFolders {
		known = known || n == name
	}
	if !known {
		return s
	}
	value := strings.TrimSpace(getenv(name))
	if name == "USERPROFILE" {
		// The same home %USERPROFILE% means anywhere else in a path.
		value = home
	}
	if !windowsAbsolute(value) {
		return s
	}
	end := m[1]
	if end > 0 && (s[end-1] == '\\' || s[end-1] == '/') {
		end--
	}
	if end == len(s) {
		// Nothing follows: keep the value whole, so a drive root such as R:\
		// stays the root and does not become R:, the drive's current folder.
		return value
	}
	return strings.TrimRight(value, `\/`) + s[end:]
}

var unixDriveStart = regexp.MustCompile(`^/(?:mnt/)?([A-Za-z])(?:/|$)`)

// unixDrive reads Git Bash's /c/Users and WSL's /mnt/c/Users as C:\Users. On
// Windows they could also name \c or \mnt on the current drive, so a path is
// kept as written when that folder is there: what works today keeps working.
func unixDrive(s string, exists func(string) bool) string {
	m := unixDriveStart.FindStringSubmatchIndex(s)
	if m == nil {
		return s
	}
	top := "/" + strings.SplitN(s[1:], "/", 2)[0]
	if exists(top) {
		return s
	}
	rest := strings.TrimPrefix(s[m[1]:], "/")
	return strings.ToUpper(s[m[2]:m[3]]) + `:\` + strings.ReplaceAll(rest, "/", `\`)
}

// driveRootHas is how Expand asks whether a folder such as \c is at the
// current drive's root; tests change its answer between calls.
var driveRootHas = pathExists

func pathExists(path string) bool {
	_, e := os.Lstat(path)
	return e == nil
}
