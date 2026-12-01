package execution

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func waitClosed(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal("the transfer never reached the stall")
	}
}

func gone(t *testing.T, path, what string) {
	t.Helper()
	if _, e := os.Stat(path); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("%s left behind: %v", what, e)
	}
}

func TestReceiveContinuesAfterTheAgentRestarts(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := bytes.Repeat([]byte("frame-"), 200000) // 1.2 MB
	root := filepath.Join(dir, "films")
	target := filepath.Join(root, "film.mp4")
	part := partialPath(target, "transfer-1")

	relay := staged(data)
	relay.stallAfter, relay.stalled = 300000, make(chan struct{})
	first := New("full")
	first.Transfers = relay
	call(t, first, "receive_file", receiveArgs(target, data), protocol.Policy{WorkspaceRoots: []string{root}})
	waitClosed(t, relay.stalled)
	first.Close() // The Agent stops for an update or a restart.
	first.WaitTransfers()
	if len(relay.reports) != 0 {
		t.Fatalf("a job the Agent stopped reported %v", relay.reports)
	}
	if s, e := os.Stat(part); e != nil || s.Size() != 300000 {
		t.Fatalf("partial file not kept: %v", e)
	}
	if _, e := os.Stat(transferJobFile("transfer-1")); e != nil {
		t.Fatalf("job record not kept: %v", e)
	}

	second := New("full")
	defer second.Close()
	second.Transfers = relay
	if n := second.ResumeTransfers(); n != 1 {
		t.Fatalf("resumed %d jobs", n)
	}
	second.WaitTransfers()
	// The report names the path as policy resolved it (lower case on Windows,
	// /private/var on macOS), so compare its name; the bytes are checked below.
	if r := relay.last(t); r["status"] != "delivered" || filepath.Base(r["path"].(string)) != "film.mp4" || r["sha256"] != hexSum(data) {
		t.Fatalf("report %v", r)
	}
	if got, _ := os.ReadFile(target); !bytes.Equal(got, data) {
		t.Fatal("written bytes differ")
	}
	if !slices.Equal(relay.downloads, []int64{0, 300000}) {
		t.Fatalf("the new run did not continue from the partial file: %v", relay.downloads)
	}
	gone(t, part, "partial file")
	gone(t, transferJobFile("transfer-1"), "job record")
}

// Bytes an earlier run wrote can be lost in a crash; the SHA-256 catches it
// and the whole file is fetched once more.
func TestResumeRefetchesAPartialFileThatDoesNotMatch(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := bytes.Repeat([]byte("abc"), 5000)
	target := filepath.Join(dir, "a.bin")
	os.WriteFile(partialPath(target, "transfer-1"), make([]byte, 1000), 0644)
	if e := saveTransfer(savedTransfer{Kind: "receive", ID: "transfer-1", Path: target, Size: int64(len(data)), SHA256: hexSum(data), Policy: protocol.Policy{WorkspaceRoots: []string{dir}}}); e != nil {
		t.Fatal(e)
	}
	relay := staged(data)
	c := New("full")
	defer c.Close()
	c.Transfers = relay
	c.ResumeTransfers()
	c.WaitTransfers()
	if r := relay.last(t); r["status"] != "delivered" {
		t.Fatalf("report %v", r)
	}
	if !slices.Equal(relay.downloads, []int64{1000, 0}) {
		t.Fatalf("downloads %v", relay.downloads)
	}
	if got, _ := os.ReadFile(target); !bytes.Equal(got, data) {
		t.Fatal("written bytes differ")
	}
}

// The final write checks the path against the policy accepted with the call,
// in a new run as in the same one.
func TestResumedReceiveChecksTheSavedPolicy(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := []byte("not allowed here")
	target := filepath.Join(dir, "outside", "a.bin")
	saveTransfer(savedTransfer{Kind: "receive", ID: "transfer-1", Path: target, Size: int64(len(data)), Policy: protocol.Policy{WorkspaceRoots: []string{filepath.Join(dir, "inside")}}})
	relay := staged(data)
	c := New("full")
	defer c.Close()
	c.Transfers = relay
	c.ResumeTransfers()
	c.WaitTransfers()
	if r := relay.last(t); r["error_code"] != "TRANSFER_WRITE_FAILED" || !strings.Contains(r["error"].(string), "Trusted Write Locations") {
		t.Fatalf("report %v", r)
	}
	gone(t, target, "file outside the policy")
	gone(t, partialPath(target, "transfer-1"), "partial file")
}

func TestSendContinuesWithoutResendingStoredParts(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := make([]byte, 11*1024*1024+17)
	for i := range data {
		data[i] = byte(i * 7)
	}
	source := filepath.Join(dir, "render.mov")
	os.WriteFile(source, data, 0644)
	relay := &fakeRelay{stallPart: 2, stalled: make(chan struct{})}
	first := New("safe")
	first.Transfers = relay
	call(t, first, "send_file", map[string]any{"transfer_id": "transfer-1", "path": source, "size": float64(len(data)), "part_size": float64(5 * 1024 * 1024)}, protocol.Policy{})
	waitClosed(t, relay.stalled)
	// Parts 1 and 3 upload beside the hung part 2, and the SHA-256 is read
	// meanwhile; the record keeps both.
	var b []byte
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		b, _ = os.ReadFile(transferJobFile("transfer-1"))
		var saved savedTransfer
		if json.Unmarshal(b, &saved) == nil {
			slices.Sort(saved.Parts)
			if slices.Equal(saved.Parts, []int{1, 3}) && saved.SHA256 == hexSum(data) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("record %s", b)
		}
	}
	first.Close()
	first.WaitTransfers()
	if len(relay.reports) != 0 {
		t.Fatalf("a send the Agent stopped reported %v", relay.reports)
	}
	relay.uploads = nil

	second := New("safe")
	defer second.Close()
	second.Transfers = relay
	second.ResumeTransfers()
	second.WaitTransfers()
	if len(relay.reports) != 0 {
		t.Fatalf("resumed send failed: %v", relay.reports)
	}
	// Part 2 hung in the first run; the second sends only part 2.
	if !slices.Equal(relay.uploads, []int{2}) {
		t.Fatalf("uploads %v", relay.uploads)
	}
	assembled := append(append(append([]byte{}, relay.parts[1]...), relay.parts[2]...), relay.parts[3]...)
	if !bytes.Equal(assembled, data) || relay.completed != hexSum(data) {
		t.Fatal("the Relay does not hold the whole file")
	}
	gone(t, transferJobFile("transfer-1"), "job record")
}

func TestResumedSendRefusesAChangedSource(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	source := filepath.Join(dir, "render.mov")
	os.WriteFile(source, []byte("v2"), 0644)
	saveTransfer(savedTransfer{Kind: "send", ID: "transfer-1", Path: source, Size: 2, PartSize: 5 * 1024 * 1024, Revision: "the file as it was"})
	relay := &fakeRelay{}
	c := New("safe")
	defer c.Close()
	c.Transfers = relay
	c.ResumeTransfers()
	c.WaitTransfers()
	if r := relay.last(t); r["error_code"] != "FILE_CHANGED_DURING_READ" {
		t.Fatalf("report %v", r)
	}
	if len(relay.uploads) != 0 {
		t.Fatalf("uploaded a changed file: %v", relay.uploads)
	}
	gone(t, transferJobFile("transfer-1"), "job record")
}

func TestTransfersRetryThroughNetworkLossButNotRefusals(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	p := protocol.Policy{WorkspaceRoots: []string{dir}}
	data := []byte("bytes that arrive after the network comes back")
	c := New("full")
	defer c.Close()

	// More failures in a row than the first version allowed.
	relay := staged(data)
	for range 12 {
		relay.downloadErrs = append(relay.downloadErrs, errors.New("network is unreachable"))
	}
	c.Transfers = relay
	call(t, c, "receive_file", receiveArgs(filepath.Join(dir, "a.bin"), data), p)
	c.WaitTransfers()
	if r := relay.last(t); r["status"] != "delivered" || len(relay.downloads) != 13 {
		t.Fatalf("report %v after %d downloads", r, len(relay.downloads))
	}

	// A refusal from the Relay ends the job at once.
	relay = staged(data)
	relay.downloadErrs = []error{&TransferStatusError{Status: 409, Message: "TRANSFER_NOT_STAGED"}}
	c.Transfers = relay
	call(t, c, "receive_file", receiveArgs(filepath.Join(dir, "b.bin"), data), p)
	c.WaitTransfers()
	if r := relay.last(t); r["error_code"] != "TRANSFER_DOWNLOAD_FAILED" || len(relay.downloads) != 1 {
		t.Fatalf("report %v after %d downloads", r, len(relay.downloads))
	}

	// A transfer the Relay no longer knows ends without a download.
	relay = staged(data)
	relay.infoErr = &TransferStatusError{Status: 404, Message: "TRANSFER_NOT_FOUND"}
	c.Transfers = relay
	call(t, c, "receive_file", receiveArgs(filepath.Join(dir, "c.bin"), data), p)
	c.WaitTransfers()
	if r := relay.last(t); r["status"] != "skipped" || len(relay.downloads) != 0 {
		t.Fatalf("report %v after %d downloads", r, len(relay.downloads))
	}
	if entries, _ := os.ReadDir(transferJobDir()); len(entries) != 0 {
		t.Fatalf("job records left: %v", entries)
	}
}

func TestResumeDropsEndedTransfersAndBadRecords(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := []byte("expired while the Agent was off")
	target := filepath.Join(dir, "a.bin")
	os.WriteFile(partialPath(target, "transfer-1"), data[:10], 0644)
	saveTransfer(savedTransfer{Kind: "receive", ID: "transfer-1", Path: target, Size: int64(len(data))})
	os.WriteFile(filepath.Join(transferJobDir(), "broken.json"), []byte("{"), 0600)
	escape, _ := json.Marshal(savedTransfer{Kind: "receive", ID: "../../escape", Path: target, Size: 1})
	os.WriteFile(filepath.Join(transferJobDir(), "escape.json"), escape, 0600)
	relay := staged(data)
	relay.info.Status = "expired"
	c := New("full")
	defer c.Close()
	c.Transfers = relay
	if n := c.ResumeTransfers(); n != 1 {
		t.Fatalf("resumed %d jobs", n)
	}
	c.WaitTransfers()
	if r := relay.last(t); r["status"] != "skipped" {
		t.Fatalf("report %v", r)
	}
	gone(t, partialPath(target, "transfer-1"), "partial file")
	if entries, _ := os.ReadDir(transferJobDir()); len(entries) != 0 {
		t.Fatalf("job records left: %v", entries)
	}
	if New("full").ResumeTransfers() != 0 {
		t.Fatal("a Core without a transfer client resumed jobs")
	}
}

func TestSendUploadsPartsAtOnce(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := make([]byte, 15*1024*1024+3)
	for i := range data {
		data[i] = byte(i * 13)
	}
	source := filepath.Join(dir, "render.mov")
	os.WriteFile(source, data, 0644)
	// Each of the four parts waits until all four are in flight together.
	relay := &fakeRelay{gate: 4}
	c := New("safe")
	defer c.Close()
	c.Transfers = relay
	call(t, c, "send_file", map[string]any{"transfer_id": "transfer-1", "path": source, "size": float64(len(data)), "part_size": float64(5 * 1024 * 1024)}, protocol.Policy{})
	c.WaitTransfers()
	if len(relay.reports) != 0 || relay.mostInflight != 4 {
		t.Fatalf("%d uploads at once, reports %v", relay.mostInflight, relay.reports)
	}
	assembled := append(append(append(append([]byte{}, relay.parts[1]...), relay.parts[2]...), relay.parts[3]...), relay.parts[4]...)
	if !bytes.Equal(assembled, data) || relay.completed != hexSum(data) {
		t.Fatal("the Relay does not hold the whole file and its SHA-256")
	}
}

// A part the Relay refuses stops the other uploads and fails the send.
func TestSendStopsOnARefusedPart(t *testing.T) {
	fastTransfers(t)
	dir := t.TempDir()
	t.Setenv("REMOTEARC_HOME", dir)
	data := make([]byte, 11*1024*1024)
	source := filepath.Join(dir, "render.mov")
	os.WriteFile(source, data, 0644)
	relay := &refusingRelay{fakeRelay: &fakeRelay{}, refuse: 2}
	c := New("safe")
	defer c.Close()
	c.Transfers = relay
	call(t, c, "send_file", map[string]any{"transfer_id": "transfer-1", "path": source, "size": float64(len(data)), "part_size": float64(5 * 1024 * 1024)}, protocol.Policy{})
	c.WaitTransfers()
	if r := relay.last(t); r["error_code"] != "TRANSFER_UPLOAD_FAILED" || !strings.Contains(r["error"].(string), "TRANSFER_NOT_ACCEPTING_PARTS") {
		t.Fatalf("report %v", r)
	}
	if relay.completed != "" {
		t.Fatal("reported a SHA-256 for an incomplete upload")
	}
	gone(t, transferJobFile("transfer-1"), "job record")
}

type refusingRelay struct {
	*fakeRelay
	refuse int
}

func (r *refusingRelay) UploadPart(ctx context.Context, id string, part int, body io.Reader, length int64) error {
	if part == r.refuse {
		return &TransferStatusError{Status: 409, Message: "TRANSFER_NOT_ACCEPTING_PARTS"}
	}
	return r.fakeRelay.UploadPart(ctx, id, part, body, length)
}
