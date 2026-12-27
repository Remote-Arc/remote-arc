package execution

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"
)

const scopePrefix = "remotearc-command-"

// watcherCommands puts the watcher in a scope of its own when systemd runs this Agent:
// it stops everything in a service's control group together with the service.
// systemd-run becomes the watcher, so input, output and process stay the same.
func watcherCommands(program, name string) []*exec.Cmd {
	if !ofSystemd() {
		return apart(exec.Command(program, WatchArgument))
	}
	return apart(exec.Command("systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit="+scopePrefix+name, "--", program, WatchArgument))
}

// ofSystemd reports whether this Agent is a service. Before systemd 232 only its
// control group says so.
func ofSystemd() bool {
	group, _ := os.ReadFile("/proc/self/cgroup")
	return os.Getenv("INVOCATION_ID") != "" || bytes.Contains(group, []byte("/remotearc-agent.service"))
}

// endScope ends what is left of a command whose watcher and Agent were both killed.
func endScope(name string) {
	if !ofSystemd() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "systemctl", "--user", "stop", scopePrefix+name+".scope").Run()
}
