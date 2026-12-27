//go:build linux

package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
)

// A stand-in for systemd's user services, for computers that have none, such as
// a container. It does what remotearc-agent.service asks for: it starts the
// program of the unit file, reads that file again for each start, and starts it
// again when it fails.

const standInDir = "REMOTEARC_TEST_STANDIN"

func init() {
	if dir := os.Getenv(standInDir); dir != "" && len(os.Args) > 1 {
		switch os.Args[1] {
		case "systemctl":
			os.Exit(standInSystemctl(dir, os.Args[2:]))
		case "systemd":
			standInSystemd(dir)
			os.Exit(0)
		}
	}
}

func standInPID(dir, name string) int {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	pid, _ := strconv.Atoi(string(b))
	if pid <= 0 || syscall.Kill(pid, 0) != nil {
		return 0
	}
	// One that has ended and that nobody has asked about yet is still listed.
	stat, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if _, state, _ := strings.Cut(string(stat), ") "); strings.HasPrefix(state, "Z") {
		return 0
	}
	return pid
}

func standInSystemctl(dir string, args []string) int {
	call := " " + strings.Join(args, " ") + " "
	enabled := filepath.Join(dir, "enabled")
	switch {
	case strings.Contains(call, " is-enabled "):
		if _, err := os.Stat(enabled); err != nil {
			fmt.Println("disabled")
			return 1
		}
		fmt.Println("enabled")
	case strings.Contains(call, " list-unit-files "):
		if _, err := os.Stat(enabled); err == nil {
			fmt.Println(service.Unit, "enabled")
		}
	case strings.Contains(call, " show "):
		fmt.Println(standInPID(dir, "worker"))
	case strings.Contains(call, " enable "):
		if os.WriteFile(enabled, nil, 0o600) != nil {
			return 1
		}
		if strings.Contains(call, " --now ") && standInPID(dir, "systemd") == 0 {
			self, _ := os.Executable()
			systemd := exec.Command(self, "systemd")
			systemd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if systemd.Start() != nil {
				return 1
			}
			_ = os.WriteFile(filepath.Join(dir, "systemd"), []byte(strconv.Itoa(systemd.Process.Pid)), 0o600)
			for range 100 {
				if standInPID(dir, "worker") != 0 {
					return 0
				}
				time.Sleep(20 * time.Millisecond)
			}
			return 1
		}
	case strings.Contains(call, " disable "):
		_ = os.Remove(enabled)
	case strings.Contains(call, " restart "): // all that it runs gets the signal at once
		for _, pid := range append(startedByStandIn(standInPID(dir, "worker")), standInPID(dir, "worker")) {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	case strings.Contains(call, " stop "):
		for _, name := range []string{"systemd", "worker"} {
			if pid := standInPID(dir, name); pid != 0 {
				_ = syscall.Kill(pid, syscall.SIGTERM)
			}
			for i := 0; i < 250 && standInPID(dir, name) != 0; i++ { // systemctl waits, too
				time.Sleep(20 * time.Millisecond)
			}
		}
	}
	return 0
}

// startedByStandIn is what a process started, and what that did.
func startedByStandIn(pid int) (all []int) {
	list, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, file := range list {
		stat, _ := os.ReadFile(file)
		_, rest, _ := strings.Cut(string(stat), ") ")
		child, _ := strconv.Atoi(filepath.Base(filepath.Dir(file)))
		if fields := strings.Fields(rest); len(fields) > 1 && fields[1] == strconv.Itoa(pid) {
			all = append(append(all, startedByStandIn(child)...), child)
		}
	}
	return all
}

func standInSystemd(dir string) {
	unit := filepath.Join(os.Getenv("REMOTEARC_HOME"), ".config", "systemd", "user", "remotearc-agent.service")
	for {
		b, err := os.ReadFile(unit)
		if err != nil {
			return
		}
		_, line, _ := strings.Cut(string(b), "ExecStart=")
		line, _, _ = strings.Cut(line, "\n")
		var program string
		if json.Unmarshal([]byte(strings.TrimSuffix(line, " --agent")), &program) != nil {
			return
		}
		worker := exec.Command(program, "--agent")
		if worker.Start() != nil {
			return
		}
		_ = os.WriteFile(filepath.Join(dir, "worker"), []byte(strconv.Itoa(worker.Process.Pid)), 0o600)
		if worker.Wait() == nil {
			return // Restart=on-failure
		}
		time.Sleep(time.Second)
	}
}

// useStandIn puts the stand-in where the Agents of this test look for systemctl
// and loginctl.
func useStandIn(t *testing.T) {
	t.Helper()
	bin, state := t.TempDir(), t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"systemctl": fmt.Sprintf("#!/bin/sh\nexec %q systemctl \"$@\"\n", self),
		"loginctl":  "#!/bin/sh\necho yes\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(standInDir, state)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() { standInSystemctl(state, []string{"stop"}) })
}
