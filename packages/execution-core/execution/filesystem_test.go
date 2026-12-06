package execution

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestTextFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	target := filepath.Join(t.TempDir(), "document")
	check := func(want os.FileMode) {
		t.Helper()
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Fatalf("mode %o, want %o", got, want)
		}
	}
	if _, err := writeText(target, "hello", "rewrite"); err != nil {
		t.Fatal(err)
	}
	check(0600)
	if err := os.Chmod(target, 0750); err != nil {
		t.Fatal(err)
	}
	if _, err := editBlock(target, "hello", "edited", 1); err != nil {
		t.Fatal(err)
	}
	check(0750)
	if _, err := writeText(target, "saved", "rewrite"); err != nil {
		t.Fatal(err)
	}
	check(0750)
	if _, err := writeText(target, "private", "private"); err != nil {
		t.Fatal(err)
	}
	check(0600)
}

func TestStatTimestampMatchesNodeMillisecondRounding(t *testing.T) {
	for _, test := range []struct {
		nanos int64
		want  string
	}{
		{499999, "1970-01-01T00:00:00.000Z"},
		{500000, "1970-01-01T00:00:00.001Z"},
		{999999500, "1970-01-01T00:00:01.000Z"},
		{-500000, "1970-01-01T00:00:00.000Z"},
		{-500001, "1969-12-31T23:59:59.999Z"},
	} {
		if got := statTimestamp(time.Unix(0, test.nanos)); got != test.want {
			t.Errorf("timestamp(%d) = %s, want %s", test.nanos, got, test.want)
		}
	}
}
