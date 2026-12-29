package codingagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Coding agents that speak the Agent Client Protocol (agentclientprotocol.com):
// JSON-RPC, one message a line. This Agent knows the protocol and none of the
// programs. Which program it is, how it is started, what it is told before the
// first message, which of its questions a person answers and which of its lines
// come a word at a time are the Relay's to say, with every start
// (docs/agents-acp.zh.md), so one more program needs no new Agent. The Relay gets
// the program's own lines and reads them itself.

// ACPCapability tells the Relay that agent_session_start takes `agent: acp`.
const ACPCapability = "agent_session_acp_v1"

const (
	// acpWithin is how long such a program may take to be ready where the Relay
	// does not say. The Relay waits a little longer for the call.
	acpWithin     = 40 * time.Second
	acpWithinMost = 5 * time.Minute
	acpValueMost  = 64 << 10 // one argument or variable
	acpListMost   = 50
	acpArgsMost   = 500 // a program can take each of its rules as an argument
)

var (
	acpProgram  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	acpVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	// acpKept are the variables that say which program runs, with what code in it and
	// whom it trusts. They stay as they are on this computer.
	acpKept       = []string{"PATH", "PATHEXT", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "COMSPEC", "SYSTEMROOT", "SHELL", "ENV", "BASH_ENV", "IFS", "NODE_OPTIONS", "NODE_PATH", "NODE_EXTRA_CA_CERTS", "NODE_TLS_REJECT_UNAUTHORIZED", "PERL5LIB", "PERL5OPT", "RUBYLIB", "RUBYOPT", "JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY"}
	acpKeptBegins = []string{"LD_", "DYLD_", "PYTHON", "SSL_CERT_", "GIT_", "SSH_", "BASH_FUNC"}
	acpVersion    = regexp.MustCompile(`^\d+(?:\.\d+){0,3}$`)
)

// acpCall is something the program is told. needs is a path into its answer to
// `initialize`: without it there the call is left out.
type acpCall struct {
	Method   string         `json:"method"`
	Params   map[string]any `json:"params"`
	Needs    string         `json:"needs"`
	Optional bool           `json:"optional"` // an error is no reason to stop
	Replays  bool           `json:"replays"`  // of the way to open: it tells the old conversation first
	// Joined is, of the way to join a turn, what the answer has in it when the message
	// is in the turn. Without it, any answer but an error will do.
	Joined map[string]any `json:"joined"`
}

// acpLatest says of which updates only the newest counts: those with the same By.
// What changes in Quiet alone waits for the next that says more, or for the end of the
// turn; a Quiet of "*" is all of it.
type acpLatest struct {
	By    string   `json:"by"`
	Quiet []string `json:"quiet"`
}

// acpWords is all the Relay says about how the program is spoken to.
type acpWords struct {
	Initialize map[string]any `json:"initialize"`
	Before     []acpCall      `json:"before"`
	Open       []acpCall      `json:"open"`
	After      []acpCall      `json:"after"`
	Say        acpCall        `json:"say"`
	Cancel     acpCall        `json:"cancel"`
	// Join is how a message goes into the turn at work, for a program that can. With
	// any other, and until the turn has begun, it waits here for the next one.
	Join acpCall `json:"join"`
	// Asks are its questions for the person, each with what it is told when the turn
	// is stopped before an answer. Any other is refused at once.
	Asks map[string]any `json:"asks"`
	// Text are the updates that bring a text in pieces: "reply" or "thought".
	Text   map[string]string    `json:"text"`
	Latest map[string]acpLatest `json:"latest"`
	Drop   []string             `json:"drop"` // methods and updates nobody reads; with "*" at its end, all that begin so
	// AtLeast are versions that its answer to `initialize` must have, by their path there:
	// an older one may not understand what holds it to the person's choice.
	AtLeast map[string]string `json:"at_least"`
	Longest int               `json:"longest"` // the longest text in a line, in bytes
	Within  int               `json:"within_ms"`
}

type acpRun struct {
	Program string            `json:"program"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	LookIn  []string          `json:"look_in"`
}

// acpStart is the command for a session and how it is spoken to.
func (m *Manager) acpStart(args map[string]any, cwd string, p protocol.Policy) (*agentStart, error) {
	var run acpRun
	var words acpWords
	if err := acpRead(args["run"], &run); err != nil {
		return nil, fmt.Errorf("agent_session_start cannot read `run`: %w", err)
	}
	if err := acpRead(args["acp"], &words); err != nil {
		return nil, fmt.Errorf("agent_session_start cannot read `acp`: %w", err)
	}
	if err := words.check(); err != nil {
		return nil, err
	}
	folders, err := run.check(cwd, p)
	if err != nil {
		return nil, err
	}
	offered, err := offeredServers(args)
	if err != nil {
		return nil, err
	}
	servers, secrets := []any{}, []string{}
	for _, server := range offered {
		secrets = append(secrets, server.token)
		headers := []any{}
		for name, value := range server.headers() {
			headers = append(headers, map[string]any{"name": name, "value": value})
		}
		servers = append(servers, map[string]any{"type": "http", "name": server.as, "url": server.address, "headers": headers})
	}
	cmd := m.agentCommandIn(folders, run.Program, run.Args...)
	if cmd.Err != nil {
		return nil, acpNotStarted(cmd.Err) // before another session makes room for it
	}
	if !batchTakes(cmd.Path, run.Args) {
		return nil, acpNotStarted(errors.New("it is a batch file, which cannot take these arguments"))
	}
	for name, value := range run.Env {
		cmd.Env = withEnv(cmd, name, value)
	}
	within := time.Duration(words.Within) * time.Millisecond
	if within <= 0 {
		within = acpWithin
	}
	opened := make(chan error, 1)
	start := &agentStart{name: run.Program, cmd: cmd, opened: opened, within: min(within, acpWithinMost), failed: acpNotStarted, secrets: secrets}
	start.speaker = func(a *activity) speaker {
		return newACP(a, words, cwd, servers, opened, args["look"] == true)
	}
	return start, nil
}

// acpRead takes a value of the call over into its type.
func acpRead(value, into any) error {
	given, ok := value.(map[string]any)
	if !ok {
		return errors.New("it must be an object")
	}
	body, err := json.Marshal(given)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

func (w *acpWords) check() error {
	if w.Initialize == nil || len(w.Open) == 0 {
		return errors.New("agent_session_start needs what to say first, and a way to open a conversation")
	}
	if w.Say.Method == "" {
		w.Say.Method = "session/prompt"
	}
	if w.Cancel.Method == "" {
		w.Cancel.Method = "session/cancel"
	}
	calls := slices.Concat(w.Before, w.Open, w.After)
	if len(calls) > acpListMost {
		return fmt.Errorf("agent_session_start takes at most %d calls", acpListMost)
	}
	for _, call := range calls {
		if call.Method == "" {
			return errors.New("each call needs a method")
		}
	}
	for path, version := range w.AtLeast {
		if path == "" || !acpVersion.MatchString(version) {
			return errors.New("at_least takes versions, such as 1.20.3")
		}
	}
	for _, kind := range w.Text {
		if kind != "reply" && kind != "thought" {
			return errors.New("text is a reply or a thought")
		}
	}
	return nil
}

// check holds the program to what a command of start_process is held to. It returns
// the folders it is looked for in beside the usual ones.
func (r acpRun) check(cwd string, p protocol.Policy) (folders []string, err error) {
	if !acpProgram.MatchString(r.Program) {
		return nil, errors.New("agent_session_start needs a program's name, without a folder")
	}
	if len(r.Args) > acpArgsMost || len(r.Env) > acpListMost || len(r.LookIn) > acpListMost {
		return nil, fmt.Errorf("agent_session_start takes at most %d arguments, and %d variables or folders", acpArgsMost, acpListMost)
	}
	for _, arg := range r.Args {
		if len(arg) > acpValueMost || strings.ContainsRune(arg, 0) {
			return nil, errors.New("an argument is too long, or has a character it cannot have")
		}
	}
	for name, value := range r.Env {
		begins := func(kept string) bool { return strings.HasPrefix(name, kept) }
		if !acpVariable.MatchString(name) || slices.Contains(acpKept, name) || slices.ContainsFunc(acpKeptBegins, begins) {
			return nil, fmt.Errorf("agent_session_start does not set %q", name)
		}
		if len(value) > acpValueMost || strings.ContainsRune(value, 0) {
			return nil, fmt.Errorf("%s is too long, or has a character it cannot have", name)
		}
	}
	home, err := os.UserHomeDir()
	for _, folder := range r.LookIn {
		// Where an installer puts a program for this person, and nowhere else.
		rest, own := strings.CutPrefix(folder, "~/")
		if !own || err != nil || !filepath.IsLocal(filepath.FromSlash(rest)) {
			return nil, fmt.Errorf("look_in takes folders of the person's own, from ~/: %q", folder)
		}
		folders = append(folders, filepath.Join(home, filepath.FromSlash(rest)))
	}
	// No shell reads it, but it can be one, or start one.
	return folders, execution.AssertCommandAllowedFor(commandLine(r.Program, r.Args), cwd, p)
}

// batchTakes reports whether a program can be started with these arguments. On Windows
// npm's programs are batch files, which cmd.exe reads: there a quote, a percent sign or
// one of its own signs in an argument would be read as a part of the command.
func batchTakes(program string, args []string) bool {
	switch strings.ToLower(filepath.Ext(program)) {
	case ".cmd", ".bat":
		return !slices.ContainsFunc(args, func(arg string) bool { return strings.ContainsAny(arg, "\"%!^&|<>()\r\n") })
	}
	return true
}

// commandLine is the command as a person would type it on this computer.
func commandLine(program string, args []string) string {
	var line strings.Builder
	line.WriteString(program)
	for _, arg := range args {
		line.WriteByte(' ')
		if runtime.GOOS == "windows" {
			line.WriteString(`"` + strings.ReplaceAll(arg, `"`, `\"`) + `"`)
		} else {
			line.WriteString("'" + strings.ReplaceAll(arg, "'", `'\''`) + "'")
		}
	}
	return line.String()
}
