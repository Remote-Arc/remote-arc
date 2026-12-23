package execution

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What the guard finds, written as path, pattern after a |, and ? where only the
// place is known.
func written(found []deletion, home string) []string {
	out := []string{}
	for _, one := range found {
		text := strings.TrimPrefix(strings.ReplaceAll(strings.TrimPrefix(one.path, home), `\`, "/"), "/")
		if one.pattern != "" {
			text += "|" + one.pattern
		}
		if one.some {
			text += "?"
		}
		out = append(out, text)
	}
	return out
}

func TestTheGuardSaysWhatACommandDeletes(t *testing.T) {
	there := func(string) bool { return true }
	posix := DeleteGuardContext{Platform: "linux", Cwd: "/home/ann", Home: "/home/ann", Env: map[string]string{"HOME": "/home/ann"}, FolderExists: there}
	win := DeleteGuardContext{Platform: "win32", Cwd: `C:\Users\ann`, Home: `C:\Users\ann`, Env: map[string]string{"USERPROFILE": `C:\Users\ann`}, FolderExists: there}
	for _, c := range []struct {
		ctx     DeleteGuardContext
		command string
		want    []string
	}{
		{posix, "rm -rf w/site", []string{"w/site"}},
		{posix, "rm 'w/a b.txt' && rm -f w/c", []string{"w/a b.txt", "w/c"}},
		{posix, "cd w && rm *.log old/*/x.txt", []string{"w|*.log", "w/old|*/x.txt"}},
		{posix, "rm -rf w/{a,b}/c; rm w/a/c", []string{"w/a/c", "w/b/c"}},
		{posix, "cd w; for f in a b; do rm $f; done", []string{"w/a", "w/b"}},
		{posix, "bash -c 'rm w/q'; sudo rm w/z", []string{"w/q", "w/z"}},
		{posix, `python3 -c "import os; os.remove('w/x.txt')"`, []string{"w/x.txt"}},
		{posix, "cd w && git clean -fdx; rm n", []string{"w?", "w/n"}},
		{posix, "find w -name '*.log' -delete", []string{"w?"}},
		{posix, "cd w && ls *.tmp | xargs rm; rm n", []string{"w|*.tmp?", "w/n"}},
		{posix, "rsync -a --delete src/ w/dst/", []string{"w/dst?"}},
		{posix, "rm w/a; rm $UNKNOWN; rm w/b", []string{"w/a"}},
		{posix, "shred -u w/key; rm w/y", []string{"w/y"}},
		{posix, `find w/logs -delete; python3 -c "import os; os.remove('w/x.txt')"`, []string{"w/logs?", "w/x.txt"}},
		{posix, `find w -exec shred -u {} \;`, nil},
		{posix, "mv w/a w/b; cat w/c > w/d; ls w", nil},
		{win, `cd w && del /s /q *.log & del a.txt`, []string{"w?", "w/a.txt"}},
		{win, `rd /s /q w\dist`, []string{"w/dist"}},
		{win, `del C:\Users\ann\w\*.*`, []string{"w|*.*"}},
		{win, `forfiles /p w\logs /c "cmd /c del @path"`, []string{"w/logs?"}},
		{win, `robocopy a w\b /mir`, []string{"w/b?"}},
		{win, `powershell -Command "Remove-Item -Recurse -Force w\dist"`, []string{"w/dist"}},
		{win, `powershell -Command "Remove-Item .\w\* -Force"`, []string{"w|*"}},
		{win, `powershell -Command "Remove-Item .\w\* -Include *.log"`, []string{"w|*?"}},
		{win, `powershell -Command "Get-ChildItem w -Recurse -Filter *.log | Remove-Item"`, []string{"w?"}},
	} {
		if got := written(deletesOf(c.command, c.ctx), c.ctx.Home); !slices.Equal(got, c.want) {
			t.Errorf("%s\n got %q\nwant %q", c.command, got, c.want)
		}
	}
}

func TestAWildcardForVeryManyFilesIsItsFolder(t *testing.T) {
	was := maxMatches
	defer func() { maxMatches = was }()
	maxMatches = 2
	root := t.TempDir()
	for _, name := range []string{"a.log", "b.log"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if sure, maybe := expand([]deletion{{path: root, pattern: "*.log"}}); len(sure) != 2 || maybe != nil {
		t.Fatalf("%v %v", sure, maybe)
	}
	maxMatches = 1
	if sure, maybe := expand([]deletion{{path: root, pattern: "*.log"}}); sure != nil || !slices.Equal(maybe, []string{root}) {
		t.Fatalf("%v %v", sure, maybe)
	}
}

func TestWildcardsStandForWhatIsThere(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.log", "B.LOG", "c.md", "[x].md", "x.md", ".hidden.log", "old/1/x.txt", "old/2/x.txt", "old/2/y.txt"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		path, pattern string
		some          bool
		sure, maybe   string
	}{
		{"", "*.log", false, ".hidden.log B.LOG a.log", ""},
		{"", "*.log", true, "", ".hidden.log B.LOG a.log"},
		{"old", "*/x.txt", false, "old/1/x.txt old/2/x.txt", ""},
		{"old", "**/x.txt", false, "", "old"},
		{"old", "*.*", false, "old/1 old/2", ""},
		{"[x].md", "", false, "[x].md x.md", ""},
		{"none.md", "", false, "none.md", ""},
		{"none", "*.log", false, "", ""},
	} {
		sure, maybe := expand([]deletion{{filepath.Join(root, c.path), filepath.FromSlash(c.pattern), c.some}})
		for want, got := range map[string][]string{c.sure: sure, "?" + c.maybe: maybe} {
			names := []string{}
			for _, path := range got {
				name, _ := filepath.Rel(root, path)
				names = append(names, filepath.ToSlash(name))
			}
			slices.Sort(names)
			if text := strings.Join(slices.Compact(names), " "); text != strings.TrimPrefix(want, "?") {
				t.Errorf("%s|%s %v: got %q want %q", c.path, c.pattern, c.some, text, want)
			}
		}
	}
}
