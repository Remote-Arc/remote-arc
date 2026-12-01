package execution

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The sending side of a transfer: the source computer uploads the file's
// parts into the Relay's staging object and reports its SHA-256.

// transferUploaders is how many parts a sending Agent uploads at once. Each
// streams from the file, so memory does not grow with it. Tests change it.
var transferUploaders = 4

// sendFile checks the source now and uploads it in the background.
// source has already passed policy.Enforce for a read.
func (c *Core) sendFile(source string, args map[string]any) (map[string]any, error) {
	t, e := parseTransferArgs(args)
	if e != nil {
		return nil, e
	}
	partSize, e := protocol.Integer(args, "part_size", 32*1024*1024, 5*1024*1024, 64*1024*1024)
	if e != nil {
		return nil, e
	}
	s, e := os.Stat(source)
	if e != nil {
		return nil, e
	}
	if !s.Mode().IsRegular() {
		return nil, errors.New("Path is not a file: " + source)
	}
	if s.Size() != t.size {
		return nil, fmt.Errorf("FILE_CHANGED_DURING_READ: %s is now %d bytes, not %d. Start the copy again.", source, s.Size(), t.size)
	}
	started := c.startSaved(savedTransfer{Kind: "send", ID: t.id, Path: source, Size: s.Size(), PartSize: int64(partSize), Revision: fileRevision(s)})
	return map[string]any{"transfer_id": t.id, "path": source, "size": s.Size(), "accepted": true, "already_running": !started}, nil
}

func sourceChanged() map[string]any {
	return failure("FILE_CHANGED_DURING_READ", "The source file changed while it was being copied. Start the copy again.")
}

// sendRecord saves a send's progress as parts finish and the SHA-256 is
// ready, which happen on several goroutines.
type sendRecord struct {
	mu sync.Mutex
	s  savedTransfer
}

func (r *sendRecord) update(change func(*savedTransfer)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.s)
	_ = saveTransfer(r.s)
}

func (r *sendRecord) get() savedTransfer {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.s
	s.Parts = slices.Clone(s.Parts)
	return s
}

// runSend returns a failure report, nil once the Relay has the whole file,
// or interrupted when the Agent stopped it. The SHA-256 is read while the
// parts upload. A resumed send skips the parts the Relay already stored and
// a SHA-256 an earlier run already computed.
func (c *Core) runSend(ctx context.Context, s savedTransfer) map[string]any {
	deadline := time.Now().Add(transferWaitFallback)
	if info, e := c.Transfers.Info(ctx, s.ID); e == nil {
		if transferEnded(info.Status) {
			return skipped(info.Status)
		}
		deadline = transferDeadline(info, deadline)
	} else if !transient(e) {
		return skipped("")
	}
	if before, e := os.Stat(s.Path); e != nil || fileRevision(before) != s.Revision {
		return sourceChanged()
	}
	f, e := os.Open(s.Path)
	if e != nil {
		return failure("TRANSFER_SOURCE_READ_FAILED", readableError(e))
	}
	defer f.Close()
	rec := &sendRecord{s: s}
	hashed := make(chan error, 1)
	hashCtx, stopHash := context.WithCancel(ctx)
	var hashing sync.WaitGroup
	// On an early return the hash stops, and is not saved after the job ends.
	defer hashing.Wait()
	defer stopHash()
	if s.SHA256 != "" {
		hashed <- nil
	} else {
		hashing.Add(1)
		go func() {
			defer hashing.Done()
			sum, e := hashSource(hashCtx, s.Path)
			if e == nil {
				rec.update(func(s *savedTransfer) { s.SHA256 = sum })
			}
			hashed <- e
		}()
	}
	if e = c.uploadParts(ctx, f, rec, deadline); e != nil {
		if ctx.Err() != nil {
			return interrupted()
		}
		return failure("TRANSFER_UPLOAD_FAILED", e.Error())
	}
	if e = <-hashed; e != nil {
		if ctx.Err() != nil {
			return interrupted()
		}
		return failure("TRANSFER_SOURCE_READ_FAILED", readableError(e))
	}
	if after, e := os.Stat(s.Path); e != nil || fileRevision(after) != s.Revision {
		return sourceChanged()
	}
	s = rec.get()
	retry := retrier{ctx: ctx, deadline: deadline}
	for {
		e = c.Transfers.SourceComplete(ctx, s.ID, s.SHA256, s.Size)
		if e == nil {
			return nil
		}
		if e = retry.wait(e); e != nil {
			if ctx.Err() != nil {
				return interrupted()
			}
			return failure("TRANSFER_UPLOAD_FAILED", e.Error())
		}
	}
}

// uploadParts sends the parts the Relay does not have yet, transferUploaders
// at a time. The first part that fails for good stops the others.
func (c *Core) uploadParts(ctx context.Context, f *os.File, rec *sendRecord, deadline time.Time) error {
	s := rec.get()
	stored := map[int]bool{}
	for _, part := range s.Parts {
		stored[part] = true
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	parts := make(chan int)
	var failed error
	var once sync.Once
	var workers sync.WaitGroup
	for range transferUploaders {
		workers.Add(1)
		go func() {
			defer workers.Done()
			retry := retrier{ctx: ctx, deadline: deadline}
			for part := range parts {
				if e := c.uploadPart(ctx, &retry, f, s, part); e != nil {
					once.Do(func() { failed = e; cancel() })
					continue
				}
				rec.update(func(s *savedTransfer) { s.Parts = append(s.Parts, part) })
			}
		}()
	}
feed:
	for part, offset := 1, int64(0); offset < s.Size; part, offset = part+1, offset+s.PartSize {
		if stored[part] {
			continue
		}
		select {
		case parts <- part:
		case <-ctx.Done():
			break feed
		}
	}
	close(parts)
	workers.Wait()
	if failed != nil {
		return failed
	}
	return ctx.Err()
}

func (c *Core) uploadPart(ctx context.Context, retry *retrier, f *os.File, s savedTransfer, part int) error {
	offset := int64(part-1) * s.PartSize
	length := min(s.PartSize, s.Size-offset)
	for {
		e := c.Transfers.UploadPart(ctx, s.ID, part, io.NewSectionReader(f, offset, length), length)
		if e == nil {
			retry.progress()
			return nil
		}
		if e = retry.wait(e); e != nil {
			return e
		}
	}
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	return c.r.Read(p)
}

// hashSource is hashFile that stops when ctx ends.
func hashSource(ctx context.Context, path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, contextReader{ctx, f}); e != nil {
		return "", e
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
