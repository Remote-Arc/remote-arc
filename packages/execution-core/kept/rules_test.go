package kept

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWhatIsWorthKeeping(t *testing.T) {
	h := newHome(t)
	big := func(name string, size int64) {
		h.put(name)
		if err := os.Truncate(h.path(name), size); err != nil {
			t.Fatal(err)
		}
	}
	h.put("a/report.docx", "a/photo.HEIC", "a/main.go", "a/.env.local", "a/id_ed25519", "a/no-extension", "a/small.zip",
		"a/run.log", "a/.DS_Store", "a/setup.dmg", "a/venv/lib/x.py", "a/env/lib/x.py", "a/env/pyvenv.cfg", "a/build/mine.txt",
		"a/rust/Cargo.toml", "a/rust/target/debug/app", "a/net/app.csproj", "a/net/obj/a.cs", "a/[x]/net/app.csproj", "a/[x]/net/bin/a.dll",
		"Desktop/anything.dmg", "Desktop 2/other.dmg", "Desktop/.DS_Store", "Desktop/site/node_modules/a.js", ".cache/thing/notes.md", "a/private.key")
	big("a/huge.bin", largeUnknown+1)
	big("a/huge.mov", largeUnknown+1)
	big("a/talk.key", largeKeyFile+1)
	for name, test := range map[string]struct {
		rules  Rules
		target string
		want   []string
	}{
		"everything on":                 {everything, "a", []string{"a/report.docx", "a/photo.HEIC", "a/main.go", "a/.env.local", "a/id_ed25519", "a/no-extension", "a/small.zip", "a/venv/lib/x.py", "a/build/mine.txt", "a/rust/Cargo.toml", "a/net/app.csproj", "a/[x]/net/app.csproj", "a/private.key", "a/huge.mov", "a/talk.key"}},
		"code off":                      {Rules{Documents: true, Media: true}, "a", []string{"a/report.docx", "a/photo.HEIC", "a/no-extension", "a/small.zip", "a/build/mine.txt", "a/huge.mov", "a/talk.key"}},
		"media off":                     {Rules{Documents: true}, "a", []string{"a/report.docx", "a/no-extension", "a/small.zip", "a/build/mine.txt", "a/talk.key"}},
		"documents off":                 {Rules{}, "a", []string{"a/no-extension", "a/small.zip"}},
		"a folder in which all is kept": {everything, "Desktop", []string{"Desktop/anything.dmg"}},
		"one added by its full path":    {Rules{Folders: []string{h.path("a/build")}}, "a/build", []string{"a/build/mine.txt"}},
		"a file inside such a folder":   {everything, "Desktop/anything.dmg", []string{"Desktop/anything.dmg"}},
		"a folder of a similar name":    {everything, "Desktop 2", nil},
		"a cache":                       {everything, ".cache/thing", nil},
		"inside node_modules":           {everything, "Desktop/site/node_modules/a.js", nil},
	} {
		t.Run(name, func(t *testing.T) {
			b := h.keep(test.rules, test.target)
			defer b.Cancel()
			got := []string{}
			for _, f := range b.contents.Files {
				rest, _ := filepath.Rel(h.dir, f.Path)
				got = append(got, filepath.ToSlash(rest))
			}
			equal(t, name, got, append([]string{}, test.want...))
		})
	}
	equal(t, "a cancelled command leaves nothing", len(h.store.items(h.store.lock)), 0)
}

// Commits that were never pushed are only in the .git folder, often in one
// large file of no known type.
func TestAllOfAGitFolderIsCode(t *testing.T) {
	h := newHome(t)
	h.put("w/.git/HEAD", "w/.git/objects/pack/p.pack")
	if err := os.Truncate(h.path("w/.git/objects/pack/p.pack"), largeUnknown+1); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"w", "w/.git", "w/.git/objects"} {
		b := h.keep(Rules{Code: true}, target)
		equal(t, target, len(b.Missed)+len(b.item.Targets[0].NotKept), 0)
		b.Cancel()
		b = h.keep(Rules{}, target)
		equal(t, target+", code off", len(b.contents.Files), 0)
		b.Cancel()
	}
}

func TestDesktopFoldersAreFoundWhereTheyAre(t *testing.T) {
	h := newHome(t)
	h.put(".config/user-dirs.dirs", "Bilder/a.iso", "drive/Documents/b.iso", "Pictures/c.iso", "x/d.iso", "Laden/e.iso", "drive/Pictures/f.iso", "Filme/g.iso")
	list := "# made by xdg-user-dirs\nXDG_PICTURES_DIR=\"$HOME/Bilder\"\nXDG_DESKTOP_DIR=\"" + filepath.ToSlash(h.path("x")) + "\"\nXDG_DOCUMENTS_DIR=\"$HOME/\"\nXDG_DOWNLOAD_DIR=\"$HOME/Laden\"\n"
	if err := os.WriteFile(h.path(".config/user-dirs.dirs"), []byte(list), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OneDrive", h.path("drive"))
	for _, name := range []string{"Bilder/a.iso", "drive/Documents/b.iso", "Pictures/c.iso", "x/d.iso", "drive/Pictures/f.iso"} {
		equal(t, name, h.remove(name).Files, 1)
	}
	// A folder the owner added is found the same way; any other stays unknown.
	b := h.keep(Rules{Folders: []string{"~/Downloads", "~/Filme"}}, "Laden/e.iso", "Filme/g.iso")
	equal(t, "folders the owner added", len(b.contents.Files), 2)
	b.Cancel()
	b = h.keep(everything, "Laden/e.iso", "Filme/g.iso")
	equal(t, "folders nobody added", len(b.contents.Files), 0)
	b.Cancel()
}

func TestImportantFilesThatDoNotFitAreNamed(t *testing.T) {
	h := newHome(t)
	h.store.limit.Bytes = 20
	h.put("w/a.md", "w/b.md", "w/film.mov", "w/a longer.md")
	if err := os.Truncate(h.path("w/film.mov"), 1000); err != nil {
		t.Fatal(err)
	}
	b := h.keep(everything, "w")
	if len(b.Missed) != 2 || b.Missed[0] != (Missed{h.path("w/film.mov"), 1000, NoRoom, false}) || b.Missed[1].Path != h.path("w/a longer.md") {
		t.Fatalf("missed: %+v", b.Missed)
	}
	equal(t, "the small ones are kept", len(b.contents.Files), 2)
	b.Cancel()
}

func TestALongLookEndsInTime(t *testing.T) {
	h := newHome(t)
	defer func(l, c int, t time.Duration) { maxLooked, maxCounted, maxCounting = l, c, t }(maxLooked, maxCounted, maxCounting)
	maxLooked, maxCounted = 2, 2
	h.put("w/1.md", "w/2.md", "w/3.md", "v/node_modules/a/1.js", "v/node_modules/a/2.js", "v/node_modules/a/3.js")
	b := h.keep(everything, "v")
	if !b.item.Targets[0].More || b.Unseen || b.item.Targets[0].NotKept[Rebuildable] != 2 {
		t.Fatalf("counting: %+v", b.item)
	}
	b.Cancel()

	// The time is for all folders of the command together.
	maxCounted, maxCounting = 1<<40, 30*time.Millisecond
	w := walker{at: &Target{}, counting: 20 * time.Millisecond}
	began := time.Now()
	for !w.at.More && time.Since(began) < 10*time.Second {
		w.countIn(h.path("v/node_modules"))
	}
	if !w.at.More || w.counting < 30*time.Millisecond {
		t.Fatalf("counted for %v: %+v", w.counting, w.at)
	}
	before := w.counted
	w.countIn(h.path("v/node_modules"))
	equal(t, "counted after the time is up", w.counted, before)

	b = h.keep(everything, "w")
	if !b.item.Targets[0].More || !b.Unseen || len(b.contents.Files) != 2 {
		t.Fatalf("looking: %+v", b.item)
	}
	b.Cancel()
}
