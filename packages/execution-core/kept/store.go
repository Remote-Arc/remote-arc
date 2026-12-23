package kept

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// Limits is how much a store holds, and for how long.
type Limits struct {
	Age   time.Duration
	Bytes int64
	Files int
}

// Store is where the kept files of this computer are. Its folder is not the
// one of the edits: earlier releases count what is in there against a limit of
// 200 MB and would remove the edits to make room.
type Store struct {
	root  string
	limit Limits
	// patience is how long to wait for a lock that others need for a moment.
	patience time.Duration
	now      func() time.Time
	space    func(dir string) (free, total uint64, err error)
	write    func(path string, value any) error
}

// Open is the store of this computer's user.
func Open() *Store {
	return &Store{
		root:     filepath.Join(config.Dir(), "deleted"),
		limit:    Limits{Age: 7 * 24 * time.Hour, Bytes: 5 << 30, Files: 20_000},
		patience: 2 * time.Second,
		now:      time.Now,
		space:    space,
		write:    write,
	}
}

// ErrNotFound is for a delete that expired, was emptied or never was.
var ErrNotFound = errors.New("These deleted files are not kept on this computer, or no longer.")

// Item is one command's deletes, as the owner sees them.
type Item struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
	Targets []Target  `json:"targets"`
	Files   int       `json:"files"`
	Bytes   int64     `json:"bytes"`
	// Changed is how many files were written over before they were deleted.
	Changed int `json:"changed,omitempty"`
}

const (
	idPrefix   = "del-"
	gonePrefix = "gone-"
)

// A batch is a folder. Everything in it is read and written by whoever has its
// lock, because Windows neither replaces nor removes a file that somebody reads.
func (s *Store) dir(id string) string         { return filepath.Join(s.root, id) }
func (s *Store) file(id string, n int) string { return filepath.Join(s.root, id, strconv.Itoa(n)) }
func (s *Store) lockFile(id string) string    { return filepath.Join(s.root, id+".lock") }

// goneFile says that the batch is removed, also while another program keeps
// some of its files from being removed.
func (s *Store) goneFile(id string) string { return filepath.Join(s.root, gonePrefix+id) }

// openFile is there from before the command runs until its deletes are settled.
func (s *Store) openFile(id string) string { return filepath.Join(s.root, id, "open") }

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, os.ErrNotExist)
}

// lock takes the lock of one batch. ok is false while another holder has it,
// in this process or another one. The file goes with its release.
func (s *Store) lock(id string) (release func(), ok bool) {
	for range 100 {
		f, err := os.OpenFile(s.lockFile(id), os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, false
		}
		if !tryLock(f) {
			f.Close()
			return nil, false
		}
		// Whoever had it before may have removed the file since it was opened
		// here. Then this lock is of a file nobody else will find.
		mine, err := f.Stat()
		if at, lerr := os.Lstat(s.lockFile(id)); err == nil && lerr == nil && os.SameFile(mine, at) {
			return func() {
				if runtime.GOOS == "windows" {
					f.Close() // Windows removes no file that is open, by whomever.
				}
				_ = os.Remove(s.lockFile(id))
				f.Close()
			}, true
		}
		f.Close()
	}
	return nil, false
}

// lockSoon is lock for work that must be done now. It waits for somebody who
// needs the lock for a moment, but not for a command to end.
func (s *Store) lockSoon(id string) (release func(), ok bool) {
	for deadline := time.Now().Add(s.patience); ; time.Sleep(time.Millisecond) {
		release, ok = s.lock(id)
		if ok || exists(s.openFile(id)) || time.Now().After(deadline) {
			return release, ok
		}
	}
}

// IsID tells the number of a delete from that of an edit.
func IsID(id string) bool { return strings.HasPrefix(id, idPrefix) }

func (s *Store) newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return fmt.Sprintf("%s%013d-%s", idPrefix, s.now().UnixMilli(), hex.EncodeToString(b))
}

// contents is what a batch's folder says about its files.
type contents struct {
	Files   []file   `json:"files"`
	Folders []folder `json:"folders"`
}

func write(path string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return config.AtomicWriteWithDurability(path, b, 0600, config.UndoDurability())
}

func read(path string, value any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, value)
}

// save writes the files before the item: an item that is there is complete.
func (s *Store) save(item Item, c contents) error {
	if err := s.write(filepath.Join(s.dir(item.ID), "files.json"), c); err != nil {
		return err
	}
	return s.write(filepath.Join(s.dir(item.ID), "item.json"), item)
}

// contents is the list of a batch, without what is not in it any more: on a
// full disk the shorter list could not be written.
func (s *Store) contents(id string) (c contents, err error) {
	if err := read(filepath.Join(s.dir(id), "files.json"), &c); err != nil {
		return c, err
	}
	c.Files = slices.DeleteFunc(c.Files, func(f file) bool { return f.Link == "" && !exists(s.file(id, f.N)) })
	return c, nil
}

// remove takes a batch away. What another program holds is left for later.
func (s *Store) remove(id string) {
	_ = os.WriteFile(s.goneFile(id), nil, 0600)
	if os.RemoveAll(s.dir(id)) == nil {
		_ = os.RemoveAll(s.goneFile(id))
	}
}

// open takes the lock of a batch and reads it.
func (s *Store) open(id string, lock func(string) (func(), bool)) (item Item, release func(), err error) {
	if !strings.HasPrefix(id, idPrefix) || id != filepath.Base(id) || !exists(s.dir(id)) {
		return item, nil, ErrNotFound
	}
	release, ok := lock(id)
	if !ok {
		return item, nil, ErrBusy
	}
	if item, err = s.settled(id); err == nil {
		return item, release, nil
	}
	defer release()
	var blocked *fs.PathError
	switch {
	case errors.Is(err, ErrNotFound):
	case errors.As(err, &blocked) && !errors.Is(err, fs.ErrNotExist) && !s.old(id):
		return Item{}, nil, err // Another program has the file for a moment.
	default:
		s.clear(id)
	}
	return Item{}, nil, ErrNotFound
}

// settled reads a batch, and first settles what a stopped Agent left open.
func (s *Store) settled(id string) (item Item, err error) {
	if _, err := os.Lstat(s.goneFile(id)); err == nil {
		s.remove(id)
		return item, ErrNotFound
	}
	if err := read(filepath.Join(s.dir(id), "item.json"), &item); err != nil || !exists(s.openFile(id)) {
		return item, err
	}
	c, err := s.contents(id)
	if err != nil {
		return item, err
	}
	if item = s.settle(item, c); item.Files == 0 {
		return item, ErrNotFound
	}
	return item, nil
}

// clear removes a batch without a list that can be read. Its Agent stopped
// before the command began, or the disk is damaged. Then the only name of a
// file may be in it, which stays as long as any other.
func (s *Store) clear(id string) {
	entries, _ := os.ReadDir(s.dir(id))
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil || s.old(id) {
			continue
		}
		if names, err := namesOf(filepath.Join(s.dir(id), entry.Name())); err != nil || names < 2 {
			return
		}
	}
	s.remove(id)
}

// old goes by the time in the id, for a batch that cannot be read.
func (s *Store) old(id string) bool {
	ms, _ := strconv.ParseInt(strings.Split(id, "-")[1], 10, 64)
	return s.now().Sub(time.UnixMilli(ms)) > s.limit.Age
}

// items reads every batch that lock can have, newest first, and clears what a
// stop left behind.
func (s *Store) items(lock func(string) (func(), bool)) []Item {
	entries, _ := os.ReadDir(s.root)
	items := []Item{}
	for _, entry := range entries {
		name := entry.Name()
		id := strings.TrimSuffix(strings.TrimPrefix(name, gonePrefix), ".lock")
		switch {
		case !strings.HasPrefix(id, idPrefix):
		case name == id:
			if item, release, err := s.open(id, lock); err == nil {
				release()
				items = append(items, item)
			}
		case name == gonePrefix+id:
			if release, ok := s.lock(id); ok {
				s.remove(id)
				release()
			}
		case !exists(s.dir(id)):
			// A lock without a batch. One that begins has it before its folder.
			if release, ok := s.lock(id); ok {
				release()
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID > items[j].ID })
	return items
}

// List is what can be put back, newest first.
func (s *Store) List() []Item { return s.tidy(s.lockSoon) }

// Deletes with nothing worth keeping are only counted: one line with the time
// for each, in one small file. maxNothing lines are kept.
const maxNothing = 1000

func (s *Store) nothingFile() string { return filepath.Join(s.root, "nothing") }

func (s *Store) noteNothing() {
	if os.MkdirAll(s.root, 0700) != nil {
		return
	}
	f, err := os.OpenFile(s.nothingFile(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	fmt.Fprintln(f, s.now().UnixMilli())
	f.Close()
}

// Nothing is how many deletes had nothing worth keeping, as far back as files
// are kept.
func (s *Store) Nothing() int {
	b, _ := os.ReadFile(s.nothingFile())
	lines := strings.Fields(string(b))
	recent := []string{}
	for _, line := range lines[max(0, len(lines)-maxNothing):] {
		if at, err := strconv.ParseInt(line, 10, 64); err == nil && s.now().Sub(time.UnixMilli(at)) <= s.limit.Age {
			recent = append(recent, line)
		}
	}
	if len(lines) > 2*maxNothing {
		_ = config.AtomicWriteWithDurability(s.nothingFile(), []byte(strings.Join(recent, "\n")+"\n"), 0600, "atomic")
	}
	return len(recent)
}

// Empty deletes everything kept for good, and says how much that was. What a
// command that still runs is deleting is not among it.
func (s *Store) Empty() (files int, bytes int64) {
	for _, item := range s.List() {
		if s.drop(item.ID, s.lockSoon) {
			files, bytes = files+item.Files, bytes+item.Bytes
		}
	}
	return files, bytes
}

// drop removes a batch, unless somebody is at work on it or was faster.
func (s *Store) drop(id string, lock func(string) (func(), bool)) bool {
	_, release, err := s.open(id, lock)
	if err != nil {
		return false
	}
	defer release()
	s.remove(id)
	return true
}

// lowSpace is when a disk is so full that kept files go first: under a tenth
// free, or under 10 GB on a large one.
func (s *Store) lowSpace() bool {
	free, total, err := s.space(s.root)
	return err == nil && total > 0 && free < min(total/10, 10<<30)
}

// worthFreeing is how much a batch must hold to be removed for a full disk.
// Below it the owner would lose the files and gain no room.
const worthFreeing = 10 << 20

// Tidy finishes what a stopped Agent left open, and removes what is too old,
// more than the store holds or in the way on a full disk, oldest first. It
// waits for nobody: what somebody is at work on is looked at the next time.
func (s *Store) Tidy() { s.tidy(s.lock) }

// tidy returns what stays.
func (s *Store) tidy(lock func(string) (func(), bool)) []Item {
	items := s.items(lock)
	var files int
	var bytes int64
	items = slices.DeleteFunc(items, func(item Item) bool {
		files, bytes = files+item.Files, bytes+item.Bytes
		if !s.now().After(item.Expires) && files <= s.limit.Files && bytes <= s.limit.Bytes || !s.drop(item.ID, lock) {
			return false
		}
		files, bytes = files-item.Files, bytes-item.Bytes
		return true
	})
	for i := len(items) - 1; i >= 0 && s.lowSpace(); i-- {
		if items[i].Bytes >= worthFreeing && s.drop(items[i].ID, lock) {
			items = slices.Delete(items, i, i+1)
		}
	}
	return items
}
