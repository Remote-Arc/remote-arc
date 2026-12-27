package journal

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The last lines of the log reach the owner's Dashboard (agent_execution_log), and
// docs/agent-data-flow.md says what may be in them: what the Agent did and which
// kind of error it met, not which file it was about, or whose computer this is.

// Reason is an error for the log: what the system said, and not about which file.
func Reason(e error) string {
	lines := strings.Split(withoutFiles(e.Error(), e), "\n")
	return strings.Join(slices.Compact(lines), "; ")
}

// withoutFiles is said, the words of e, without the files that e and the errors
// in it name.
func withoutFiles(said string, e error) string {
	var system error
	switch e := e.(type) {
	case *fs.PathError:
		system = e.Err
	case *os.LinkError:
		system = e.Err
	case *exec.Error:
		system = e.Err
	case interface{ Unwrap() error }:
		if inner := e.Unwrap(); inner != nil {
			return withoutFiles(said, inner)
		}
	case interface{ Unwrap() []error }:
		for _, inner := range e.Unwrap() {
			said = withoutFiles(said, inner)
		}
	}
	if system == nil {
		return said
	}
	return withoutFiles(strings.ReplaceAll(said, e.Error(), system.Error()), system)
}

// homes are the folders whose names say whose computer this is.
func homes() []string {
	user, _ := os.UserHomeDir()
	return []string{config.Home(), user}
}

// hideHome writes the home folder as ~. It is for what Reason cannot know: the
// words of another program, such as the service manager's.
func hideHome(line, home string) string {
	if home = filepath.Clean(home); !filepath.IsAbs(home) || filepath.Dir(home) == home {
		return line
	}
	var out strings.Builder
	for {
		before, after, found := strings.Cut(line, home)
		out.WriteString(before)
		if !found {
			return out.String()
		}
		if next, _ := utf8.DecodeRuneInString(after); unicode.IsLetter(next) || unicode.IsDigit(next) || next == '-' || next == '_' {
			out.WriteString(home) // the start of another folder's name
		} else {
			out.WriteByte('~')
		}
		line = after
	}
}
