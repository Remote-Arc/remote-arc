package codingagent

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os/exec"
	"strings"
)

// acpFailure is why a program that speaks the Agent Client Protocol could not be
// opened. What it means, that nobody signed in there or that it is too old, is the
// Relay's to say: it knows the program.
type acpFailure struct {
	// Step is where it stopped: find (it is not installed), start, initialize, version
	// (it is too old), before, open or after.
	Step        string          `json:"step"`
	Method      string          `json:"method,omitempty"`
	Code        int             `json:"code,omitempty"` // of JSON-RPC
	Message     string          `json:"message"`
	Data        json.RawMessage `json:"data,omitempty"`
	AuthMethods json.RawMessage `json:"auth_methods,omitempty"`
	Version     string          `json:"version,omitempty"` // which it is, where it is too old
	ExitCode    *int            `json:"exit_code,omitempty"`
	Stderr      string          `json:"stderr,omitempty"`
}

func (f *acpFailure) Error() string { return "AGENT_SESSION_ACP: " + string(plainJSON(f)) }

const acpDataMost = 4 << 10

// withoutSecrets takes the keys of the Relay's servers out of what a program says of its
// own trouble, which can be all that it was given.
func (s *session) withoutSecrets(text string) string {
	for _, secret := range s.secrets {
		text = strings.ReplaceAll(text, secret, "[key]")
	}
	return text
}

// acpNotStarted is the failure of a program that did not run at all.
func acpNotStarted(err error) error {
	step := "start"
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		step = "find"
	}
	return &acpFailure{Step: step, Message: err.Error()}
}

// refused is the failure of one that ran, with what this Agent knows of it. The
// session is locked.
func (c *acp) refused(err error, s *session) error {
	var failure *acpFailure
	if !errors.As(err, &failure) {
		failure = &acpFailure{Step: c.now.name, Method: c.now.call.Method, Message: err.Error()}
	}
	if len(c.auth) <= acpDataMost && string(c.auth) != "null" {
		failure.AuthMethods = c.auth
	}
	if len(failure.Data) > acpDataMost {
		failure.Data = nil
	}
	if s.exited {
		failure.ExitCode = &s.exitCode
	}
	failure.Stderr = s.stderr
	failure.Message = s.withoutSecrets(failure.Message)
	failure.Data = json.RawMessage(s.withoutSecrets(string(failure.Data)))
	return failure
}
