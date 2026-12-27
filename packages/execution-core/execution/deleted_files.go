package execution

// Important files that a command deletes are kept for a week (package kept), and
// the command's result says so. The owner lists, restores and empties them; an AI
// restores those in the trusted folders.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/kept"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// DeletedFilesCapability tells the Relay that this Agent keeps deleted files.
const DeletedFilesCapability = "deleted_files_v1"

// OwnerDeletedFilesTools are the owner's own requests. The Relay offers them to no AI.
var OwnerDeletedFilesTools = []string{"list_deleted_files", "restore_deleted_files", "empty_deleted_files"}

// OwnerTools are those that this computer answers, which the Agent names to the
// Relay. Safe mode is a hard cap set here: whoever asks, nothing on disk changes.
func (c *Core) OwnerTools() []string {
	if c.Mode == "safe" {
		return OwnerDeletedFilesTools[:1]
	}
	return OwnerDeletedFilesTools
}

// commandDeletes is what one command deletes, from before it runs until its
// result says what was kept. nil: it deletes nothing, or nothing is to be kept.
type commandDeletes struct {
	core  *Core
	batch *kept.Batch
	// failed: nothing can be kept on this computer now.
	failed bool
	// running: the command has started, so what it deletes will be settled.
	running bool
}

// deletesHeld is what the Core remembers about commands that delete.
type deletesHeld struct {
	mu sync.Mutex
	// told are the commands an AI was told about instead of running them.
	told map[string]time.Time
	// background holds the results of commands that outlived their call, by process.
	background map[string]*settledDelete
	tidying    sync.WaitGroup
}

type settledDelete struct {
	done chan struct{}
	said map[string]any
}

// toldFor is how long an AI has to run a command again after it was told that
// important files in it cannot be kept.
const toldFor = 10 * time.Minute

// keepDeletes keeps the important files that the command is about to delete. An
// error means that some cannot be kept, or not in time: the command does not run.
// Those that never can be kept are deleted when the AI asks for the same again.
func (c *Core) keepDeletes(ctx context.Context, command, cwd string, p protocol.Policy) (*commandDeletes, error) {
	if p.KeepDeleted == nil || !p.KeepDeleted.Enabled {
		return nil, nil
	}
	sure, maybe := expand(deletesOf(command, LocalDeleteGuardContext(cwd)))
	if len(sure)+len(maybe) == 0 {
		return nil, nil
	}
	rules := kept.Rules{Documents: p.KeepDeleted.Documents, Media: p.KeepDeleted.Media, Code: p.KeepDeleted.Code, Folders: p.KeepDeleted.Folders}
	batch, err := kept.Open().Keep(sure, maybe, rules, keepBy(ctx))
	if slow := (*kept.SlowError)(nil); errors.As(err, &slow) {
		c.deletes.letGo(batch)
		return nil, needsMoreTime(slow)
	}
	if batch == nil {
		if err == nil {
			return nil, nil
		}
		return &commandDeletes{core: c, failed: true}, nil
	}
	if err := c.deletes.refusal(batch, command+"\x00"+cwd, p.KeepDeleted.Unattended); err != nil {
		batch.Cancel()
		return nil, err
	}
	return &commandDeletes{core: c, batch: batch}, nil
}

// keepBy is when everything has to be kept: halfway through the call's time, as
// deleting many files takes about as long as keeping them. Without an end, the call
// could be over before the command starts. It then deletes nothing, while the AI
// hears that the result is unknown, tries again, and it ends the same way.
func keepBy(ctx context.Context) time.Time {
	deadline, ok := ctx.Deadline()
	if !ok {
		return time.Time{}
	}
	return deadline.Add(-time.Until(deadline) / 2)
}

// letGo takes back what was kept so far of a command that does not run. Many files
// take a while, and the AI need not wait for all of it.
func (d *deletesHeld) letGo(batch *kept.Batch) {
	gone := make(chan struct{})
	d.tidying.Go(func() { defer close(gone); batch.Cancel() })
	select {
	case <-gone:
	case <-time.After(letGoWait):
	}
}

const letGoWait = 2 * time.Second

// needsMoreTime tells an AI which time limit is enough. The Relay waits this much
// longer than it, and never less than 45 seconds (devices/call-timeout.ts there), for
// a command in the background too.
func needsMoreTime(slow *kept.SlowError) error {
	const most, longer, step = 120 * time.Second, 5 * time.Second, 10 * time.Second
	what := "the files this command deletes"
	if slow.Files > 0 {
		what = files(slow.Files, "important file") + " that this command deletes"
	}
	advice := "That takes longer than one call may, so delete a smaller part at a time."
	if len(slow.Largest) > 0 {
		parts := []string{}
		for _, part := range slow.Largest {
			parts = append(parts, fmt.Sprintf("%s (%s)", part.Path, files(part.Files, "file")))
		}
		advice = "That takes longer than one call may, so delete one folder at a time. The largest are " + strings.Join(parts, ", ") + "."
	}
	if slow.Needs <= (most+longer)/2 {
		// Twice, for keepBy, and half as long again: no disk is always as fast.
		limit := (3*slow.Needs - longer + step - 1).Truncate(step)
		if slow.Needs == 0 {
			limit = most
		}
		advice = fmt.Sprintf("Run the same command again with timeout_ms %d. In the background it has no more time than now.", min(max(limit, step), most).Milliseconds())
	}
	return fmt.Errorf("UNDO_NEEDS_MORE_TIME: nothing was deleted. This computer first keeps %s, so that they can be put back, and there was not enough time for that. %s", what, advice)
}

// tellFirst reports whether the AI has yet to be told about this command.
func (d *deletesHeld) tellFirst(command string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for other, at := range d.told {
		if now.Sub(at) > toldFor {
			delete(d.told, other)
		}
	}
	if _, told := d.told[command]; told {
		delete(d.told, command)
		return false
	}
	if d.told == nil {
		d.told = map[string]time.Time{}
	}
	d.told[command] = now
	return true
}

// refusal says why a command that deletes what cannot be kept does not run. An AI is told
// once. A routine has nobody to ask, so it deletes what is known to be lost, and never
// what nobody looked at.
func (d *deletesHeld) refusal(b *kept.Batch, command string, routine bool) error {
	warning := cannotKeep(b)
	switch {
	case routine && b.Unseen:
		return errors.New("IMPORTANT_FILES_NOT_KEPT: nothing was deleted. " + unseen + " A routine cannot ask the user, so it has to delete a smaller part at a time.")
	case routine || warning == "" || !d.tellFirst(command):
		return nil
	}
	return errors.New("IMPORTANT_FILES_NOT_KEPT: nothing was deleted yet. " + warning + " If the user wants them deleted for good, run the same command again.")
}

const unseen = "This command deletes more files than Undo can look through, and some may be important."

// cannotKeep names the important files that surely go and cannot be kept.
func cannotKeep(b *kept.Batch) string {
	const named = 5
	names, count := []string{}, 0
	for _, m := range b.Missed {
		if m.Maybe {
			continue
		}
		if count++; count > named {
			continue
		}
		why := "on another disk, or not this user's"
		if m.Reason == kept.NoRoom {
			why = "more than Undo has room for"
		}
		names = append(names, fmt.Sprintf("%s (%s, %s)", m.Path, size(m.Bytes), why))
	}
	switch {
	case count > named:
		return fmt.Sprintf("Undo cannot keep %d important files that this command deletes: %s and %d more.", count, strings.Join(names, "; "), count-named)
	case count > 0:
		return fmt.Sprintf("Undo cannot keep %s that this command deletes: %s.", files(count, "important file"), strings.Join(names, "; "))
	case b.Unseen:
		return unseen
	}
	return ""
}

func size(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
	}
	return fmt.Sprintf("%d KB", (bytes+1023)/1024)
}

func were(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

func files(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// drop is for a command that did not start.
func (d *commandDeletes) drop() {
	if d != nil && d.batch != nil && !d.running {
		d.batch.Cancel()
	}
}

// leave is for a command that may have started just as the Agent ended, and was
// stopped. The next Agent finds out what it deleted.
func (d *commandDeletes) leave() {
	if d != nil && d.batch != nil {
		d.running = true
		d.batch.Leave()
	}
}

// follow adds what was kept to the result of a command that has ended. For one
// that still runs, in the background or because it does not stop at its time
// limit, that is known when it ends, see withDeletes.
func (d *commandDeletes) follow(result map[string]any) map[string]any {
	if d == nil {
		return result
	}
	d.running = true
	id, runs := result["process_id"].(string)
	if !runs {
		addDeletes(result, d.settle())
		return result
	}
	d.core.Processes.mu.Lock()
	task := d.core.Processes.items[id]
	d.core.Processes.mu.Unlock()
	later := &settledDelete{done: make(chan struct{})}
	d.core.deletes.remember(id, later, d.core.Processes)
	if task == nil {
		task = &managed{done: make(chan struct{})}
		close(task.done)
	}
	go func() {
		defer close(later.done)
		select {
		case <-task.done:
			later.said = d.settle()
		case <-task.leftBehind():
			d.leave()
		}
	}()
	return result
}

// id is the batch for a command that may outlive this Agent.
func (d *commandDeletes) id() string {
	if d == nil || d.batch == nil {
		return ""
	}
	return d.batch.ID()
}

// resumeDeletes keeps what the commands that an earlier Agent started delete.
func (c *Core) resumeDeletes(commands []*managed) {
	for _, m := range commands {
		if batch := kept.Open().Resume(m.link.about.Deletes); batch != nil {
			(&commandDeletes{core: c, batch: batch}).follow(map[string]any{"process_id": m.id})
		}
	}
}

// remember also forgets the tasks that the Core no longer lists.
func (d *deletesHeld) remember(id string, later *settledDelete, listed *Processes) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.background == nil {
		d.background = map[string]*settledDelete{}
	}
	listed.mu.Lock()
	defer listed.mu.Unlock()
	for old := range d.background {
		if listed.items[old] == nil {
			delete(d.background, old)
		}
	}
	d.background[id] = later
}

// withDeletes adds what was kept to what a caller is told about a task that has
// ended.
func (c *Core) withDeletes(id string, result map[string]any) map[string]any {
	c.deletes.mu.Lock()
	settled := c.deletes.background[id]
	c.deletes.mu.Unlock()
	if settled != nil && result["status"] == "exited" {
		<-settled.done
		addDeletes(result, settled.said)
	}
	return result
}

func addDeletes(result, said map[string]any) {
	if said != nil {
		result["deleted_files"] = said
	}
}

// settle says what became of the files. Nobody waits for the store to be tidied.
func (d *commandDeletes) settle() map[string]any {
	if d.failed {
		return map[string]any{"kept": 0, "note": "Undo could not keep the deleted files on this computer: its disk may be full or not writable. They are gone for good."}
	}
	item := d.batch.Settle()
	d.core.deletes.tidying.Go(func() { kept.Open().Tidy() })
	return describe(item)
}

// describe is what the AI is told about the files a command deleted; nil when
// there were none.
func describe(item kept.Item) map[string]any {
	left, more := map[kept.Reason]int{}, ""
	for _, t := range item.Targets {
		for why, n := range t.NotKept {
			left[why] += n
		}
		if t.More {
			more = "At least "
		}
	}
	rebuilt := left[kept.Rebuildable]
	minor := left[kept.Temporary] + left[kept.Installer]
	lost := left[kept.NoRoom] + left[kept.Refused]
	other := left[kept.TurnedOff] + left[kept.Large] + left[kept.OnlineOnly]
	said := map[string]any{"kept": item.Files, "not_kept": rebuilt + minor + lost + other}
	note := []string{}
	if item.Files > 0 {
		said["undo_id"], said["kept_bytes"], said["kept_until"] = item.ID, item.Bytes, item.Expires.UTC().Format(time.RFC3339)
		note = append(note, fmt.Sprintf("%s (%s) can be put back for %d days: undo with this undo_id as action_id. Until then the space is not free.", files(item.Files, "deleted file"), size(item.Bytes), int(item.Expires.Sub(item.Created).Hours()/24)))
	}
	if item.Changed > 0 {
		note = append(note, fmt.Sprintf("%d of them had been written over before the delete, so the copy has the new content.", item.Changed))
	}
	if lost > 0 {
		note = append(note, files(lost, "important file")+" could not be kept, and cannot be put back.")
	}
	if rebuilt > 0 {
		note = append(note, more+files(rebuilt, "file")+" that can be installed or built again "+were(rebuilt)+" not kept.")
	}
	if minor > 0 {
		note = append(note, more+files(minor, "cache, log, temporary or installer file")+" "+were(minor)+" not kept.")
	}
	if other > 0 {
		note = append(note, more+files(other, "file")+" "+were(other)+" not kept: of a kind the owner turned off, of no known type and large, or only online.")
	}
	if len(note) == 0 {
		return nil
	}
	said["note"] = strings.Join(note, " ")
	return said
}

// lastDelete is the latest delete that an AI may put back.
func lastDelete(p protocol.Policy) (last kept.Item, found bool) {
	for _, item := range kept.Open().List() {
		if inTrustedFolders(item, p) {
			return item, true
		}
	}
	return last, false
}

func inTrustedFolders(item kept.Item, p protocol.Policy) bool {
	for _, t := range item.Targets {
		if _, err := policy.Enforce(t.Path, p, true); err != nil {
			return false
		}
	}
	return true
}

// undoDelete puts back what one command deleted, for an AI.
func undoDelete(id string, p protocol.Policy) (any, error) {
	store := kept.Open()
	for _, item := range store.List() {
		if item.ID == id && inTrustedFolders(item, p) {
			restored, err := store.Restore(id)
			if err != nil {
				return nil, err
			}
			return map[string]any{"restored": true, "undo_id": id, "files": restored.Files, "beside": restored.Beside, "left": restored.Left}, nil
		}
	}
	return nil, kept.ErrNotFound
}

// OwnerDeletedFiles answers the owner's own requests from the Dashboard and the
// apps. The Relay offers them to no AI, and the Core does not list them.
func (c *Core) OwnerDeletedFiles(ctx context.Context, tool string, args map[string]any) (any, error) {
	if !slices.Contains(c.OwnerTools(), tool) {
		return nil, errors.New("Tool blocked by local permission mode: " + tool)
	}
	store := kept.Open()
	if tool == "list_deleted_files" {
		return map[string]any{"items": store.List(), "nothing": store.Nothing()}, nil
	}
	release, err := c.acquireMutation(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	if tool == "empty_deleted_files" {
		emptied, bytes := store.Empty()
		return map[string]any{"files": emptied, "bytes": bytes}, nil
	}
	id, err := protocol.String(args, "id")
	if err != nil {
		return nil, err
	}
	return store.Restore(id)
}

// KeepTidy removes what is too old, or in the way on a full disk, for as long as
// the Agent runs. It first finishes what a stopped Agent left open.
func KeepTidy(ctx context.Context) {
	every := time.NewTicker(6 * time.Hour)
	defer every.Stop()
	for {
		kept.Open().Tidy()
		select {
		case <-ctx.Done():
			return
		case <-every.C:
		}
	}
}
