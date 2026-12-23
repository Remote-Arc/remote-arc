package execution

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// edit_block replaces old_string with new_string, expected_replacements times.
//
// read_file shows a file with CRLF line endings as LF, so what the AI sends
// back as old_string has LF where the file has CRLF. When the file or
// old_string has CRLF, old_string is matched in the file as read_file shows
// it, with CRLF and LF treated alike and nothing else (spaces, indentation and
// letter case still have to match), and each place found is mapped back to the
// file's bytes, so a match never splits a CRLF. new_string is written with the
// line endings of the part it replaces, so a file keeps its own and every byte
// outside the replaced parts is kept. With no CRLF in either, the file is
// edited exactly as before.

type editSpan struct{ start, end int }

func editBlock(target, old, new string, expected int) (map[string]any, error) {
	if old == "" {
		return nil, errors.New("old_string cannot be empty.")
	}
	b, e := os.ReadFile(target)
	if e != nil {
		return nil, e
	}
	current := string(b)
	crlf := strings.Contains(current, "\r\n") || strings.Contains(old, "\r\n")
	var spans []editSpan
	if crlf {
		spans = spansAsReadFileShows(current, old)
	} else {
		spans = exactSpans(current, old)
	}
	if len(spans) != expected {
		return nil, fmt.Errorf("Expected %d replacement(s) in %s, found %d. %sNo changes were written.",
			expected, target, len(spans), editHint(current, old, expected, len(spans)))
	}
	var next strings.Builder
	next.Grow(len(current) + len(spans)*len(new))
	last := 0
	for _, span := range spans {
		next.WriteString(current[last:span.start])
		replacement := new
		if crlf {
			replacement = withLineEnding(new, usesCRLF(current, span))
		}
		next.WriteString(replacement)
		last = span.end
	}
	next.WriteString(current[last:])
	result := next.String()
	if e = replaceText(target, []byte(result), false); e != nil {
		return nil, e
	}
	return map[string]any{"path": target, "replacements": len(spans), "bytes_before": len(current), "bytes_after": len(result), "atomic": true}, nil
}

// The places strings.Replace would replace, left to right, without overlap.
func exactSpans(text, old string) []editSpan {
	spans := []editSpan{}
	for from := 0; ; {
		at := strings.Index(text[from:], old)
		if at < 0 {
			return spans
		}
		start := from + at
		spans = append(spans, editSpan{start, start + len(old)})
		from = start + len(old)
	}
}

// The same in the file as read_file shows it (CRLF as LF), mapped back to the
// file's bytes in one walk, so that a matched line ending covers its whole CRLF.
func spansAsReadFileShows(text, old string) []editSpan {
	spans := exactSpans(strings.ReplaceAll(text, "\r\n", "\n"), strings.ReplaceAll(old, "\r\n", "\n"))
	file, shown := 0, 0
	// Where the shown byte at `to` starts in the file. Spans come left to right.
	walk := func(to int) int {
		for ; shown < to; shown++ {
			if text[file] == '\r' && file+1 < len(text) && text[file+1] == '\n' {
				file++
			}
			file++
		}
		return file
	}
	for i, span := range spans {
		spans[i] = editSpan{walk(span.start), walk(span.end)}
	}
	return spans
}

// Whether the replaced part ends its lines with CRLF: its first line ending,
// or, for a part within one line, the end of that line (or of the line
// before, on a last line without one).
func usesCRLF(text string, span editSpan) bool {
	endsWithCR := func(newline int) bool { return newline > 0 && text[newline-1] == '\r' }
	if i := strings.IndexByte(text[span.start:span.end], '\n'); i >= 0 {
		return endsWithCR(span.start + i)
	}
	if i := strings.IndexByte(text[span.end:], '\n'); i >= 0 {
		return endsWithCR(span.end + i)
	}
	if i := strings.LastIndexByte(text[:span.start], '\n'); i >= 0 {
		return endsWithCR(i)
	}
	return false
}

func withLineEnding(text string, crlf bool) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if crlf {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

// What to do next when old_string matched another number of places. It names
// lines by number and never quotes the file. Empty, or a sentence ending in a
// space, so the message stays one line ending in "No changes were written."
func editHint(text, old string, expected, found int) string {
	switch {
	case found > expected:
		return fmt.Sprintf("old_string matches %d places; include more of the lines around the one you mean, or set expected_replacements to %d. ", found, found)
	case found > 0:
		return fmt.Sprintf("old_string matches only %d place(s); read the file again, or set expected_replacements to %d. ", found, found)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	want := strings.Split(strings.ReplaceAll(old, "\r\n", "\n"), "\n")
	best, reached := -1, 0
	for i := range lines {
		if !lineFits(lines[i], want[0], 0, len(want)) {
			continue
		}
		k := 1
		for k < len(want) && i+k < len(lines) && lineFits(lines[i+k], want[k], k, len(want)) {
			k++
		}
		if k > reached {
			best, reached = i, k
		}
	}
	if best < 0 {
		for i := range lines {
			if lineFits(squeeze(lines[i]), squeeze(want[0]), 0, len(want)) {
				return fmt.Sprintf("The first line of old_string matches line %d only if spaces or tabs are ignored; copy the lines exactly as read_file shows them. ", i+1)
			}
		}
		return "The first line of old_string was not found; the file may have changed since it was read, so read it again. "
	}
	if best+reached >= len(lines) {
		return fmt.Sprintf("The first line of old_string is at line %d, but the file ends at line %d. ", best+1, len(lines))
	}
	if reached >= len(want) {
		return ""
	}
	line := best + reached
	if lineFits(squeeze(lines[line]), squeeze(want[reached]), reached, len(want)) {
		return fmt.Sprintf("The first line of old_string is at line %d, but line %d differs only in spaces or tabs; copy the lines exactly as read_file shows them. ", best+1, line+1)
	}
	return fmt.Sprintf("The first line of old_string is at line %d, but line %d differs; read the file again around that line. ", best+1, line+1)
}

// Whether a file line can hold line k of n of old_string: the first may start
// within the line and the last may end within it; lines between are whole.
func lineFits(line, part string, k, n int) bool {
	switch {
	case n == 1:
		return strings.Contains(line, part)
	case k == 0:
		return strings.HasSuffix(line, part)
	case k == n-1:
		return strings.HasPrefix(line, part)
	default:
		return line == part
	}
}

func squeeze(text string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, text)
}
