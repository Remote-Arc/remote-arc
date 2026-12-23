package kept

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// file is one kept file. N is its name in the batch's folder.
type file struct {
	N        int       `json:"n"`
	Path     string    `json:"path"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
	// Names is how many names the file had before it got one here.
	Names uint64 `json:"names"`
	// Link is where a symbolic link leads. Only that is kept, never the file
	// it leads to.
	Link string `json:"link,omitempty"`
	// Changed: written over by the command before it was deleted, so what is
	// kept is not what was there when the command began.
	Changed bool `json:"changed,omitempty"`
	// maybe: the command may leave it alone.
	maybe bool
}

// folder is one that held kept files, for putting them back.
type folder struct {
	Path     string      `json:"path"`
	Mode     fs.FileMode `json:"mode"`
	Modified time.Time   `json:"modified"`
}

// Target is one path the command deletes, and what in it was not kept.
type Target struct {
	Path    string         `json:"path"`
	NotKept map[Reason]int `json:"notKept,omitempty"`
	// More: too many files to count them all.
	More bool `json:"more,omitempty"`
}

// Missed is an important file that cannot be kept.
type Missed struct {
	Path   string
	Bytes  int64
	Reason Reason
	// Maybe: the command names only a folder, and may leave the file alone.
	Maybe bool
}

// How many files one command's targets are looked at.
var maxLooked = 200_000

// Counting what is not kept must not hold up a command: it ends at this many
// files or after this long, whichever comes first, and the owner reads "more
// than". Windows takes several times as long as Linux for a node_modules folder.
var maxCounted, maxCounting = 200_000, 500 * time.Millisecond

// maxWandering is how long to look through the folders in which a command may
// delete something, and to keep what is in them. What is seen first is kept.
var maxWandering = 1500 * time.Millisecond

type walker struct {
	// until is set while such folders are looked through.
	until time.Time
	// by is when all of it has to be done (Batch).
	by      time.Time
	rules   Rules
	around  surroundings
	looked  int
	counted int
	// counting is how long the counting took so far.
	counting time.Duration
	// unseen: there was more to look at than maxLooked.
	unseen  bool
	seen    map[string]bool
	files   []file
	folders map[string]folder
	at      *Target
}

func (w *walker) leave(why Reason) {
	if w.at.NotKept == nil {
		w.at.NotKept = map[Reason]int{}
	}
	w.at.NotKept[why]++
}

// clock tells whether the time for something is over. Tests set it.
var clock = time.Now

func late(until time.Time) bool { return !until.IsZero() && clock().After(until) }

// target looks through one path the command deletes.
func (w *walker) target(path string) (Target, bool) {
	path = actual(path)
	found := Target{Path: path}
	info, err := os.Lstat(path)
	if err != nil || within(path, w.around.own) || within(w.around.own, path) {
		return found, false
	}
	w.at = &found
	in, rebuilt := w.around.above(path)
	switch {
	case !info.IsDir() && rebuilt:
		w.leave(Rebuildable)
	case !info.IsDir():
		w.file(path, info, in)
	case rebuilt:
		w.countIn(path)
	default:
		w.dir(path, info, in)
	}
	return found, true
}

func (w *walker) dir(path string, info fs.FileInfo, in place) {
	if within(path, w.around.own) || w.seen[path] {
		return
	}
	w.seen[path] = true
	if rebuildable(path) {
		w.countIn(path)
		return
	}
	in.git = in.git || filepath.Base(path) == ".git"
	in.whole = in.whole || within(path, w.around.whole...)
	in.temporary = in.temporary || within(path, w.around.temporary...)
	before := len(w.files)
	entries, _ := os.ReadDir(path)
	for _, entry := range entries {
		if late(w.by) {
			return
		}
		if w.looked >= maxLooked || late(w.until) {
			w.at.More, w.unseen = true, w.unseen || w.until.IsZero()
			break
		}
		child := filepath.Join(path, entry.Name())
		inside, err := entry.Info()
		if err != nil {
			continue
		}
		if inside.IsDir() {
			w.dir(child, inside, in)
		} else {
			w.file(child, inside, in)
		}
	}
	if len(w.files) > before {
		w.folders[path] = folder{Path: path, Mode: info.Mode().Perm(), Modified: info.ModTime()}
	}
}

func (w *walker) file(path string, info fs.FileInfo, in place) {
	link := info.Mode()&fs.ModeSymlink != 0
	if w.seen[path] || !link && !info.Mode().IsRegular() {
		return
	}
	w.seen[path] = true
	w.looked++
	keep, why := w.rules.judge(info.Name(), info.Size(), in)
	if keep && !link && onlineOnly(info) {
		keep, why = false, OnlineOnly
	}
	if !keep {
		w.leave(why)
		return
	}
	found := file{Path: path, Bytes: info.Size(), Modified: info.ModTime(), maybe: !w.until.IsZero()}
	if link {
		to, err := os.Readlink(path)
		if err != nil {
			w.leave(Refused)
			return
		}
		found.Link, found.Bytes = to, 0
	}
	w.files = append(w.files, found)
}

// countIn says how many files a folder that is not kept holds. It reads only
// names.
func (w *walker) countIn(path string) {
	began := time.Now()
	w.count(path, began.Add(maxCounting-w.counting))
	w.counting += time.Since(began)
}

func (w *walker) count(path string, until time.Time) {
	entries, _ := os.ReadDir(path)
	for _, entry := range entries {
		if w.counted >= maxCounted || time.Now().After(until) {
			w.at.More = true
			return
		}
		if entry.IsDir() {
			w.count(filepath.Join(path, entry.Name()), until)
			continue
		}
		w.counted++
		w.leave(Rebuildable)
	}
}

// fit keeps within the store's limits what fits, smallest first: many
// documents are worth more than one film. What surely goes comes before the rest.
func fit(files []file, limit Limits) (fitting []file, missed []Missed) {
	bySize := append([]file(nil), files...)
	sort.SliceStable(bySize, func(i, j int) bool {
		if bySize[i].maybe != bySize[j].maybe {
			return bySize[j].maybe
		}
		return bySize[i].Bytes < bySize[j].Bytes
	})
	var bytes int64
	for _, f := range bySize {
		if len(fitting) == limit.Files || bytes+f.Bytes > limit.Bytes {
			missed = append(missed, Missed{Path: f.Path, Bytes: f.Bytes, Reason: NoRoom, Maybe: f.maybe})
			continue
		}
		bytes += f.Bytes
		fitting = append(fitting, f)
	}
	return fitting, missed
}
