package execution

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The Relay sorts this message as EDIT_CONFLICT (apps/relay/src/mcp/mcp-errors.ts).
var editConflict = regexp.MustCompile(`(?i)^Expected \d+ replacement\(s\).*No changes were written\.?$`)

func editFile(t *testing.T, content string) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(target, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return target
}

func fileText(t *testing.T, target string) string {
	t.Helper()
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// What read_file shows the AI, without its header line.
func readView(t *testing.T, target string) string {
	t.Helper()
	text, err := readText(target, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return text[strings.Index(text, "\n\n")+2:]
}

func TestEditBlockFollowsTheFileLineEndings(t *testing.T) {
	for _, test := range []struct {
		name, file, old, new, want string
		expected                   int
	}{
		{"CRLF, several lines as read_file shows them", "a\r\nb\r\nc\r\n", "a\nb", "x\ny", "x\r\ny\r\nc\r\n", 1},
		{"CRLF, one line becomes several", "a\r\nb\r\nc\r\n", "b", "b1\nb2", "a\r\nb1\r\nb2\r\nc\r\n", 1},
		{"CRLF, old_string with the file's own CRLF", "a\r\nb\r\nc\r\n", "a\r\nb", "x\ny", "x\r\ny\r\nc\r\n", 1},
		{"CRLF, new_string already in CRLF", "a\r\nb\r\n", "a\nb", "x\r\ny", "x\r\ny\r\n", 1},
		{"CRLF, no newline at the end", "a\r\nb", "a\nb", "x\ny", "x\r\ny", 1},
		{"CRLF, the last line without a newline becomes several", "a\r\nb", "b", "b1\nb2", "a\r\nb1\r\nb2", 1},
		{"CRLF, a line ending removed", "a\r\nb\r\nc\r\n", "a\nb", "ab", "ab\r\nc\r\n", 1},
		{"CRLF, two places when two are expected", "x\r\ny\r\nx\r\ny\r\n", "x\ny", "z", "z\r\nz\r\n", 2},
		{"UTF-8 BOM, first line", "\ufeffone\r\ntwo\r\n", "one\ntwo", "1\n2", "\ufeff1\r\n2\r\n", 1},
		{"UTF-8 BOM, first line read with its BOM", "\ufeffone\r\ntwo\r\n", "\ufeffone\ntwo", "\ufeff1\n2", "\ufeff1\r\n2\r\n", 1},
		{"mixed, a CRLF part keeps CRLF", "a\r\nb\r\nc\nd\n", "a\nb", "A\nB", "A\r\nB\r\nc\nd\n", 1},
		{"mixed, an LF part keeps LF", "a\r\nb\r\nc\nd\n", "c\nd", "C1\nC2\nD", "a\r\nb\r\nC1\nC2\nD\n", 1},
		{"mixed, one line on a CRLF line", "a\r\nb\nc\r\n", "a", "a1\na2", "a1\r\na2\r\nb\nc\r\n", 1},
		{"mixed, one line on an LF line", "a\r\nb\nc\r\n", "b", "b1\nb2", "a\r\nb1\nb2\nc\r\n", 1},
		{"LF file, old_string with CRLF", "a\nb\nc\n", "a\r\nb", "x\r\ny", "x\ny\nc\n", 1},
		{"CRLF, old_string starts with a newline", "a\r\nb\r\nc\r\n", "\nb", "\nX", "a\r\nX\r\nc\r\n", 1},
		{"CRLF, a line removed from its newline", "a\r\nb\r\nc\r\n", "\nb", "", "a\r\nc\r\n", 1},
		{"CRLF, old_string ends with a newline", "a\r\nb\r\nc\r\n", "a\n", "", "b\r\nc\r\n", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, test.file)
			result, err := editBlock(target, test.old, test.new, test.expected)
			if err != nil {
				t.Fatal(err)
			}
			if got := fileText(t, target); got != test.want {
				t.Fatalf("file = %q, want %q", got, test.want)
			}
			if result["replacements"] != test.expected {
				t.Fatalf("replacements = %v", result["replacements"])
			}
		})
	}
}

// What the AI reads from a Windows file can be sent back as old_string.
func TestEditBlockAcceptsWhatReadFileShowed(t *testing.T) {
	target := editFile(t, "package main\r\n\r\nfunc main() {\r\n\tprintln(\"hi\")\r\n}\r\n")
	view := readView(t, target)
	old := view[strings.Index(view, "func"):]
	if _, err := editBlock(target, old, "func main() {}\n", 1); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, target); got != "package main\r\n\r\nfunc main() {}\r\n" {
		t.Fatalf("file = %q", got)
	}
}

// A file with LF line endings, or none, is edited byte for byte as before.
func TestEditBlockLeavesLFFilesAsBefore(t *testing.T) {
	for _, test := range []struct{ file, old, new string }{
		{"a\nb\nc\n", "a\nb", "x\ny"},
		{"a\nb\nc\n", "b", "b1\nb2"},
		{"a\nb\nc\n", "b", "b1\r\nb2"},
		{"one line", "one", "two"},
		{"a\rb\n", "a\rb", "c"},
	} {
		target := editFile(t, test.file)
		if _, err := editBlock(target, test.old, test.new, 1); err != nil {
			t.Fatal(err)
		}
		if got, want := fileText(t, target), strings.ReplaceAll(test.file, test.old, test.new); got != want {
			t.Fatalf("file = %q, want %q", got, want)
		}
	}
}

// Only line endings are treated alike: spaces, indentation and letter case
// still have to match, and a count that differs still writes nothing.
func TestEditBlockStillRefusesWhatDoesNotMatch(t *testing.T) {
	for _, test := range []struct {
		name, file, old string
		expected        int
		found           string
	}{
		{"one place expected, two found", "x\r\ny\r\nx\r\ny\r\n", "x\ny", 1, "found 2"},
		{"mixed, the same text twice as read_file shows it", "a\r\nb\r\na\nb\n", "a\nb", 1, "found 2"},
		{"LF file, old_string with CRLF that is not there", "a\nb\nc\n", "a\r\nc", 1, "found 0"},
		{"indentation differs", "\tif x {\r\n\t\treturn\r\n", "\tif x {\n    return", 1, "found 0"},
		{"trailing space", "a \r\nb\r\n", "a\nb", 1, "found 0"},
		{"letter case", "Alpha\r\nBeta\r\n", "alpha\nbeta", 1, "found 0"},
		{"two expected, one found", "a\r\nb\r\n", "a\nb", 2, "found 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, test.file)
			_, err := editBlock(target, test.old, "changed", test.expected)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !editConflict.MatchString(err.Error()) || !strings.Contains(err.Error(), test.found) {
				t.Fatalf("error = %q", err)
			}
			if got := fileText(t, target); got != test.file {
				t.Fatalf("file changed: %q", got)
			}
		})
	}
}

// When nothing matches, the error says where old_string stops matching, so
// the AI can read that part again, without quoting the file.
func TestEditBlockSaysWhereOldStringStopsMatching(t *testing.T) {
	const secret = "TOKEN_SHOULD_NOT_APPEAR"
	file := "first\r\nfunc run() {\r\n\tstart()\r\n\t" + secret + "()\r\n}\r\n"
	for _, test := range []struct{ name, old, want string }{
		{"a later line differs", "func run() {\n\tstart()\n\tstop()", "line 2, but line 4 differs"},
		{"only spaces differ", "func run() {\n    start()", "line 3 differs only in spaces or tabs"},
		{"the first line is nowhere", "func walk() {\n\tstart()", "first line of old_string was not found"},
		{"the first line differs only in spaces", "func run(){\n\tstart()", "matches line 2 only if spaces or tabs are ignored"},
		{"a line after the last", "}\nmore", "line 5, but line 6 differs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, file)
			_, err := editBlock(target, test.old, "x", 1)
			if err == nil {
				t.Fatal("expected an error")
			}
			message := err.Error()
			if !editConflict.MatchString(message) || !strings.Contains(message, test.want) {
				t.Fatalf("error = %q, want it to say %q", message, test.want)
			}
			if strings.Contains(message, secret) || strings.Contains(message, "\n") {
				t.Fatalf("error quotes the file or spans lines: %q", message)
			}
		})
	}
}

func TestEditBlockSaysWhenOldStringRunsPastTheEnd(t *testing.T) {
	target := editFile(t, "a\r\nb")
	_, err := editBlock(target, "b\nc", "x", 1)
	if err == nil || !editConflict.MatchString(err.Error()) ||
		!strings.Contains(err.Error(), "line 2, but the file ends at line 2") {
		t.Fatalf("error = %v", err)
	}
}

// Random files, old_strings and new_strings made of a, b, spaces, CRLF and
// LF, from a fixed seed: an edit never panics; seen as read_file shows it, the
// result is the replacement made in what read_file showed; a file without
// "\r\r" never gets one; with no CRLF anywhere, the bytes are exactly those
// of a plain replacement; and a count that differs writes nothing.
func TestEditBlockRandomLineEndings(t *testing.T) {
	random := rand.New(rand.NewSource(1255))
	pieces := []string{"a", "b", " ", "\r\n", "\n"}
	text := func(min, max int) string {
		var b strings.Builder
		for n := min + random.Intn(max-min+1); n > 0; n-- {
			b.WriteString(pieces[random.Intn(len(pieces))])
		}
		return b.String()
	}
	view := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	dir := t.TempDir()
	for i := 0; i < 4000; i++ {
		file, old, new := text(0, 14), text(1, 4), text(0, 4)
		found := strings.Count(view(file), view(old))
		expected := max(found, 1)
		target := filepath.Join(dir, fmt.Sprintf("%d.txt", i))
		if err := os.WriteFile(target, []byte(file), 0644); err != nil {
			t.Fatal(err)
		}
		_, err := editBlock(target, old, new, expected)
		got := fileText(t, target)
		if found == 0 {
			if err == nil || !editConflict.MatchString(err.Error()) || got != file {
				t.Fatalf("file %q, old %q: error %v, file now %q", file, old, err, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("file %q, old %q, new %q: %v", file, old, new, err)
		}
		if want := strings.ReplaceAll(view(file), view(old), view(new)); view(got) != want {
			t.Fatalf("file %q, old %q, new %q: read_file shows %q, want %q", file, old, new, view(got), want)
		}
		if !strings.Contains(file, "\r\r") && strings.Contains(got, "\r\r") {
			t.Fatalf("file %q, old %q, new %q: wrote %q", file, old, new, got)
		}
		if !strings.Contains(file+old, "\r\n") && got != strings.ReplaceAll(file, old, new) {
			t.Fatalf("file %q, old %q, new %q: wrote %q", file, old, new, got)
		}
	}
}
