package execution

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const macPromptNote = "The command printed nothing before its time limit and was stopped. On a Mac this can mean that a macOS permission window is waiting on its screen, for example to let RemoteArc open Documents, Desktop or Downloads. Ask the user to look at the Mac's screen and answer it; do not answer it for them. Run the command again only once the user says that there was a window and that they answered it. If there was none, the command was only slow and may have done part or all of its work: check what it did before you decide to run it with a longer timeout_ms or in the background."

// notePrompt tells the AI what a Mac may be waiting for. macOS holds a command
// that opens a protected folder until a person answers its window, and the
// command says nothing meanwhile. One that printed something was only slow.
func notePrompt(goos string, result map[string]any) map[string]any {
	if goos == "darwin" && result["timed_out"] == true && result["stdout"] == "" && result["stderr"] == "" {
		result["note"] = macPromptNote
	}
	return result
}

// MacPromptMayWait ends the error of a file call that may be held up by a macOS
// permission window. The Relay knows it by these words and tells the AI to ask
// the user (apps/relay/src/mcp/device-connection-errors.ts).
const MacPromptMayWait = "A macOS permission window may be waiting on its screen."

var errBusyAtMacPrompt = fmt.Errorf("%w "+MacPromptMayWait, ErrDeviceBusy)

// system is what this computer runs. Tests set it.
var system = runtime.GOOS

// macPromptAfter is how long a file change is under way before a window is a
// likely reason: one that nothing holds up takes far less. Tests shorten it.
var macPromptAfter = 5 * time.Second

// MayWaitForMac reports whether a file call that has not finished may be waiting
// for a macOS permission window: on a Mac, and only in the folders macOS asks
// about. Anywhere else a slow call has another reason.
func MayWaitForMac(tool string, args map[string]any) bool {
	depth, key := 1, "path"
	switch tool {
	case "list_directory":
		depth = max(1, min(10, protocol.Number(args, "depth", 2)))
	case "edit_block":
		key = "file_path"
	case "browse_directories", "read_file", "read_binary_file", "write_file", "send_file", "receive_file":
	default:
		return false
	}
	return macAsksAbout(system, config.Home(), protocol.OptionalString(args, key), depth)
}

// macAsksAbout reports whether opening path, and as many levels of folders as
// depth says, opens a folder that macOS asks about before a program may: the
// user's Documents, Desktop and Downloads, and other drives, which are all under
// /Volumes. It goes by the path's text alone, because looking at the disk could
// be held up by the same window.
func macAsksAbout(goos, home, path string, depth int) bool {
	if goos != "darwin" || path == "" {
		return false
	}
	path = strings.Trim(filepath.ToSlash(filepath.Clean(policy.Expand(path))), "/")
	asked := []string{"Volumes/*"}
	for _, name := range []string{"Documents", "Desktop", "Downloads"} {
		asked = append(asked, strings.Trim(filepath.ToSlash(home), "/")+"/"+name)
	}
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	for _, folder := range asked {
		names := strings.Split(folder, "/")
		same := 0
		for same < len(names) && same < len(parts) && (names[same] == "*" || strings.EqualFold(names[same], parts[same])) {
			same++
		}
		inside := same == len(names)
		above := same == len(parts) && len(names)-len(parts) < depth
		if inside || above {
			return true
		}
	}
	return false
}

// fileChange is the file change that has the mutation slot, or had it last.
type fileChange struct {
	path  string
	since time.Time
}

// changes notes which file the holder of the mutation slot changes, so that a
// call that gives up waiting for it can say what it may be waiting for.
func (c *Core) changes(path string) {
	c.changing.Store(&fileChange{path, time.Now()})
}

// busy is what a call gets that gave up waiting for the mutation slot.
func (c *Core) busy() error {
	held := c.changing.Load()
	if held != nil && time.Since(held.since) >= macPromptAfter && macAsksAbout(system, config.Home(), held.path, 1) {
		return errBusyAtMacPrompt
	}
	return ErrDeviceBusy
}
