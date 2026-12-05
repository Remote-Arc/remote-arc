package codingagent

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// An extra signed-in account's name, as the Relay checks it (PROFILE_NAME in
// apps/relay/src/agents/agent-account-env.ts); "default" is Claude Code's own folder.
var accountName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// AccountCapability tells the Relay this Agent starts a session in the account it names.
const AccountCapability = "agent_session_account_v1"

// accountDir is the folder of an extra Claude Code account, which CLAUDE_CONFIG_DIR
// points at (docs/agent-accounts-adr.md). The Agent builds the path itself from
// the checked name, so the Relay never names a folder on this computer.
func accountDir(account string) (string, error) {
	if !accountName.MatchString(account) || account == "default" {
		return "", errors.New("agent_session_start needs an account name of lowercase letters, digits and dashes")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".remote-arc", "accounts", "claude", account)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// withEnv returns the command's environment with key set to value, replacing any value it had.
func withEnv(cmd *exec.Cmd, key, value string) []string {
	base := cmd.Env
	if base == nil {
		base = os.Environ()
	}
	out := make([]string, 0, len(base)+1)
	for _, item := range base {
		if !strings.HasPrefix(item, key+"=") {
			out = append(out, item)
		}
	}
	return append(out, key+"="+value)
}
