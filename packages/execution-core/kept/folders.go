package kept

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// Folders a tool fills by itself, wherever they are.
var rebuiltFolders = words(`node_modules bower_components __pycache__ .venv .tox .nox .pytest_cache .mypy_cache .ruff_cache
	.next .nuxt .svelte-kit .turbo .parcel-cache .gradle .terraform .dart_tool .expo deriveddata`)

// Folders with everyday names: only what lies beside them says whether they
// are a build's output or somebody's own folder.
var rebuiltBeside = map[string][]string{
	"dist": projectFiles, "build": projectFiles, "out": projectFiles, "coverage": projectFiles,
	"target": {"Cargo.toml", "pom.xml"},
	"bin":    dotnetProjects, "obj": dotnetProjects,
	"vendor": {"composer.json"},
	"pods":   {"Podfile"},
}

var dotnetProjects = []string{"*.csproj", "*.fsproj", "*.vbproj"}
var projectFiles = append([]string{"package.json", "pyproject.toml", "setup.py", "Cargo.toml", "go.mod", "pom.xml", "build.gradle", "build.gradle.kts", "CMakeLists.txt", "composer.json", "pubspec.yaml", "Makefile"}, dotnetProjects...)

func words(list string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields(list) {
		out[word] = true
	}
	return out
}

// rebuildable says whether a folder holds only what can be installed or built
// again.
func rebuildable(dir string) bool {
	name := strings.ToLower(filepath.Base(dir))
	if rebuiltFolders[name] {
		return true
	}
	if name == "venv" || name == "env" {
		_, err := os.Lstat(filepath.Join(dir, "pyvenv.cfg"))
		return err == nil
	}
	for _, beside := range rebuiltBeside[name] {
		if strings.Contains(beside, "*") {
			if found, _ := filepath.Glob(filepath.Join(globEscape(filepath.Dir(dir)), beside)); len(found) > 0 {
				return true
			}
		} else if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), beside)); err == nil {
			return true
		}
	}
	return false
}

// globEscape keeps a folder whose name has a bracket or a star from being read
// as a pattern. Windows has no escape character, and forbids * and ? in names.
func globEscape(dir string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(dir, "[", "[[]")
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "*", `\*`, "?", `\?`).Replace(dir)
}

// surroundings answers, for one command, what the folders above a target say.
type surroundings struct {
	whole     []string
	temporary []string
	own       string
}

func lookAround(rules Rules) surroundings {
	s := surroundings{own: actual(config.Dir())}
	for _, folder := range rules.Folders {
		for _, at := range wholeFolder(folder) {
			s.whole = append(s.whole, actual(at))
		}
	}
	home := config.Home()
	caches := []string{os.TempDir(), filepath.Join(home, ".cache"), filepath.Join(home, ".npm")}
	switch runtime.GOOS {
	case "darwin":
		caches = append(caches, "/tmp", "/var/tmp", filepath.Join(home, "Library", "Caches"), filepath.Join(home, "Library", "Logs"))
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			caches = append(caches, filepath.Join(local, "Temp"))
		}
	default:
		caches = append(caches, "/tmp", "/var/tmp")
	}
	for _, dir := range caches {
		// A home inside such a folder, as in a container, is still a home.
		if dir = actual(dir); !within(actual(home), dir) {
			s.temporary = append(s.temporary, dir)
		}
	}
	return s
}

// wholeFolder is where a folder of Rules.Folders is. ~/Desktop, ~/Documents and
// ~/Pictures can also lie in OneDrive or have a name in the user's language.
func wholeFolder(folder string) []string {
	rest, inHome := strings.CutPrefix(filepath.ToSlash(folder), "~/")
	if !inHome {
		return []string{folder}
	}
	at := []string{filepath.Join(config.Home(), filepath.FromSlash(rest))}
	switch rest {
	case "Desktop", "Documents", "Pictures":
	default:
		return at
	}
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		if drive := os.Getenv(name); drive != "" {
			at = append(at, filepath.Join(drive, rest))
		}
	}
	if own := xdgFolder(rest); own != "" {
		at = append(at, own)
	}
	return at
}

// xdgFolder reads where a Linux desktop keeps the folder, such as ~/Bilder.
func xdgFolder(name string) string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(config.Home(), ".config")
	}
	list, err := os.ReadFile(filepath.Join(base, "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	key := "XDG_" + strings.ToUpper(name) + "_DIR="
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
			return value
		}
	}
	return ""
}

// actual is the path without links in the folders above it. The last part is
// left alone: deleting a link deletes the link and not what it leads to.
func actual(path string) string {
	path = filepath.Clean(path)
	if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(parent, filepath.Base(path))
	}
	return path
}

func within(path string, folders ...string) bool {
	if runtime.GOOS != "linux" {
		path = strings.ToLower(path)
	}
	for _, folder := range folders {
		if runtime.GOOS != "linux" {
			folder = strings.ToLower(folder)
		}
		rest, inside := strings.CutPrefix(path, strings.TrimSuffix(folder, string(filepath.Separator)))
		if inside && (rest == "" || rest[0] == filepath.Separator) {
			return true
		}
	}
	return false
}

// above is what the folders a target lies in say about it, and whether one of
// them can be built again.
func (s surroundings) above(target string) (in place, rebuilt bool) {
	in = place{whole: within(target, s.whole...), temporary: within(target, s.temporary...)}
	for dir := filepath.Dir(target); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if strings.EqualFold(filepath.Base(dir), ".git") {
			in.git = true
		}
		if rebuildable(dir) {
			return in, true
		}
	}
	return in, false
}
