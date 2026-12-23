package protocol

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type BrowserAuth struct {
	OTP     bool     `json:"otp"`
	Captcha bool     `json:"captcha"`
	Origins []string `json:"origins"`
	Mailbox string   `json:"mailbox"`
}

// KeepDeleted is the owner's choice of which files stay on this computer for a
// week after a command deletes them.
type KeepDeleted struct {
	Enabled   bool     `json:"enabled"`
	Documents bool     `json:"documents"`
	Media     bool     `json:"media"`
	Code      bool     `json:"code"`
	Folders   []string `json:"folders"`
	// Unattended: a routine's command. No AI reads an answer before it runs.
	Unattended bool `json:"unattended,omitempty"`
}

type Policy struct {
	BrowserAuth           BrowserAuth `json:"browserAuth,omitempty"`
	RunnerAttentionMode   string      `json:"runnerAttentionMode,omitempty"`
	BrowserRunnerEnabled  bool        `json:"browserRunnerEnabled,omitempty"`
	WorkspaceRoots        []string    `json:"workspaceRoots,omitempty"`
	TaskWorkspaceRoot     string      `json:"taskWorkspaceRoot,omitempty"`
	ProtectSensitivePaths *bool       `json:"protectSensitivePaths,omitempty"`
	SensitivePaths        []string    `json:"sensitivePaths,omitempty"`
	SensitiveAllowPaths   []string    `json:"sensitiveAllowPaths,omitempty"`
	UndoEnabled           *bool       `json:"undoEnabled,omitempty"`
	// KeepDeleted comes with start_process. Absent, as from an older Relay, means
	// that nothing a command deletes is kept.
	KeepDeleted *KeepDeleted `json:"keepDeleted,omitempty"`
	// AllowPowerCommands is the owner's per-computer choice, made in the Dashboard,
	// to let start_process shut down or restart this computer. Absent means off.
	AllowPowerCommands bool `json:"allowPowerCommands,omitempty"`
	// BackgroundTaskLimit is how many background tasks this computer may run
	// now under the account's plan, after those on its other computers. The
	// Relay sends it with start_process; 0 means no limit applies.
	BackgroundTaskLimit int `json:"backgroundTaskLimit,omitempty"`
	// DesktopControlEnabled is the owner's per-computer choice to let AI see
	// the screen and use the mouse and keyboard. Absent means off.
	DesktopControlEnabled bool `json:"desktopControlEnabled,omitempty"`
	// OwnerUnlock marks the owner's own request, from Live Desktop in the
	// Dashboard, to unlock this computer's screen. The Relay sets it only on
	// that route; no AI's call carries it.
	OwnerUnlock bool `json:"ownerUnlock,omitempty"`
	// ApprovedCwd is the one folder the owner allowed a single start_process
	// call to run in, outside the trusted folders. The Relay sends it with
	// that call only; start_process runs nowhere else (execution/core.go).
	ApprovedCwd string `json:"approvedCwd,omitempty"`
}

func Normalize(p Policy) Policy {
	clean := func(roots []string) []string {
		out := []string{}
		seen := map[string]bool{}
		for _, root := range roots {
			if strings.TrimSpace(root) != "" && !seen[root] {
				seen[root] = true
				out = append(out, root)
				if len(out) == 32 {
					break
				}
			}
		}
		return out
	}
	p.WorkspaceRoots = clean(p.WorkspaceRoots)
	p.SensitivePaths = clean(p.SensitivePaths)
	p.SensitiveAllowPaths = clean(p.SensitiveAllowPaths)
	if strings.TrimSpace(p.TaskWorkspaceRoot) == "" {
		p.TaskWorkspaceRoot = ""
	}
	if strings.TrimSpace(p.ApprovedCwd) == "" {
		p.ApprovedCwd = ""
	}
	return p
}

type Call struct {
	ExpiresAt string         `json:"expires_at,omitempty"`
	Type      string         `json:"type"`
	ID        string         `json:"id"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	Policy    Policy         `json:"policy"`
}
type Text struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type Result struct {
	Content []Text `json:"content"`
	IsError bool   `json:"isError,omitempty"`
}

func TextResult(value any) Result {
	s, ok := value.(string)
	if !ok {
		b, _ := json.MarshalIndent(value, "", "  ")
		s = string(b)
	}
	return Result{Content: []Text{{Type: "text", Text: s}}}
}
func String(args map[string]any, key string) (string, error) {
	s, ok := args[key].(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string.", key)
	}
	return s, nil
}
func OptionalString(args map[string]any, key string) string { s, _ := args[key].(string); return s }
func Number(args map[string]any, key string, fallback int) int {
	f, ok := args[key].(float64)
	if ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int(f)
	}
	if n, ok := args[key].(int); ok {
		return n
	}
	return fallback
}
func Integer(args map[string]any, key string, fallback, minimum, maximum int) (int, error) {
	v, present := args[key]
	if !present {
		return fallback, nil
	}
	f, ok := v.(float64)
	if n, integer := v.(int); integer {
		f = float64(n)
		ok = true
	}
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f || f < float64(minimum) || f > float64(maximum) {
		return 0, fmt.Errorf("%s must be an integer between %d and %d.", key, minimum, maximum)
	}
	return int(f), nil
}
func Bool(args map[string]any, key string) bool { b, _ := args[key].(bool); return b }
func Enabled(value *bool) bool                  { return value == nil || *value }
func Platform(value string) string {
	if value == "windows" {
		return "win32"
	}
	return value
}
