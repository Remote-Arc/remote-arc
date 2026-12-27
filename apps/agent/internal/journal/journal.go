package journal

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const MaxBytes = 5 * 1024 * 1024

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

type Journal struct {
	Dir    string
	Output io.Writer
	Color  bool // only interactive stdout; never the on-disk journal

	ready        sync.Once
	homes        []string
	window, file unblocked
}

// Log writes one line to the window, if there is one, and to the log file. It
// waits for neither longer than a moment, because calls log on their way.
func (j *Journal) Log(level, message string) {
	j.ready.Do(j.open)
	now := time.Now()
	clean := ansi.ReplaceAllString(message, "")
	for _, home := range j.homes {
		clean = hideHome(clean, home)
	}
	important := level == "error" || level == "warn"
	j.file.put(logLine(now, level, clean), important)
	if j.Output != nil {
		j.window.put(j.windowLine(now, level, clean), important)
	}
}

// Settle gives a slow log file a last moment before the program ends.
func (j *Journal) Settle() { j.file.settle(3 * time.Second) }

func (j *Journal) open() {
	j.homes = homes()
	j.file.write = j.appendFile
	j.file.resumed = func(held time.Duration, left int) string {
		return logLine(time.Now(), "warn", pauseNote("The log file", held, left))
	}
	j.window.write = func(lines []byte) { _, _ = j.Output.Write(lines) }
	j.window.resumed = func(held time.Duration, left int) string {
		note := pauseNote("The Agent's window", held, left)
		j.file.put(logLine(time.Now(), "warn", note), true)
		return j.windowLine(time.Now(), "warn", note)
	}
}

func (j *Journal) windowLine(at time.Time, level, clean string) string {
	if j.Color && os.Getenv("NO_COLOR") == "" {
		return FormatConsoleLine(at, level, clean, true)
	}
	return logLine(at, level, clean)
}

func logLine(at time.Time, level, clean string) string {
	return fmt.Sprintf("[%s] %-7s %s\n", at.Format("15:04:05"), level, clean)
}

// pauseNote is the line that explains a pause once it is over, and why the
// window or the file has a gap. Calls went on meanwhile.
func pauseNote(what string, held time.Duration, left int) string {
	note := fmt.Sprintf("%s took no text for %s; calls went on.", what, held.Round(time.Second))
	if left > 0 {
		note += fmt.Sprintf(" %d messages are missing there.", left)
	}
	return note
}

func (j *Journal) appendFile(lines []byte) {
	if os.MkdirAll(j.Dir, 0700) != nil {
		return
	}
	p := filepath.Join(j.Dir, "events.log")
	if s, e := os.Stat(p); e == nil && s.Size() > MaxBytes {
		_ = os.Remove(p + ".1")
		_ = os.Rename(p, p+".1")
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		_, _ = f.Write(lines)
		_ = f.Close()
	}
}
func (j *Journal) Tail(limit int) map[string]any {
	if limit < 20 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	p := filepath.Join(j.Dir, "events.log")
	f, e := os.Open(p)
	if e != nil {
		return map[string]any{"source": "local-device", "lines": []string{}, "total_bytes": 0, "truncated": false, "updated_at": nil}
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return map[string]any{"source": "local-device", "lines": []string{}, "total_bytes": 0, "truncated": false, "updated_at": nil}
	}
	start := max(int64(0), s.Size()-128*1024)
	b := make([]byte, s.Size()-start)
	n, _ := f.ReadAt(b, start)
	lines := strings.Split(string(b[:n]), "\n")
	if start > 0 && len(lines) > 0 {
		lines = lines[1:]
	}
	clean := []string{}
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			clean = append(clean, strings.TrimRight(l, "\r\t "))
		}
	}
	truncated := start > 0 || len(clean) > limit
	if len(clean) > limit {
		clean = clean[len(clean)-limit:]
	}
	return map[string]any{"source": "local-device", "lines": clean, "total_bytes": s.Size(), "truncated": truncated, "updated_at": s.ModTime().UTC().Format("2006-01-02T15:04:05.000Z")}
}
func (j *Journal) Read(cursor *int64) (int64, string) {
	f, e := os.Open(filepath.Join(j.Dir, "events.log"))
	if e != nil {
		if cursor != nil {
			return *cursor, ""
		}
		return 0, ""
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil {
		return 0, ""
	}
	start := max(int64(0), s.Size()-16384)
	if cursor != nil {
		start = *cursor
		if start > s.Size() {
			start = 0
		}
	}
	b := make([]byte, min(int64(65536), s.Size()-start))
	n, _ := f.ReadAt(b, start)
	text := string(b[:n])
	if cursor == nil {
		ls := strings.Split(text, "\n")
		if len(ls) > 21 {
			ls = ls[len(ls)-21:]
		}
		text = strings.Join(ls, "\n")
	}
	return start + int64(n), text
}
