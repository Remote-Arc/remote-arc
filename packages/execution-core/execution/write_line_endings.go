package execution

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// read_file shows a file with CRLF line endings as LF, so an AI that reads one
// and writes it back, or adds to it, sends LF. Written as sent, a rewrite would
// change every line and an append would leave two kinds of line endings. So when
// every line ending of the file is CRLF and content has only LF, content is
// written with CRLF. Anything else is written as sent: a new file, a file with
// other or no line endings, a binary file, and content with a CR of its own.
//
// A script (it starts with "#!") is written as sent too: with CRLF it does not
// start on a Mac or on Linux, and rewriting it with LF is how an AI fixes that.

// How much of the start and of the end of a file an append looks at. It never
// reads the whole file, so adding to a large one does not get slower as it grows.
const (
	appendHead = 8 * 1024
	appendTail = 64 * 1024
)

func withLineEndingsOf(target, content, mode string) (text string, crlf bool) {
	if !strings.Contains(content, "\n") || strings.ContainsAny(content, "\r\x00") {
		return content, false
	}
	switch mode {
	case "rewrite":
		crlf = !strings.HasPrefix(content, "#!") && fileIsCRLF(target)
	case "append":
		crlf = fileEndsInCRLFLines(target)
	}
	if !crlf {
		return content, false
	}
	return withLineEnding(content, true), true
}

// False too for a file read_file would not show: too large, binary or unreadable.
func fileIsCRLF(target string) bool {
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxTextBytes {
		return false
	}
	b, err := os.ReadFile(target)
	return err == nil && onlyCRLF(b)
}

func fileEndsInCRLFLines(target string) bool {
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(target)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, min(info.Size(), appendHead))
	if _, err = f.ReadAt(head, 0); err != nil && err != io.EOF {
		return false
	}
	if bytes.HasPrefix(head, []byte("#!")) || bytes.IndexByte(head, 0) >= 0 {
		return false
	}
	start := max(0, info.Size()-appendTail)
	tail := make([]byte, info.Size()-start)
	if _, err = f.ReadAt(tail, start); err != nil && err != io.EOF {
		return false
	}
	if start > 0 {
		// The CR of a first LF may be just outside.
		tail = bytes.TrimPrefix(tail, []byte("\n"))
	}
	return onlyCRLF(tail)
}

// Text with line endings, all of them CRLF.
func onlyCRLF(b []byte) bool {
	crlf := bytes.Count(b, []byte("\r\n"))
	return crlf > 0 && bytes.Count(b, []byte("\n")) == crlf && bytes.Count(b, []byte("\r")) == crlf && bytes.IndexByte(b, 0) < 0
}
