package desktop

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// kept is a Manager that keeps its pause at path, as after a start of the
// Agent, and the failures it was told about.
func kept(t *testing.T, path string) (m *Manager, failures chan error) {
	t.Helper()
	m, _, _ = fixture(t)
	failures = make(chan error, 100)
	m.KeepPause(path, func(err error) { failures <- err })
	return m, failures
}

func failure(t *testing.T, failures chan error) {
	t.Helper()
	select {
	case <-failures:
	case <-time.After(10 * time.Second):
		t.Fatal("nobody was told that the disk did not take it")
	}
}

// onDisk waits for a pause or a resume to be saved by itself: an Agent that is
// killed right after it never gets to its end.
func onDisk(t *testing.T, path string, paused bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); exists(path) != paused; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the disk never said that paused is %v", paused)
		}
	}
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func TestAPauseLastsUntilTheOwnerResumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent", "ai-paused")
	m, failures := kept(t, path)
	if _, err := snapCall(m); err != nil {
		t.Fatalf("an AI nobody paused: %v", err)
	}
	m.PauseAI()
	onDisk(t, path, true)
	for range 2 { // each start of the Agent, not only the first
		m, failures = kept(t, path)
		_, err := snapCall(m)
		wantCode(t, err, ErrAIPaused)
	}
	<-m.ResumeAI()
	if _, err := snapCall(m); err != nil {
		t.Fatalf("after the owner resumed: %v", err)
	}
	onDisk(t, path, false)
	if m, _ = kept(t, path); m.AIPaused() {
		t.Fatal("the owner resumed the AI, and it is paused after a restart")
	}
	if len(failures) != 0 {
		t.Fatal(<-failures)
	}
}

// Whatever is wrong with the file, it is there because the owner paused the AI.
func TestAMarkThatCannotBeReadPausesTheAI(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"empty":           func(path string) error { return os.WriteFile(path, nil, 0o600) },
		"damaged":         func(path string) error { return os.WriteFile(path, []byte{0, 0xff, '{'}, 0o600) },
		"no permission":   func(path string) error { return os.WriteFile(path, []byte("x"), 0) },
		"a folder":        func(path string) error { return os.Mkdir(path, 0o700) },
		"a link to where": func(path string) error { return os.Symlink(path+"-gone", path) },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ai-paused")
			if err := damage(path); err != nil {
				t.Skip("this computer cannot make one: ", err)
			}
			m, _ := kept(t, path)
			if !m.AIPaused() {
				t.Fatal("the AI is not paused")
			}
			<-m.ResumeAI()
			<-m.PauseSaved()
			if m.AIPaused() || exists(path) {
				t.Fatalf("after the owner resumed: paused %v, file there %v", m.AIPaused(), exists(path))
			}
		})
	}
}

func TestThePauseOnDiskIsTheLastOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-paused")
	m, _ := kept(t, path)
	for i := range 50 {
		m.PauseAI()
		resumed := m.ResumeAI()
		if i%2 == 0 {
			<-resumed
			m.PauseAI()
		} else {
			<-resumed
		}
		<-m.PauseSaved()
		if want := i%2 == 0; m.AIPaused() != want || exists(path) != want {
			t.Fatalf("round %d: paused %v, on disk %v, want %v", i, m.AIPaused(), exists(path), want)
		}
	}
}

// The menu of the desktop app can pause the AI just before the Agent looks.
func TestAPauseFromBeforeTheMarkWasReadIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-paused")
	m, _, _ := fixture(t)
	m.PauseAI()
	if m.KeepPause(path, func(err error) { t.Error(err) }) {
		t.Fatal("no Agent before this one was paused")
	}
	onDisk(t, path, true)
	if !m.AIPaused() {
		t.Fatal("the AI is not paused")
	}
}

func TestAPauseDoesNotWaitForASlowDisk(t *testing.T) {
	m, _ := kept(t, filepath.Join(t.TempDir(), "ai-paused"))
	mark := m.ctl.mark.Load()
	mark.mu.Lock() // the disk is still busy with an earlier one
	atOnce(t, "pausing the AI", m.PauseAI)
	if _, err := snapCall(m); err == nil {
		t.Error("the AI goes on until the disk has answered")
	}
	resumed := m.ResumeAI()
	atOnce(t, "resuming the AI", func() { <-resumed })
	mark.mu.Unlock()
	<-m.PauseSaved()
}

func TestAPauseThatCannotBeSavedStillCounts(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "agent")
	path := filepath.Join(folder, "ai-paused")
	m, failures := kept(t, path)
	if err := os.WriteFile(folder, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.PauseAI()
	if failure(t, failures); !m.AIPaused() {
		t.Fatal("a full disk resumed the AI")
	}
	// It is tried again before the Agent ends.
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if <-m.PauseSaved(); !exists(path) {
		t.Fatal("not saved once the disk takes it")
	}
}

// The Agent can go on for days after a pause the disk refused, and need not end
// in a way that lets it save anything.
func TestAPauseTheDiskRefusedIsSavedByItself(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "agent")
	path := filepath.Join(folder, "ai-paused")
	m, failures := kept(t, path)
	if err := os.WriteFile(folder, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.PauseAI()
	failure(t, failures)
	for range 3 {
		<-m.PauseSaved()
	}
	if len(failures) != 0 {
		t.Fatal("told again about the same refusal")
	}
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	onDisk(t, path, true) // and nobody asks for it any more
	<-m.ResumeAI()
	onDisk(t, path, false)
	if len(failures) != 0 {
		t.Fatal(<-failures)
	}
}

// A disk can take seconds for the flush, and the owner resumes meanwhile.
func TestAFlushDoesNotKeepAResumeFromBeingSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent", "ai-paused")
	m, failures := kept(t, path)
	m.PauseAI()
	<-m.PauseSaved()
	flushing, err := openToFlush(path)
	if err != nil {
		t.Fatal(err)
	}
	defer flushing.Close()
	<-m.ResumeAI()
	<-m.PauseSaved()
	if len(failures) != 0 {
		t.Fatal(<-failures)
	}
	if exists(path) {
		t.Fatal("the AI is paused again after a restart")
	}
}

func TestTheEndTriesUntilTheDiskTakesThePause(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "agent")
	path := filepath.Join(folder, "ai-paused")
	m, failures := kept(t, path)
	if err := os.WriteFile(folder, []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.PauseAI()
	failure(t, failures)
	time.AfterFunc(300*time.Millisecond, func() { _ = os.Remove(folder) })
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := m.SavePause(ctx); err != nil || !exists(path) {
		t.Fatalf("at the end of the Agent: %v, on disk %v", err, exists(path))
	}
}

func TestTheEndDoesNotWaitForeverForTheDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-paused")
	m, _ := kept(t, path)
	mark := m.ctl.mark.Load()
	mark.mu.Lock() // the disk does not answer
	release := sync.OnceFunc(mark.mu.Unlock)
	defer release()
	m.PauseAI()
	short := func() (err error) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		atOnce(t, "the end of the Agent", func() { err = m.SavePause(ctx) })
		return err
	}
	if short() == nil {
		t.Fatal("it says that the disk has a pause it never took")
	}
	// The file is there and only its flush goes on: a restart finds it.
	mark.there.Store(true)
	if err := short(); err != nil {
		t.Fatalf("the pause is on the disk: %v", err)
	}
	mark.there.Store(false)
	release()
	<-m.PauseSaved()
}

// The other way round the AI is paused again after a restart: the owner
// resumes it once more, and nothing went on without them.
func TestAResumeThatCannotBeSavedSaysSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai-paused")
	if err := os.MkdirAll(filepath.Join(path, "in the way"), 0o700); err != nil {
		t.Fatal(err)
	}
	m, failures := kept(t, path)
	<-m.ResumeAI()
	if failure(t, failures); m.AIPaused() {
		t.Fatal("the owner resumed the AI")
	}
	if m, _ = kept(t, path); !m.AIPaused() {
		t.Fatal("the mark is still there")
	}
}
