package logcore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.log")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func appendFile(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
}

func texts(lines []Line) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = line.Text
	}
	return out
}

func TestOpenReadsWholeSmallFile(t *testing.T) {
	path := writeFile(t, "first\nsecond\nthird\n")
	tailer, err := Open(path, 5000)
	if err != nil {
		t.Fatal(err)
	}
	got := texts(tailer.Snapshot())
	want := []string{"first", "second", "third"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
	if tailer.Snapshot()[1].Number != 2 {
		t.Fatalf("line numbers wrong: %+v", tailer.Snapshot())
	}
}

func TestOpenKeepsOnlyTailWindow(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
	}
	path := writeFile(t, sb.String())
	tailer, err := Open(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := texts(tailer.Snapshot())
	if len(got) != 10 || got[0] != "line 91" || got[9] != "line 100" {
		t.Fatalf("unexpected tail window: %q", got)
	}
}

func TestOpenPartialLastLineBecomesPending(t *testing.T) {
	path := writeFile(t, "complete\npartial with no newline")
	tailer, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := texts(tailer.Snapshot()); len(got) != 1 || got[0] != "complete" {
		t.Fatalf("got %q", got)
	}
	appendFile(t, path, " finished\n")
	n, rotated, err := tailer.Poll()
	if err != nil || rotated || n != 1 {
		t.Fatalf("poll: n=%d rotated=%v err=%v", n, rotated, err)
	}
	got := texts(tailer.Snapshot())
	if got[1] != "partial with no newline finished" {
		t.Fatalf("pending line not completed: %q", got)
	}
}

func TestPollAppendsOnlyNewLines(t *testing.T) {
	path := writeFile(t, "one\n")
	tailer, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	appendFile(t, path, "two\nthree\n")
	n, rotated, err := tailer.Poll()
	if err != nil || rotated || n != 2 {
		t.Fatalf("poll: n=%d rotated=%v err=%v", n, rotated, err)
	}
	got := texts(tailer.Snapshot())
	if len(got) != 3 || got[2] != "three" {
		t.Fatalf("got %q", got)
	}
	// A second poll with no growth is a no-op.
	n, _, err = tailer.Poll()
	if err != nil || n != 0 {
		t.Fatalf("idle poll: n=%d err=%v", n, err)
	}
}

func TestPollDetectsTruncationRotation(t *testing.T) {
	path := writeFile(t, "old line one\nold line two\nold line three\n")
	tailer, err := Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate rotation: a new, shorter file replaces the old one.
	if err := os.WriteFile(path, []byte("fresh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n, rotated, err := tailer.Poll()
	if err != nil || !rotated || n != 1 {
		t.Fatalf("poll: n=%d rotated=%v err=%v", n, rotated, err)
	}
	got := texts(tailer.Snapshot())
	if len(got) != 1 || got[0] != "fresh" {
		t.Fatalf("expected restarted view, got %q", got)
	}
}

func TestBufferRetainsBoundedWindow(t *testing.T) {
	path := writeFile(t, "")
	tailer, err := Open(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	appendFile(t, path, "1\n2\n3\n4\n5\n")
	if _, _, err := tailer.Poll(); err != nil {
		t.Fatal(err)
	}
	got := texts(tailer.Snapshot())
	if strings.Join(got, ",") != "3,4,5" {
		t.Fatalf("got %q", got)
	}
	stats := tailer.Stats()
	if stats.Retained != 3 || stats.Total != 5 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestOpenMissingAndDirectory(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "missing.log"), 10); err == nil {
		t.Fatal("expected error for missing file")
	}
	if _, err := Open(t.TempDir(), 10); err == nil {
		t.Fatal("expected error for directory")
	}
}

func TestCRLFLineEndings(t *testing.T) {
	path := writeFile(t, "one\r\ntwo\r\n")
	tailer, err := Open(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	got := texts(tailer.Snapshot())
	if got[0] != "one" || got[1] != "two" {
		t.Fatalf("CR not trimmed: %q", got)
	}
}
