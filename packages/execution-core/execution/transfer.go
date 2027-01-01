package execution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// File transfers move large files through a short-lived staging object on the
// Relay (docs/file-transfer.md). A device call only starts the job: the bytes
// travel over HTTPS in the background, outside the 45 s call and the control
// connection, and the job reports its outcome to the Relay itself.

// MaxTransferBytes matches the Relay's per-transfer limit.
const MaxTransferBytes int64 = 50 * 1024 * 1024 * 1024

// TransferInfo is the Relay's view of one transfer, as the target polls it.
type TransferInfo struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	ExpiresAt string `json:"expires_at"`
}

// TransferClient reaches the Relay's device transfer API with this device's
// credential. The Agent supplies it; without one the transfer tools are hidden.
type TransferClient interface {
	Info(ctx context.Context, id string) (TransferInfo, error)
	// Download returns the staged bytes from offset to the end.
	Download(ctx context.Context, id string, offset int64) (io.ReadCloser, error)
	UploadPart(ctx context.Context, id string, part int, body io.Reader, length int64) error
	SourceComplete(ctx context.Context, id, sha256 string, size int64) error
	Report(ctx context.Context, id string, report map[string]any) error
}

// Transfer tools need a TransferClient, so a Core without one does not list them.
var transferTools = map[string]bool{"receive_file": true, "send_file": true}

// Tests shorten these.
var (
	transferPollMin      = 2 * time.Second
	transferPollMax      = 10 * time.Second
	transferRetryDelay   = 2 * time.Second
	transferRetryMax     = time.Minute
	transferWaitFallback = 6 * time.Hour
)

var transferID = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
var hexSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

type transferJobs struct {
	mu      sync.Mutex
	running map[string]bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// start runs one job per transfer id; a repeated call for a running id is a no-op.
func (c *Core) startTransferJob(id string, run func(context.Context)) bool {
	c.jobs.mu.Lock()
	defer c.jobs.mu.Unlock()
	if c.jobs.ctx == nil {
		c.jobs.ctx, c.jobs.cancel = context.WithCancel(context.Background())
		c.jobs.running = map[string]bool{}
	}
	if c.jobs.running[id] {
		return false
	}
	c.jobs.running[id] = true
	c.jobs.wg.Add(1)
	ctx := c.jobs.ctx
	go func() {
		defer func() {
			c.jobs.mu.Lock()
			delete(c.jobs.running, id)
			c.jobs.mu.Unlock()
			c.jobs.wg.Done()
		}()
		run(ctx)
	}()
	return true
}

// WaitTransfers blocks until every running transfer job has ended. Tests use it.
func (c *Core) WaitTransfers() { c.jobs.wg.Wait() }

func (c *Core) stopTransfers() {
	c.jobs.mu.Lock()
	cancel := c.jobs.cancel
	c.jobs.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type transferArgs struct {
	id        string
	size      int64
	sha256    string
	overwrite bool
}

func parseTransferArgs(args map[string]any) (transferArgs, error) {
	id, e := protocol.String(args, "transfer_id")
	if e != nil {
		return transferArgs{}, e
	}
	if !transferID.MatchString(id) {
		return transferArgs{}, errors.New("transfer_id is not a RemoteArc transfer id.")
	}
	size, ok := args["size"].(float64)
	if !ok || size < 1 || size != float64(int64(size)) || int64(size) > MaxTransferBytes {
		return transferArgs{}, errors.New("size must be a whole number of bytes from 1 to 50 GiB.")
	}
	sum := strings.ToLower(protocol.OptionalString(args, "sha256"))
	if sum != "" && !hexSHA256.MatchString(sum) {
		return transferArgs{}, errors.New("sha256 must be 64 hexadecimal characters.")
	}
	return transferArgs{id: id, size: int64(size), sha256: sum, overwrite: protocol.Bool(args, "overwrite")}, nil
}

// receiveFile checks the destination now and fetches the file in the background.
// target and note come from writePath.
func (c *Core) receiveFile(target, note string, args map[string]any, p protocol.Policy) (map[string]any, error) {
	t, e := parseTransferArgs(args)
	if e != nil {
		return nil, e
	}
	if e = checkDestination(target, t.overwrite); e != nil {
		return nil, e
	}
	started := c.startSaved(savedTransfer{Kind: "receive", ID: t.id, Path: target, Size: t.size, SHA256: t.sha256, Overwrite: t.overwrite, Policy: writePolicy(p)})
	result := map[string]any{"transfer_id": t.id, "path": target, "accepted": true, "already_running": !started}
	if note != "" {
		result["note"] = note
	}
	return result, nil
}

func checkDestination(target string, overwrite bool) error {
	s, e := os.Stat(target)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	if !s.Mode().IsRegular() {
		return errors.New("Path is not a file: " + target)
	}
	if !overwrite {
		return errors.New("FILE_EXISTS: " + target + " already exists. Nothing was changed. Pass overwrite:true to replace it, or choose another path.")
	}
	return nil
}

func failure(code, message string) map[string]any {
	return map[string]any{"status": "failed", "error_code": code, "error": message}
}

func partialPath(target, id string) string {
	return filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".ra-"+id[:8]+".part")
}

// runReceive keeps the partial file only when the Agent stopped the job, so
// the next run can continue from it.
func (c *Core) runReceive(ctx context.Context, s savedTransfer) map[string]any {
	part := partialPath(s.Path, s.ID)
	report := c.receive(ctx, s, part)
	if report["status"] != "interrupted" {
		_ = os.Remove(part)
	}
	report["path"] = s.Path
	return report
}

func (c *Core) receive(ctx context.Context, s savedTransfer, part string) map[string]any {
	info, report := c.waitForStaged(ctx, s)
	if report != nil {
		return report
	}
	expected := s.SHA256
	if expected == "" {
		expected = strings.ToLower(info.SHA256)
	}
	if !hexSHA256.MatchString(expected) || (s.SHA256 != "" && info.SHA256 != "" && !strings.EqualFold(info.SHA256, s.SHA256)) {
		return failure("TRANSFER_SHA256_MISMATCH", "The staged file's SHA-256 is missing or does not match the requested one. Nothing was written.")
	}
	if info.Size != s.Size {
		return failure("TRANSFER_SIZE_MISMATCH", "The staged file's size does not match the requested size. Nothing was written.")
	}
	if e := os.MkdirAll(filepath.Dir(s.Path), 0755); e != nil {
		return failure("TRANSFER_WRITE_FAILED", readableError(e))
	}
	deadline := transferDeadline(info, time.Now().Add(transferWaitFallback))
	sum, resumed, e := c.download(ctx, s.ID, part, s.Size, deadline)
	if e == nil && sum != expected && resumed > 0 {
		// Bytes an earlier run wrote may not have reached the disk intact
		// before it stopped, so fetch the whole file once more.
		if e = os.Truncate(part, 0); e == nil {
			sum, _, e = c.download(ctx, s.ID, part, s.Size, deadline)
		}
	}
	if e != nil {
		var disk *localWriteError
		switch {
		case ctx.Err() != nil:
			return interrupted()
		case errors.As(e, &disk):
			return failure("TRANSFER_WRITE_FAILED", readableError(disk.err))
		}
		return failure("TRANSFER_DOWNLOAD_FAILED", e.Error())
	}
	if sum != expected {
		return failure("TRANSFER_SHA256_MISMATCH", "The downloaded bytes' SHA-256 ("+sum+") does not match "+expected+". Nothing was written.")
	}
	result, e := c.commitTransfer(ctx, part, s.Path, s.Overwrite, s.Policy)
	if e != nil {
		if ctx.Err() != nil {
			return interrupted()
		}
		return failure("TRANSFER_WRITE_FAILED", e.Error())
	}
	result["status"] = "delivered"
	result["sha256"] = sum
	result["bytes"] = s.Size
	return result
}

func (c *Core) waitForStaged(ctx context.Context, s savedTransfer) (TransferInfo, map[string]any) {
	deadline := time.Now().Add(transferWaitFallback)
	delay := transferPollMin
	for {
		info, e := c.Transfers.Info(ctx, s.ID)
		switch {
		case e == nil:
			deadline = transferDeadline(info, deadline)
			if info.Status == "staged" || info.Status == "delivering" {
				return info, nil
			}
			if transferEnded(info.Status) {
				return info, skipped(info.Status)
			}
		case !transient(e):
			// The transfer is gone, or is not this computer's.
			return info, skipped("")
		}
		if time.Now().After(deadline) {
			return info, failure("TRANSFER_EXPIRED", "The file was not uploaded before the transfer expired. Nothing was written.")
		}
		select {
		case <-ctx.Done():
			return info, interrupted()
		case <-time.After(delay):
		}
		delay = min(transferPollMax, delay*2)
	}
}

// download fetches the staged bytes into part, continuing after what an
// earlier attempt or Agent run left there. It returns the SHA-256 of the
// whole file and how many bytes were already there.
func (c *Core) download(ctx context.Context, id, part string, size int64, deadline time.Time) (string, int64, error) {
	f, e := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0644)
	if e != nil {
		return "", 0, &localWriteError{e}
	}
	defer f.Close()
	hash := sha256.New()
	written, e := io.Copy(hash, io.LimitReader(f, size+1))
	if e != nil {
		return "", 0, &localWriteError{e}
	}
	if written > size {
		// Longer than this transfer: not its bytes.
		hash.Reset()
		if written, e = 0, f.Truncate(0); e == nil {
			_, e = f.Seek(0, io.SeekStart)
		}
		if e != nil {
			return "", 0, &localWriteError{e}
		}
	}
	resumed := written
	retry := retrier{ctx: ctx, deadline: deadline}
	for written < size {
		body, err := c.Transfers.Download(ctx, id, written)
		if err == nil {
			var n int64
			n, err = io.Copy(io.MultiWriter(diskWriter{f}, hash), io.LimitReader(body, size-written+1))
			body.Close()
			written += n
			if written > size {
				return "", resumed, errors.New("RemoteArc sent more bytes than the transfer's size.")
			}
			if n > 0 {
				retry.progress()
			}
			if err == nil && written < size {
				err = fmt.Errorf("download ended after %d of %d bytes", written, size)
			}
		}
		if err == nil {
			break
		}
		if err = retry.wait(err); err != nil {
			return "", resumed, err
		}
	}
	if config.FileDurability() == "durable" {
		if e = f.Sync(); e != nil {
			return "", resumed, &localWriteError{e}
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), resumed, nil
}

// commitTransfer moves a verified file into place under the file-change lock,
// with an Undo snapshot when this device keeps Undo.
func (c *Core) commitTransfer(ctx context.Context, part, target string, overwrite bool, p protocol.Policy) (map[string]any, error) {
	release, e := c.acquireMutation(ctx)
	if e != nil {
		return nil, e
	}
	defer release()
	c.changes(target)
	// The path may have changed while the bytes were downloading (a new file,
	// or a folder swapped for a link elsewhere), so check it again.
	checked, e := policy.Enforce(target, p, true)
	if e != nil {
		return nil, e
	}
	// The name on disk: another program may have made the file meanwhile, and
	// a transfer an earlier release saved has a lower-case path on Windows.
	target = policy.Respell(target, checked)
	if e = checkDestination(target, overwrite); e != nil {
		return nil, e
	}
	var snap *snapshot
	if protocol.Enabled(p.UndoEnabled) {
		if snap, e = createSnapshot("receive_file", target); e != nil {
			return nil, e
		}
	}
	if e = replaceWithRetry(part, target); e != nil {
		discardUnchangedSnapshot(snap)
		return nil, e
	}
	if e = config.SyncDirectory(filepath.Dir(target)); e != nil {
		return nil, e
	}
	available := finalizeSnapshot(snap)
	result := map[string]any{"undo_available": available, "undo_storage": nil}
	if available {
		result["undo_storage"] = "local-device-only"
	}
	return result, nil
}

func replaceWithRetry(from, to string) error {
	var e error
	for delay := 10 * time.Millisecond; delay <= 640*time.Millisecond; delay *= 2 {
		if e = os.Rename(from, to); e == nil {
			return nil
		}
		time.Sleep(delay)
	}
	return e
}
