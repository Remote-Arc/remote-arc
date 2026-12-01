package execution

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// A transfer outlives the Agent run that started it. Each job keeps a small
// record in ~/.remotearc/transfers until it ends, so the next run (after an
// update, a stop or a crash) carries on: a download continues from the
// hidden partial file beside the target, and an upload sends only the parts
// the Relay has not accepted yet. Within a run, requests keep retrying
// through network loss (a computer asleep, Wi-Fi gone) until the transfer
// expires; a refusal from the Relay ends the job at once.

// savedTransfer is everything a job needs to start again in a new run.
type savedTransfer struct {
	Kind      string `json:"kind"` // "receive" or "send"
	ID        string `json:"id"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256,omitempty"`
	Overwrite bool   `json:"overwrite,omitempty"`
	// Policy is the write policy accepted with receive_file. The final write
	// checks the path against it again, as it does within one run.
	Policy protocol.Policy `json:"policy,omitempty"`
	// PartSize, Revision and Parts describe a send: the source file as it was
	// accepted, and the parts the Relay has already stored.
	PartSize int64  `json:"part_size,omitempty"`
	Revision string `json:"revision,omitempty"`
	Parts    []int  `json:"parts,omitempty"`
}

func transferJobDir() string { return filepath.Join(config.Dir(), "transfers") }

func transferJobFile(id string) string { return filepath.Join(transferJobDir(), id+".json") }

func saveTransfer(s savedTransfer) error {
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	return config.AtomicWrite(transferJobFile(s.ID), b, 0600)
}

func forgetTransfer(id string) { _ = os.Remove(transferJobFile(id)) }

// writePolicy keeps only what the final write checks: write locations,
// sensitive paths and Undo.
func writePolicy(p protocol.Policy) protocol.Policy {
	return protocol.Policy{
		WorkspaceRoots:        p.WorkspaceRoots,
		TaskWorkspaceRoot:     p.TaskWorkspaceRoot,
		ProtectSensitivePaths: p.ProtectSensitivePaths,
		SensitivePaths:        p.SensitivePaths,
		SensitiveAllowPaths:   p.SensitiveAllowPaths,
		UndoEnabled:           p.UndoEnabled,
	}
}

// startSaved records the job, then runs it in the background. A job the
// Agent stopped keeps its record and reports nothing; any other outcome
// removes the record and goes to the Relay.
func (c *Core) startSaved(s savedTransfer) bool {
	return c.startTransferJob(s.ID, func(ctx context.Context) {
		// Without a record the job still runs; it just cannot resume.
		_ = saveTransfer(s)
		var report map[string]any
		if s.Kind == "receive" {
			report = c.runReceive(ctx, s)
		} else {
			report = c.runSend(ctx, s)
		}
		if report["status"] == "interrupted" {
			return
		}
		forgetTransfer(s.ID)
		if report != nil {
			_ = c.Transfers.Report(context.Background(), s.ID, report)
		}
	})
}

// ResumeTransfers starts again the transfer jobs an earlier Agent run left
// unfinished, and returns how many it started.
func (c *Core) ResumeTransfers() int {
	if c.Transfers == nil {
		return 0
	}
	entries, e := os.ReadDir(transferJobDir())
	if e != nil {
		return 0
	}
	started := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		path := filepath.Join(transferJobDir(), name)
		b, e := os.ReadFile(path)
		var s savedTransfer
		if e != nil || json.Unmarshal(b, &s) != nil || !s.valid() || name != s.ID+".json" {
			_ = os.Remove(path)
			continue
		}
		if c.startSaved(s) {
			started++
		}
	}
	return started
}

func (s savedTransfer) valid() bool {
	if !transferID.MatchString(s.ID) || s.Path == "" || s.Size < 1 || s.Size > MaxTransferBytes {
		return false
	}
	switch s.Kind {
	case "receive":
		return s.SHA256 == "" || hexSHA256.MatchString(s.SHA256)
	case "send":
		return s.PartSize >= 5*1024*1024 && s.PartSize <= 64*1024*1024 && s.Revision != ""
	}
	return false
}

func interrupted() map[string]any { return map[string]any{"status": "interrupted"} }

// skipped means the Relay already holds the outcome, or no longer knows the
// transfer, so there is nothing to report.
func skipped(relayStatus string) map[string]any {
	return map[string]any{"status": "skipped", "relay_status": relayStatus}
}

func transferEnded(status string) bool {
	switch status {
	case "failed", "expired", "delivered", "cancelled":
		return true
	}
	return false
}

// transferDeadline is the transfer's expiry, or fallback when the Relay did not say.
func transferDeadline(info TransferInfo, fallback time.Time) time.Time {
	if at, e := time.Parse(time.RFC3339Nano, info.ExpiresAt); e == nil {
		return at
	}
	return fallback
}

// TransferStatusError is the Relay refusing or failing a transfer request.
type TransferStatusError struct {
	Status  int
	Message string
}

func (e *TransferStatusError) Error() string {
	return fmt.Sprintf("Remote Arc returned HTTP %d for the transfer: %s", e.Status, e.Message)
}

// localWriteError is a failure to write the partial file on this computer,
// such as a full disk, which waiting does not fix.
type localWriteError struct{ err error }

func (e *localWriteError) Error() string { return e.err.Error() }
func (e *localWriteError) Unwrap() error { return e.err }

type diskWriter struct{ w io.Writer }

func (d diskWriter) Write(p []byte) (int, error) {
	n, e := d.w.Write(p)
	if e != nil {
		e = &localWriteError{e}
	}
	return n, e
}

// transient reports whether waiting and asking again may succeed: a lost
// connection or a Relay that is briefly unavailable, not a refusal.
func transient(err error) bool {
	var refused *TransferStatusError
	if errors.As(err, &refused) {
		return refused.Status >= 500 || refused.Status == 408 || refused.Status == 429
	}
	var disk *localWriteError
	return !errors.As(err, &disk)
}

// retrier waits between attempts with a growing delay, starting over after
// progress, until the transfer's deadline.
type retrier struct {
	ctx      context.Context
	deadline time.Time
	delay    time.Duration
}

func (r *retrier) progress() { r.delay = 0 }

// wait returns nil once it is time to try again, or the error to give up with.
func (r *retrier) wait(err error) error {
	if r.ctx.Err() != nil {
		return r.ctx.Err()
	}
	if !transient(err) {
		return err
	}
	r.delay = min(transferRetryMax, max(transferRetryDelay, r.delay*2))
	if time.Now().Add(r.delay).After(r.deadline) {
		return err
	}
	select {
	case <-r.ctx.Done():
		return r.ctx.Err()
	case <-time.After(r.delay):
		return nil
	}
}
