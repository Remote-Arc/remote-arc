package kept

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Batch is what one command deletes, from before it runs until it has ended.
// Every batch ends with Settle, with Cancel when the command does not run, or with
// Leave when this Agent ends first.
type Batch struct {
	// Missed are the important files that cannot be kept, largest first.
	Missed []Missed
	// Unseen: there were more files than could be looked at, and some may be
	// important.
	Unseen bool

	store    *Store
	release  func()
	item     Item
	contents contents
	until    time.Time
	// by is when it all has to be done; zero when it may take as long as it takes.
	by time.Time
}

// SlowError: there was no time to keep all of it. Files is how many there are to
// keep, and Needs about how long that takes; each is 0 when it was not known yet.
// Largest are the folders among them with the most files, to delete one at a time.
type SlowError struct {
	Files   int
	Needs   time.Duration
	Largest []Part
}

// Part is a folder, and how many of the files are in it.
type Part struct {
	Path  string
	Files int
}

func (e *SlowError) Error() string {
	return fmt.Sprintf("no time to keep %d deleted files, which takes about %s", e.Files, e.Needs)
}

// Keep gives every important file among the targets a second name in the store.
// maybe are folders in which the command deletes something, without saying what.
// It returns nil when none of them exists. An error means nothing can be kept on
// this computer now; the command itself is not affected. With a SlowError, which
// is the one that comes with a batch, it was not done by the time in by.
func (s *Store) Keep(targets, maybe []string, rules Rules, by time.Time) (*Batch, error) {
	began := clock()
	w := walker{by: by, rules: rules, around: lookAround(rules), seen: map[string]bool{}, folders: map[string]folder{}}
	item := Item{ID: s.newID(), Created: s.now().UTC()}
	item.Expires = item.Created.Add(s.limit.Age)
	look := func(paths []string) {
		for _, path := range paths {
			if found, ok := w.target(path); ok {
				item.Targets = append(item.Targets, found)
			}
		}
	}
	look(targets)
	if len(maybe) > 0 {
		w.until = clock().Add(maxWandering)
		look(maybe)
	}
	if len(item.Targets) == 0 {
		return nil, nil
	}
	b := &Batch{store: s, item: item, Unseen: w.unseen, until: w.until, by: by, release: func() {}}
	if late(by) {
		return b, &SlowError{}
	}
	b.contents.Files, b.Missed = fit(w.files, s.limit)
	sort.Slice(b.Missed, func(i, j int) bool { return b.Missed[i].Bytes > b.Missed[j].Bytes })
	if len(b.contents.Files) == 0 {
		return b, nil
	}
	for i := range b.contents.Files {
		b.contents.Files[i].N = i + 1
	}
	for _, f := range w.folders {
		b.contents.Folders = append(b.contents.Folders, f)
	}
	sort.Slice(b.contents.Folders, func(i, j int) bool { return b.contents.Folders[i].Path < b.contents.Folders[j].Path })

	if err := os.MkdirAll(s.root, 0700); err != nil {
		return nil, err
	}
	release, ok := s.lockSoon(item.ID)
	if !ok {
		return nil, errors.New("the store of deleted files cannot be locked")
	}
	b.release = release
	err := os.Mkdir(s.dir(item.ID), 0700)
	if err == nil {
		err = os.WriteFile(s.openFile(item.ID), nil, 0600)
	}
	if err != nil {
		b.Cancel()
		return nil, err
	}
	// The list is written first. A stop from here on leaves nothing that the
	// next start cannot sort out: every original is still where it was.
	linking, all := clock(), len(b.contents.Files)
	done := b.link(false)
	if done == all {
		if err := s.save(b.item, b.contents); err != nil {
			b.Cancel()
			return nil, err
		}
		done += b.link(true)
	}
	if done < 2*all {
		slow := &SlowError{Files: all, Largest: largest(b.contents.Files)}
		if done > 0 {
			each := float64(clock().Sub(linking)) / float64(done)
			slow.Needs = linking.Sub(began) + time.Duration(each*float64(2*all))
		}
		return b, slow
	}
	sort.Slice(b.Missed, func(i, j int) bool { return b.Missed[i].Bytes > b.Missed[j].Bytes })
	return b, nil
}

// largest are up to four folders that hold the most of the files, side by side in the
// folder that holds them all. There are none when the files lie in that one itself,
// or no folder holds them all.
func largest(files []file) []Part {
	common := filepath.Dir(files[0].Path)
	for _, f := range files {
		for !within(f.Path, common) {
			above := filepath.Dir(common)
			if above == common {
				return nil // on two disks of a Windows computer
			}
			common = above
		}
	}
	count := map[string]int{}
	for _, f := range files {
		below, err := filepath.Rel(common, f.Path)
		if name, _, inside := strings.Cut(below, string(filepath.Separator)); err == nil && inside {
			count[filepath.Join(common, name)]++
		}
	}
	parts := []Part{}
	for path, n := range count {
		parts = append(parts, Part{Path: path, Files: n})
	}
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].Files != parts[j].Files {
			return parts[i].Files > parts[j].Files
		}
		return parts[i].Path < parts[j].Path
	})
	return parts[:min(len(parts), 4)]
}

// link gives the files their second names; before that, it notes how many
// names each has, to tell a moved file from a deleted one later. It returns with
// how many files it got through by the time in by.
func (b *Batch) link(now bool) int {
	for i := range b.contents.Files {
		if late(b.by) {
			return i
		}
		f := &b.contents.Files[i]
		if f.Link != "" {
			continue
		}
		if !now {
			f.Names, _ = namesOf(f.Path)
		} else if f.maybe && late(b.until) {
			b.Missed = append(b.Missed, Missed{Path: f.Path, Bytes: f.Bytes, Reason: NoRoom, Maybe: true})
		} else if os.Link(f.Path, b.store.file(b.item.ID, f.N)) != nil {
			b.Missed = append(b.Missed, Missed{Path: f.Path, Bytes: f.Bytes, Reason: Refused, Maybe: f.maybe})
		}
	}
	return len(b.contents.Files)
}

// Cancel is for a command that does not run after all.
func (b *Batch) Cancel() {
	defer b.release()
	readOnly := readOnlyOf(b.contents.Files)
	b.store.remove(b.item.ID)
	for _, path := range readOnly {
		keepReadOnly(path)
	}
}

// Leave is for a command that may have deleted something when nobody can wait for it
// any more. The next Tidy, by whichever Agent, settles what it left.
func (b *Batch) Leave() { b.release() }

// ID names the batch for Resume.
func (b *Batch) ID() string { return b.item.ID }

// Resume takes back what an Agent before this one left (Leave) while its command
// goes on. It is nil when somebody has settled it since. Call it before any Tidy.
func (s *Store) Resume(id string) *Batch {
	if !IsID(id) || id != filepath.Base(id) {
		return nil
	}
	b := &Batch{store: s}
	for deadline := time.Now().Add(s.patience); ; time.Sleep(10 * time.Millisecond) {
		if !exists(s.openFile(id)) {
			return nil
		}
		release, ok := s.lock(id)
		if ok {
			b.release = release
			break
		}
		if time.Now().After(deadline) {
			return nil
		}
	}
	var err error
	if b.contents, err = s.contents(id); err != nil || read(filepath.Join(s.dir(id), "item.json"), &b.item) != nil || !exists(s.openFile(id)) {
		b.release()
		return nil
	}
	return b
}

// Settle is for when the command has ended. Only what is gone stays kept, and
// the item says what is gone without being kept. The store wants a Tidy after it,
// for which nobody has to wait.
func (b *Batch) Settle() Item {
	defer b.release()
	return b.store.settle(b.item, b.contents, b.Missed...)
}

// settle keeps what is gone from where it was, and drops the rest. Done twice,
// it does no harm, so a stop in the middle is made good by the next start.
func (s *Store) settle(item Item, c contents, missed ...Missed) Item {
	readOnly := readOnlyOf(c.Files)
	gone := []file{}
	item.Files, item.Bytes, item.Changed = 0, 0, 0
	for _, f := range c.Files {
		if !s.lost(item.ID, &f) {
			_ = os.Remove(s.file(item.ID, f.N))
			continue
		}
		gone = append(gone, f)
		item.Files, item.Bytes = item.Files+1, item.Bytes+f.Bytes
		if f.Changed {
			item.Changed++
		}
	}
	for _, path := range readOnly {
		keepReadOnly(path)
	}
	// What was passed over in a target that is still there was not deleted.
	targets, passed := []Target{}, false
	for _, t := range item.Targets {
		if _, err := os.Lstat(t.Path); err == nil {
			t.NotKept, t.More = nil, false
			if !holds(gone, t.Path) {
				continue
			}
		}
		targets, passed = append(targets, t), passed || len(t.NotKept) > 0
	}
	for _, m := range missed {
		if !exists(m.Path) {
			// It was worth keeping, so this was not a delete of nothing.
			targets, passed = without(targets, item.Targets, m), false
		}
	}
	item.Targets = targets
	if len(gone) > 0 {
		// Should this fail, the batch stays open and is settled again.
		if s.save(item, contents{Files: gone, Folders: c.Folders}) == nil {
			_ = os.Remove(s.openFile(item.ID))
		}
		return item
	}
	if len(c.Files) > 0 {
		s.remove(item.ID)
	}
	if passed {
		s.noteNothing()
	}
	return item
}

// without counts a file that is gone and not kept with the target it was in.
func without(targets, all []Target, m Missed) []Target {
	at := slices.IndexFunc(targets, func(t Target) bool { return within(m.Path, t.Path) })
	if at < 0 {
		in := slices.IndexFunc(all, func(t Target) bool { return within(m.Path, t.Path) })
		if in < 0 {
			return targets
		}
		targets, at = append(targets, Target{Path: all[in].Path}), len(targets)
	}
	counts := map[Reason]int{m.Reason: 1}
	for why, n := range targets[at].NotKept {
		counts[why] += n
	}
	targets[at].NotKept = counts
	return targets
}

func holds(files []file, dir string) bool {
	for _, f := range files {
		if within(f.Path, dir) {
			return true
		}
	}
	return false
}

// lost says whether the file is gone, so that the kept name is its last one.
func (s *Store) lost(id string, f *file) bool {
	original, err := os.Lstat(f.Path)
	there := err == nil
	if f.Link != "" {
		to, _ := os.Readlink(f.Path)
		return !there || to != f.Link
	}
	held := s.file(id, f.N)
	info, err := os.Lstat(held)
	if err != nil || there && os.SameFile(original, info) {
		return false
	}
	// It had Names names and got one more here. If none is missing now, the
	// command moved the file and it lives on elsewhere.
	if names, err := namesOf(held); err != nil || f.Names > 0 && names > f.Names {
		return false
	}
	f.Changed = f.Changed || info.Size() != f.Bytes || !info.ModTime().Equal(f.Modified)
	f.Bytes, f.Modified = info.Size(), info.ModTime()
	return true
}

// readOnlyOf are the originals that are read-only. Windows lets go of a name of
// such a file only after the mark is taken off, and the mark is the file's, not
// the name's: it goes back on an original that stays.
func readOnlyOf(files []file) (paths []string) {
	for _, f := range files {
		if f.Link != "" {
			continue
		}
		if info, err := os.Lstat(f.Path); err == nil && info.Mode().Perm()&0200 == 0 {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

func keepReadOnly(path string) {
	if info, err := os.Lstat(path); err == nil && hasContent(info) && info.Mode().Perm()&0200 != 0 {
		_ = os.Chmod(path, info.Mode().Perm()&^0222)
	}
}
