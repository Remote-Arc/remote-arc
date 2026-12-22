package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The test program runs itself as an agent would be run, so the lookup is
// checked against a real process and not against a fake.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--supervise" {
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

func TestFindProcessMatchesTheProgramAndItsRole(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	// A path with a space, as under a Windows user name.
	binary := filepath.Join(t.TempDir(), "user name", "remotelink.exe")
	if err := os.MkdirAll(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, data, 0o700); err != nil {
		t.Fatal(err)
	}
	if pid := findProcess(binary, "--supervise"); pid != nil {
		t.Fatalf("found %d before it started", *pid)
	}
	cmd := exec.Command(binary, "--supervise", "extra")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	started := time.Now()
	pid := findProcess(binary, "--supervise")
	if pid == nil || *pid != cmd.Process.Pid {
		t.Fatalf("found %v, want %d", pid, cmd.Process.Pid)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("the lookup took %s", took)
	}
	if pid := findProcess(binary, "--agent"); pid != nil {
		t.Errorf("found %d under another role", *pid)
	}
	// The path that was registered and the one Windows started can be written
	// differently and still be the same program.
	for name, spelled := range map[string]string{
		"upper case":  strings.ToUpper(binary),
		"long names":  longPath(binary),
		"short names": shortPath(t, binary),
	} {
		if pid := findProcess(spelled, "--supervise"); pid == nil || *pid != cmd.Process.Pid {
			t.Errorf("%s: found %v for %s, want %d", name, pid, spelled, cmd.Process.Pid)
		}
	}
	other := filepath.Join(filepath.Dir(binary), "elsewhere", "remotelink.exe")
	if pid := findProcess(other, "--supervise"); pid != nil {
		t.Errorf("found %d for a program in another folder", *pid)
	}
}

// Started by its short path and looked up by its long one, as when the install
// folder was registered as C:\PROGRA~1.
func TestFindProcessKnowsAProgramStartedByItsShortPath(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(longPath(t.TempDir()), "installed programs", "remotelink agent.exe")
	if err := os.MkdirAll(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, data, 0o700); err != nil {
		t.Fatal(err)
	}
	short := shortPath(t, binary)
	if short == binary {
		t.Skip("this drive keeps no short names, so there is none to start it by")
	}
	cmd := exec.Command(short, "--supervise")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	if pid := findProcess(binary, "--supervise"); pid == nil || *pid != cmd.Process.Pid {
		t.Fatalf("found %v for %s started as %s, want %d", pid, binary, short, cmd.Process.Pid)
	}
}

func shortPath(t *testing.T, path string) string {
	t.Helper()
	from, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetShortPathName(from, &buffer[0], uint32(len(buffer)))
	if err != nil || length == 0 {
		t.Fatalf("no short path for %s: %v", path, err)
	}
	return windows.UTF16ToString(buffer[:length])
}

func TestStartupEntryReadsWhatWindowsRunsAtSignIn(t *testing.T) {
	const name = "Remote Arc Agent"
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if previous, _, err := key.GetStringValue(name); err == nil {
		// A computer that runs the real Agent: read it, never change it.
		if got := startupEntry(); got != previous {
			t.Fatalf("startupEntry() = %q, want %q", got, previous)
		}
		return
	}
	if got := startupEntry(); got != "" {
		t.Fatalf("startupEntry() = %q without an entry", got)
	}
	const want = `wscript.exe //B //Nologo "C:\Users\user name\agent.vbs"`
	if err := key.SetStringValue(name, want); err != nil {
		t.Fatal(err)
	}
	defer key.DeleteValue(name)
	if got := startupEntry(); got != want {
		t.Fatalf("startupEntry() = %q, want %q", got, want)
	}
}
