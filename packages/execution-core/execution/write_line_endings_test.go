package execution

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func TestWriteFileKeepsCRLF(t *testing.T) {
	for _, test := range []struct {
		name, file, content, mode, written string
	}{
		{"CRLF file, LF content", "a\r\nb\r\n", "a\nB\nc\n", "rewrite", "a\r\nB\r\nc\r\n"},
		{"CRLF file, LF content without a last newline", "a\r\nb\r\n", "a\nb", "rewrite", "a\r\nb"},
		{"CRLF file without a last newline", "a\r\nb", "a\nb\n", "rewrite", "a\r\nb\r\n"},
		{"CRLF file, one newline in it", "a\r\n", "\n\n", "rewrite", "\r\n\r\n"},
		{"CRLF file with a UTF-8 BOM", "\ufeffa\r\nb\r\n", "\ufeffa\nB\n", "rewrite", "\ufeffa\r\nB\r\n"},
		{"CRLF file in another encoding", "\xc4\xe3\r\n\xba\xc3\r\n", "你\n好\n", "rewrite", "你\r\n好\r\n"},
		{"CRLF script, content that is no script", "#!/bin/sh\r\na\r\n", "a\nb\n", "rewrite", "a\r\nb\r\n"},
		{"append to a CRLF file", "a\r\nb\r\n", "c\nd\n", "append", "c\r\nd\r\n"},
		{"append to a CRLF file without a last newline", "a\r\nb", "\nc\n", "append", "\r\nc\r\n"},
		{"append a script's text to a CRLF file", "a\r\nb\r\n", "#!/bin/sh\nc\n", "append", "#!/bin/sh\r\nc\r\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, test.file)
			result, err := writeText(target, test.content, test.mode)
			if err != nil {
				t.Fatal(err)
			}
			want := test.written
			if test.mode == "append" {
				want = test.file + test.written
			}
			if got := fileText(t, target); got != want {
				t.Fatalf("file = %q, want %q", got, want)
			}
			// What the AI is told is what was written, and why it is not what it sent.
			if result["bytes"] != len(test.written) || result["file_size"] != int64(len(want)) {
				t.Fatalf("bytes %v and file_size %v, want %d and %d", result["bytes"], result["file_size"], len(test.written), len(want))
			}
			if result["line_endings"] != "crlf" {
				t.Fatalf("line_endings = %v, want crlf", result["line_endings"])
			}
		})
	}
}

// Everything else is written byte for byte as sent, as before.
func TestWriteFileWritesTheRestAsGiven(t *testing.T) {
	for _, test := range []struct {
		name, file, content, mode string
	}{
		{"LF file", "a\nb\n", "a\nB\n", "rewrite"},
		{"LF file, CRLF content", "a\nb\n", "a\r\nB\r\n", "rewrite"},
		{"CRLF file, CRLF content", "a\r\nb\r\n", "a\r\nB\r\n", "rewrite"},
		{"CRLF file, content with both", "a\r\nb\r\n", "a\r\nB\n", "rewrite"},
		{"CRLF file, content with a lone CR", "a\r\nb\r\n", "a\rb\n", "rewrite"},
		{"CRLF file, content without a newline", "a\r\nb\r\n", "ab", "rewrite"},
		{"CRLF file, empty content", "a\r\nb\r\n", "", "rewrite"},
		{"CRLF file, binary content", "a\r\nb\r\n", "a\x00\n", "rewrite"},
		{"file with both, more CRLF", "a\r\nb\r\nc\n", "a\nb\nc\n", "rewrite"},
		{"file with a lone CR", "a\r\nb\rc\r\n", "a\nb\nc\n", "rewrite"},
		{"file without a newline", "a", "a\nb\n", "rewrite"},
		{"empty file", "", "a\nb\n", "rewrite"},
		{"binary file", "\x89PNG\r\n\x1a\x00\r\n", "a\nb\n", "rewrite"},
		{"binary file, its first NUL far in", strings.Repeat("a\r\n", 4000) + "\x00", "a\nb\n", "rewrite"},
		{"private file", "a\r\nb\r\n", "a\nb\n", "private"},
		// With CRLF a script does not start on a Mac or on Linux, and an AI
		// often rewrites one just to change that.
		{"CRLF script", "#!/bin/sh\r\na\r\n", "#!/bin/sh\na\n", "rewrite"},
		{"CRLF file, content that is a script", "a\r\n", "#!/bin/sh\na\n", "rewrite"},
		{"append to a CRLF script", "#!/bin/sh\r\na\r\n", "b\n", "append"},
		{"append to an LF file", "a\nb\n", "c\n", "append"},
		{"append CRLF to a CRLF file", "a\r\nb\r\n", "c\r\n", "append"},
		{"append no newline to a CRLF file", "a\r\nb\r\n", "c", "append"},
		{"append to a file with both", "a\r\nb\n", "c\n", "append"},
		{"append to a file cut inside a CRLF", "a\r\nb\r", "\nc\n", "append"},
		{"append to a file without a newline", "a", "\nb\n", "append"},
		{"append to an empty file", "", "a\nb\n", "append"},
		{"append to a binary file", "\x89PNG\r\n\x1a\x00\r\n", "a\n", "append"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, test.file)
			result, err := writeText(target, test.content, test.mode)
			if err != nil {
				t.Fatal(err)
			}
			want := test.content
			if test.mode == "append" {
				want = test.file + test.content
			}
			if got := fileText(t, target); got != want {
				t.Fatalf("file = %q, want %q", got, want)
			}
			if result["bytes"] != len(test.content) {
				t.Fatalf("bytes = %v, want %d", result["bytes"], len(test.content))
			}
			if _, told := result["line_endings"]; told {
				t.Fatalf("line_endings = %v for content written as given", result["line_endings"])
			}
		})
	}
	t.Run("CRLF file read_file would refuse as too large", func(t *testing.T) {
		target := editFile(t, strings.Repeat("0123456789\r\n", MaxTextBytes/12+1))
		if _, err := writeText(target, "a\nb\n", "rewrite"); err != nil {
			t.Fatal(err)
		}
		if got := fileText(t, target); got != "a\nb\n" {
			t.Fatalf("file = %q", got)
		}
	})
	for _, mode := range []string{"rewrite", "append"} {
		t.Run("new file, "+mode, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "new.txt")
			if _, err := writeText(target, "a\nb\n", mode); err != nil {
				t.Fatal(err)
			}
			if got := fileText(t, target); got != "a\nb\n" {
				t.Fatalf("file = %q", got)
			}
		})
	}
}

// An AI sends a large file in pieces: the first as a rewrite, the rest appended.
func TestRewritingInPiecesKeepsOneLineEnding(t *testing.T) {
	for _, test := range []struct{ name, first, rest, want string }{
		{"text", "a\nb\n", "c\nd\n", "a\r\nb\r\nc\r\nd\r\n"},
		{"cut within a line", "a\nb", "b\nc\n", "a\r\nbb\r\nc\r\n"},
		{"script", "#!/bin/sh\na\n", "b\nc\n", "#!/bin/sh\na\nb\nc\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, "x\r\ny\r\nz\r\n")
			if _, err := writeText(target, test.first, "rewrite"); err != nil {
				t.Fatal(err)
			}
			if _, err := writeText(target, test.rest, "append"); err != nil {
				t.Fatal(err)
			}
			if got := fileText(t, target); got != test.want {
				t.Fatalf("file = %q, want %q", got, test.want)
			}
		})
	}
}

// An append looks at the start and the last 64 KB only, so that adding to a
// large file many times does not read it whole each time.
func TestAppendLooksAtTheEndOfALargeFile(t *testing.T) {
	lines := strings.Repeat("0123456789\r\n", appendTail/12+1)
	for _, test := range []struct{ name, file, want string }{
		{"LF before the last 64 KB does not count", "a\nb\n" + lines, "c\r\n"},
		{"LF within the last 64 KB counts", "a\r\n" + lines + "b\n", "c\n"},
		{"the last 64 KB start inside a CRLF", "a\r\n" + strings.Repeat("x", appendTail-3) + "\r\n", "c\r\n"},
		{"no newline in the last 64 KB", "a\r\n" + strings.Repeat("x", appendTail), "c\n"},
		{"a script, by the start of the file", "#!/bin/sh\r\n" + lines, "c\n"},
		{"a binary file, by the start of the file", "a\x00\r\n" + lines, "c\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := editFile(t, test.file)
			if _, err := writeText(target, "c\n", "append"); err != nil {
				t.Fatal(err)
			}
			if got := fileText(t, target); got != test.file+test.want {
				t.Fatalf("appended %q, want %q", got[len(test.file):], test.want)
			}
		})
	}
}

// The whole way an AI goes: read_file, one line changed, write_file, then Undo.
// Git is asked with the repository keeping CRLF, where a file turned to LF
// shows every line as changed.
func TestRewritingACRLFFileChangesOnlyTheEditedLine(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false", "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	target := filepath.Join(dir, "main.go")
	original := "package main\r\n\r\nfunc main() {\r\n\tprintln(1)\r\n}\r\n"
	if err := os.WriteFile(target, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	git("init", "-q")
	git("add", "main.go")
	git("commit", "-q", "-m", "CRLF")

	c := New("managed")
	defer c.Close()
	shown := call(t, c, "read_file", map[string]any{"path": target}, protocol.Policy{}).Content[0].Text
	shown = shown[strings.Index(shown, "\n\n")+2:]
	next := strings.Replace(shown, "println(1)", "println(2)", 1)
	result := payload(t, call(t, c, "write_file", map[string]any{"path": target, "content": next}, protocol.Policy{}))

	if got := git("diff", "--numstat"); got != "1\t1\tmain.go" {
		t.Fatalf("git diff --numstat = %q, want one line changed", got)
	}
	if want := strings.Replace(original, "println(1)", "println(2)", 1); fileText(t, target) != want {
		t.Fatalf("file = %q, want %q", fileText(t, target), want)
	}
	if result["bytes"] != float64(len(original)) || result["file_size"] != float64(len(original)) {
		t.Fatalf("result = %v, want %d bytes", result, len(original))
	}
	if _, err := c.Call(context.Background(), "undo_last_change", map[string]any{}, protocol.Policy{}); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, target); got != original {
		t.Fatalf("after Undo the file = %q, want %q", got, original)
	}
}
