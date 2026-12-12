package logcore

import "testing"

func TestDetectLevel(t *testing.T) {
	cases := []struct {
		line string
		want Level
	}{
		{"2026-01-01 INFO server started", LevelInfo},
		{"[ERROR] connection failed", LevelError},
		{"level=warn retrying", LevelWarn},
		{"DEBUG cache hit", LevelDebug},
		{"FATAL cannot continue", LevelError},
		{"TRACE entering handler", LevelDebug},
		{"Warning: disk almost full", LevelWarn},
		{"plain output with no marker", LevelUnknown},
		{"information only, nothing else", LevelUnknown},
		{"terror watch scheduled", LevelUnknown},
		{"", LevelUnknown},
	}
	for _, tc := range cases {
		if got := DetectLevel(tc.line); got != tc.want {
			t.Errorf("DetectLevel(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestFilterLevelsAndQuery(t *testing.T) {
	lines := []Line{
		{Number: 1, Text: "INFO listening on 8080", Level: LevelInfo},
		{Number: 2, Text: "ERROR database unreachable", Level: LevelError},
		{Number: 3, Text: "  at pkg.Func() file.go:42", Level: LevelUnknown},
		{Number: 4, Text: "DEBUG cache hit", Level: LevelDebug},
	}
	f := DefaultFilter()
	if got := FilterLines(lines, f); len(got) != 4 {
		t.Fatalf("default filter kept %d lines", len(got))
	}

	f.ShowError = false
	got := FilterLines(lines, f)
	// Error hidden, but the unclassified continuation line stays.
	if len(got) != 3 {
		t.Fatalf("expected 3 lines, got %+v", got)
	}
	for _, line := range got {
		if line.Level == LevelError {
			t.Fatalf("error line leaked: %+v", line)
		}
	}

	f = DefaultFilter()
	f.Query = "DATABASE"
	got = FilterLines(lines, f)
	if len(got) != 1 || got[0].Number != 2 {
		t.Fatalf("query filter: %+v", got)
	}
}

func TestBufferNumbersLinesAfterTrim(t *testing.T) {
	buf := NewBuffer(3)
	buf.Append([]string{"a", "b", "c", "d", "e"})
	lines := buf.Lines()
	if len(lines) != 3 || lines[0].Number != 3 || lines[2].Number != 5 {
		t.Fatalf("lines: %+v", lines)
	}
	if buf.Total() != 5 {
		t.Fatalf("total = %d", buf.Total())
	}
}
