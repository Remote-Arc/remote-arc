package codingagent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// A message for a Claude cloud session that the person follows in RemoteArc. The
// Agent gives it to the session with the Claude Code that is signed in on this
// computer (`claude -p --cloud <session>`), so the person's Claude sign-in never
// leaves it. Each attempt has an id from the Relay, and an attempt that was started
// once is never started again, even after the Agent restarts: asking twice cannot
// give Claude the same message twice. Whether Claude got it is what the session
// itself shows the Relay; here it is only said what this computer could tell.

// CloudCapability tells the Relay this Agent gives messages to cloud sessions.
const CloudCapability = "agent_session_cloud_v1"

const (
	cloudSendTool = "agent_session_cloud_send"
	// The longest message, as the Relay allows it (CLOUD_MESSAGE_LIMIT).
	maxCloudMessage = 20_000
	// The attempts remembered, newest kept.
	cloudKept = 500
	// How long the signed-in account is believed.
	accountFresh = 5 * time.Minute
)

// Claude Code hands the message over and ends in a second or two; after this long it is not
// known whether it did. A variable for the tests.
var cloudWatch = 20 * time.Second

var (
	cloudSession = regexp.MustCompile(`^session_[A-Za-z0-9]{12,64}$`)
	cloudAttempt = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}#[0-9]{1,4}$`)
	// What Claude Code says when its sign-in is missing; checked by hand, see the plan.
	// What Claude Code said when this computer has no claude.ai sign-in, as seen: with an
	// empty configuration, and with a sign-in that ran out. Any other refusal is
	// claude_error until its words are known.
	signedOut = regexp.MustCompile(`(?i)unable to get organization uuid|session expired\. please run /login`)
)

type cloudSent struct {
	Outcome string `json:"outcome"`
	At      string `json:"at"`
}

type cloudState struct {
	mu       sync.Mutex
	loaded   bool
	sent     map[string]cloudSent
	order    []string
	account  *string
	accounts time.Time
}

var clouds cloudState

// cloudFile is where started attempts are kept: beside the Agent's own settings.
func cloudFile() string {
	home := os.Getenv("REMOTEARC_HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".remotearc", "cloud-sends.json")
}

func (s *cloudState) load() {
	if s.loaded {
		return
	}
	s.loaded, s.sent = true, map[string]cloudSent{}
	data, err := os.ReadFile(cloudFile())
	if err != nil {
		return
	}
	var kept struct {
		Order []string             `json:"order"`
		Sent  map[string]cloudSent `json:"sent"`
	}
	if json.Unmarshal(data, &kept) == nil && kept.Sent != nil {
		s.sent, s.order = kept.Sent, kept.Order
	}
}

func (s *cloudState) save() {
	for len(s.order) > cloudKept {
		delete(s.sent, s.order[0])
		s.order = s.order[1:]
	}
	data, _ := json.Marshal(map[string]any{"order": s.order, "sent": s.sent})
	file := cloudFile()
	if os.MkdirAll(filepath.Dir(file), 0o700) == nil {
		temp := file + ".tmp"
		if os.WriteFile(temp, data, 0o600) == nil {
			_ = os.Rename(temp, file)
		}
	}
}

// claim records the attempt before anything runs; false where it was started before.
func (s *cloudState) claim(id string, now time.Time) (cloudSent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if was, ok := s.sent[id]; ok {
		return was, false
	}
	s.sent[id] = cloudSent{Outcome: "started", At: now.UTC().Format(time.RFC3339)}
	s.order = append(s.order, id)
	s.save()
	return cloudSent{}, true
}

func (s *cloudState) settle(id, outcome string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if was, ok := s.sent[id]; ok {
		was.Outcome = outcome
		s.sent[id] = was
		s.save()
	}
}

func (m *Manager) cloudSend(args map[string]any) (any, error) {
	id, session, text := str(args, "id"), str(args, "session"), str(args, "text")
	if !cloudAttempt.MatchString(id) || !cloudSession.MatchString(session) {
		return nil, errors.New("agent_session_cloud_send needs an attempt id and a session_… id")
	}
	// Counted as the Relay counts a message: in UTF-16 code units, not bytes.
	if strings.TrimSpace(text) == "" || len(utf16.Encode([]rune(text))) > maxCloudMessage {
		return nil, fmt.Errorf("the message must be 1 to %d characters", maxCloudMessage)
	}
	account := m.claudeAccount()
	if was, fresh := clouds.claim(id, m.Now()); !fresh {
		outcome := was.Outcome
		if outcome == "started" || outcome == "given" {
			outcome = "already"
		}
		return map[string]any{"outcome": outcome, "account": account}, nil
	}
	outcome := m.giveToCloud(session, text)
	clouds.settle(id, outcome)
	return map[string]any{"outcome": outcome, "account": account}, nil
}

// giveToCloud runs Claude Code, which hands the message to the session and ends at once
// with {ok, session_id, url}. ok is "given"; a refusal says why from what it printed;
// "unknown" where it did not end in time, so the person decides whether to send again.
func (m *Manager) giveToCloud(session, text string) string {
	cmd := m.agentCommand("claude", "-p", "--cloud", session, "--output-format", "json")
	cmd.Stdin = strings.NewReader(text)
	var out, said lockedBuffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Start(); err != nil {
		return "no_claude"
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		var answer struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(firstLine(out.String())), &answer) == nil {
			if answer.OK && err == nil {
				return "given"
			}
			return refusal(answer.Error)
		}
		return refusal(said.String())
	case <-time.After(cloudWatch):
		_ = cmd.Process.Kill()
		return "unknown"
	}
}

// refusal names why Claude Code would not take it, from what it printed.
func refusal(said string) string {
	if signedOut.MatchString(said) {
		return "no_claude"
	}
	return "claude_error"
}

// claudeAccount is how this computer's Claude Code names its account, or nil.
func (m *Manager) claudeAccount() *string {
	clouds.mu.Lock()
	if !clouds.accounts.IsZero() && m.Now().Sub(clouds.accounts) < accountFresh {
		defer clouds.mu.Unlock()
		return clouds.account
	}
	clouds.mu.Unlock()
	var found *string
	cmd := m.agentCommand("claude", "auth", "status", "--json")
	if data, err := outputWithin(cmd, 10*time.Second); err == nil {
		var status map[string]any
		if json.Unmarshal(data, &status) == nil {
			for _, key := range []string{"email", "accountEmail", "account", "orgName"} {
				if value, ok := status[key].(string); ok && value != "" {
					found = &value
					break
				}
			}
		}
	}
	clouds.mu.Lock()
	clouds.account, clouds.accounts = found, m.Now()
	clouds.mu.Unlock()
	return found
}

func outputWithin(cmd *exec.Cmd, limit time.Duration) ([]byte, error) {
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return out.Bytes(), err
	case <-time.After(limit):
		_ = cmd.Process.Kill()
		return nil, errors.New("claude auth status did not answer")
	}
}

// lockedBuffer keeps at most 8 KB of what a command printed, from two pipes at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := 8<<10 - b.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		b.buf.Write(p[:room])
	}
	return len(p), nil
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// firstLine is the JSON Claude Code prints first; it may print an error line after it.
func firstLine(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return line
}
