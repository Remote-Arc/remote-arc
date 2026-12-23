package kept

import (
	"errors"
	"os"
	"slices"
	"sort"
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
}

// Keep gives every important file among the targets a second name in the store.
// maybe are folders in which the command deletes something, without saying what.
// It returns nil when none of them exists. An error means nothing can be kept on
// this computer now; the command itself is not affected.
func (s *Store) Keep(targets, maybe []string, rules Rules) (*Batch, error) {
	w := walker{rules: rules, around: lookAround(rules), seen: map[string]bool{}, folders: map[string]folder{}}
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
		w.until = time.Now().Add(maxWandering)
		look(maybe)
	}
	if len(item.Targets) == 0 {
		return nil, nil
	}
	b := &Batch{store: s, item: item, Unseen: w.unseen, until: w.until, release: func() {}}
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
	b.link(false)
	if err := s.save(b.item, b.contents); err != nil {
		b.Cancel()
		return nil, err
	}
	b.link(true)
	sort.Slice(b.Missed, func(i, j int) bool { return b.Missed[i].Bytes > b.Missed[j].Bytes })
	return b, nil
}

// link gives the files their second names; before that, it notes how many
// names each has, to tell a moved file from a deleted one later.
func (b *Batch) link(now bool) {
	for i := range b.contents.Files {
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
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0200 != 0 {
		_ = os.Chmod(path, info.Mode().Perm()&^0222)
	}
}
