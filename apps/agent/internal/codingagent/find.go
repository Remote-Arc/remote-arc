package codingagent

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// A background Agent often runs with a shorter PATH than the person's terminal
// (systemd user units, launchd, the Windows Run key). So a coding agent is
// looked for in the folders its own installer and npm use, and started with
// those folders on its PATH: Codex from npm is a script that needs Node.js,
// which lies in one of them too. They are the folders the Relay's own checks
// and one-off turns use, in the same order (agent-path.ts), so what was checked
// is what runs here.

// searchFolders lists where programs are looked for: the usual folders, then PATH.
func searchFolders() []string {
	usual, last := agentFolders()
	folders := append(usual, filepath.SplitList(os.Getenv("PATH"))...)
	return append(folders, last...)
}

// agentFolders returns the installers' folders, and those used only when PATH has nothing.
func agentFolders() (usual, last []string) {
	home, _ := os.UserHomeDir()
	under := func(base string, parts ...string) {
		if base != "" {
			usual = append(usual, filepath.Join(append([]string{base}, parts...)...))
		}
	}
	if runtime.GOOS == "windows" {
		local, roaming := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
		under(home, ".local", "bin")
		under(local, "agy", "bin")
		under(roaming, "npm")
		under(home, "AppData", "Roaming", "npm")
		under(local, "Programs", "nodejs")
		under(local, "RemoteArc", "node")
		if local != "" {
			last = codexAppFolders(local)
		}
		return usual, last
	}
	under(home, ".local", "bin")
	under(home, ".claude", "local")
	under(home, ".npm-global", "bin")
	under(home, ".bun", "bin")
	usual = append(usual, "/opt/homebrew/bin", "/usr/local/bin")
	under(home, ".remote-arc", "node", "bin") // the Node.js RemoteArc installs (agent-node.ts)
	if home != "" {
		// Node versions installed with nvm, newest name first.
		versions, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
		sort.Sort(sort.Reverse(sort.StringSlice(versions)))
		usual = append(usual, versions...)
	}
	return usual, nil
}

// codexAppFolders are the folders the Codex desktop app for Windows keeps its
// own codex.exe in, one for each build, the newest first.
func codexAppFolders(local string) []string {
	found, _ := filepath.Glob(filepath.Join(local, "OpenAI", "Codex", "bin", "*", "codex.exe"))
	when := map[string]int64{}
	for i, file := range found {
		found[i] = filepath.Dir(file)
		if info, err := os.Stat(found[i]); err == nil {
			when[found[i]] = info.ModTime().UnixNano()
		}
	}
	sort.SliceStable(found, func(a, b int) bool { return when[found[a]] > when[found[b]] })
	return found
}

// findAgent returns the program to start for a coding agent. Unfound, it
// returns the name itself, and starting it reports that the agent is not
// installed.
func findAgent(name string) string { return findIn(searchFolders(), name) }

func findIn(folders []string, name string) string {
	for _, folder := range folders {
		if !filepath.IsAbs(folder) {
			continue // never a program from the folder it is started in
		}
		if path, err := exec.LookPath(filepath.Join(folder, name)); err == nil {
			return path
		}
	}
	return name
}

// agentCommand is a coding agent's command, with the folders it was looked for in on its PATH.
func (m *Manager) agentCommand(name string, args ...string) *exec.Cmd {
	return m.agentCommandIn(nil, name, args...)
}

// agentCommandIn looks in more folders, before those.
func (m *Manager) agentCommandIn(more []string, name string, args ...string) *exec.Cmd {
	folders := append(more, searchFolders()...)
	cmd := m.Command(findIn(folders, name), args...)
	cmd.Env = withEnv(cmd, "PATH", strings.Join(folders, string(os.PathListSeparator)))
	return cmd
}
