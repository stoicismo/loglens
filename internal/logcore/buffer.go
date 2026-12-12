package logcore

// Buffer retains at most maxLines lines, dropping the oldest first.
// It is not safe for concurrent use; Tailer serializes access.
type Buffer struct {
	maxLines int
	lines    []Line
	total    int64
}

func NewBuffer(maxLines int) *Buffer {
	if maxLines < 1 {
		maxLines = 1
	}
	return &Buffer{maxLines: maxLines}
}

func (b *Buffer) Append(texts []string) {
	for _, text := range texts {
		b.total++
		b.lines = append(b.lines, Line{
			Number: b.total,
			Text:   text,
			Level:  DetectLevel(text),
		})
	}
	if len(b.lines) > b.maxLines {
		// Copy the retained window so the dropped prefix does not keep
		// the whole backing array alive forever.
		retained := make([]Line, b.maxLines)
		copy(retained, b.lines[len(b.lines)-b.maxLines:])
		b.lines = retained
	}
}

func (b *Buffer) Reset() {
	b.lines = nil
	b.total = 0
}

func (b *Buffer) Lines() []Line {
	out := make([]Line, len(b.lines))
	copy(out, b.lines)
	return out
}

func (b *Buffer) Len() int { return len(b.lines) }

func (b *Buffer) Total() int64 { return b.total }
