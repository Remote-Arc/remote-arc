package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
)

func keptRelease(t *testing.T, c *Controller, version, program string) string {
	t.Helper()
	path := filepath.Join(c.dir(), "bin", "go-"+version, program)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(version), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheReleaseBeforeIsTheNewestOlderStableOneThatIsStillHere(t *testing.T) {
	c := &Controller{Home: t.TempDir(), Platform: "linux", Version: "0.10.0"}
	none := func(string) bool { return false }
	if _, err := c.Before(none); err == nil {
		t.Fatal("found a release on a computer that has none")
	}
	keptRelease(t, c, "0.9.7", "remotelink")
	want := keptRelease(t, c, "0.9.10", "remotelink")
	keptRelease(t, c, "0.9.8", "remotelink")
	keptRelease(t, c, "0.10.0", "remotelink")      // this one
	keptRelease(t, c, "0.11.0", "remotelink")      // newer
	keptRelease(t, c, "0.9.11-rc.1", "remotelink") // no stable release
	keptRelease(t, c, "0.9.12", "something-else")  // its program is gone
	if err := os.WriteFile(filepath.Join(c.dir(), "bin", "go-0.9.13"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Before(none); err != nil || got.Version != "0.9.10" || got.Binary != want {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := c.Before(func(version string) bool { return version == "0.9.10" }); err != nil || got.Version != "0.9.8" {
		t.Fatalf("one that never connected is no release to go back to: %+v %v", got, err)
	}
}

func TestTheReleaseBeforeRunsAsItDidOnEachSystem(t *testing.T) {
	none := func(string) bool { return false }
	windows := &Controller{Home: t.TempDir(), Platform: "windows", Version: "0.9.9"}
	want := keptRelease(t, windows, "0.9.8", "remotelink.exe")
	if got, err := windows.Before(none); err != nil || got.Binary != want {
		t.Fatalf("%+v %v", got, err)
	}
	mac := &Controller{Home: t.TempDir(), Platform: "darwin", Version: "0.9.9"}
	bare := keptRelease(t, mac, "0.9.8", "remotelink")
	if got, err := mac.Before(none); err != nil || got.Binary != bare {
		t.Fatalf("%+v %v", got, err)
	}
	app := keptRelease(t, mac, "0.9.8", filepath.Join(macapp.Bundle, "Contents", "MacOS", "remotelink"))
	if got, err := mac.Before(none); err != nil || got.Binary != app {
		t.Fatalf("a signed app must come back as the app: %+v %v", got, err)
	}
}

func TestOnlyTheServicesOwnProgramRunsAsTheService(t *testing.T) {
	c := &Controller{Home: t.TempDir(), Platform: "linux", Version: "0.9.9"}
	program := keptRelease(t, c, "0.9.9", "remotelink")
	if c.Runs(program) {
		t.Fatal("no service is installed")
	}
	c.Executable = program
	if _, err := c.installBinary(); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "remotelink")
	if err := os.WriteFile(copied, []byte("0.9.9"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !c.Runs(program) || c.Runs(copied) || c.Runs(filepath.Join(t.TempDir(), "gone")) {
		t.Fatal("only the installed program is the service's")
	}
	older := *c
	older.Version = "0.9.8"
	if older.Runs(program) {
		t.Fatal("the service is another release's")
	}
}

func TestAKeptReleaseBecomesTheServiceWithoutADownload(t *testing.T) {
	var calls []string
	c := &Controller{Home: t.TempDir(), Platform: "linux", Version: "0.9.9", UID: "501", User: "someone",
		FetchApp: func(context.Context, string) (string, error) { t.Fatal("downloaded"); return "", nil }}
	c.Run = func(_ context.Context, name string, args ...string) (string, error) {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case strings.Contains(call, "is-enabled"):
			return "enabled", nil
		case strings.Contains(call, "MainPID"):
			return "42", nil
		}
		return "yes", nil
	}
	c.Executable = keptRelease(t, c, "0.9.9", "remotelink")
	if _, err := c.installBinary(); err != nil {
		t.Fatal(err)
	}
	binary := keptRelease(t, c, "0.9.8", "remotelink")
	status, err := c.EnableRelease(context.Background(), Registration{Engine: "go", Binary: binary, Version: "0.9.8"})
	if err != nil || status.Version != "0.9.8" {
		t.Fatalf("%+v %v", status, err)
	}
	unit, err := os.ReadFile(c.serviceFile())
	if err != nil || !strings.Contains(string(unit), unitQuote(binary)) {
		t.Fatalf("%s %v", unit, err)
	}
	if c.Version != "0.9.9" || !strings.Contains(strings.Join(calls, "\n"), "daemon-reload") {
		t.Fatal("this release's own controller must stay as it is, and systemd must read the unit again")
	}
}
