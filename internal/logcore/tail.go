package logcore

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const (
	readChunkSize    = 32 * 1024
	maxPollReadBytes = 32 * 1024 * 1024
	maxTailReadBytes = 64 * 1024 * 1024
	defaultMaxLines  = 5000
)

// Tailer follows a log file by polling. It keeps no open handle between
// polls, so writers on Windows are not blocked by a held read lock, and a
// replaced file is picked up when its size drops below the read offset.
type Tailer struct {
	mu      sync.Mutex
	path    string
	offset  int64
	pending string
	buffer  *Buffer
}

type Stats struct {
	Path     string
	Size     int64
	Retained int
	Total    int64
	Offset   int64
}

func Open(path string, maxLines int) (*Tailer, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory", path)
	}
	if maxLines < 1 {
		maxLines = defaultMaxLines
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	texts, pending, err := readTail(file, info.Size(), maxLines)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	t := &Tailer{
		path:    path,
		offset:  info.Size(),
		pending: pending,
		buffer:  NewBuffer(maxLines),
	}
	t.buffer.Append(texts)
	return t, nil
}

func (t *Tailer) Path() string { return t.path }

// Snapshot returns a copy of the retained lines.
func (t *Tailer) Snapshot() []Line {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buffer.Lines()
}

// SnapshotFiltered returns retained lines passing the filter.
func (t *Tailer) SnapshotFiltered(f Filter) []Line {
	t.mu.Lock()
	defer t.mu.Unlock()
	return FilterLines(t.buffer.Lines(), f)
}

func (t *Tailer) Stats() Stats {
	t.mu.Lock()
	defer t.mu.Unlock()
	var size int64
	if info, err := os.Stat(t.path); err == nil {
		size = info.Size()
	}
	return Stats{
		Path:     t.path,
		Size:     size,
		Retained: t.buffer.Len(),
		Total:    t.buffer.Total(),
		Offset:   t.offset,
	}
}

// Poll reads any bytes appended since the last poll. It returns how many
// new lines were retained and whether a rotation/truncation was detected
// (size shrank below the offset), in which case the view restarts from
// the new file's tail.
func (t *Tailer) Poll() (newLines int, rotated bool, err error) {
	info, err := os.Stat(t.path)
	if err != nil {
		return 0, false, fmt.Errorf("stat %s: %w", t.path, err)
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if info.Size() < t.offset {
		texts, pending, readErr := func() ([]string, string, error) {
			f, openErr := os.Open(t.path)
			if openErr != nil {
				return nil, "", openErr
			}
			defer f.Close()
			return readTail(f, info.Size(), t.buffer.maxLines)
		}()
		if readErr != nil {
			return 0, true, fmt.Errorf("read rotated %s: %w", t.path, readErr)
		}
		t.buffer.Reset()
		t.buffer.Append(texts)
		t.pending = pending
		t.offset = info.Size()
		return len(texts), true, nil
	}

	if info.Size() == t.offset {
		return 0, false, nil
	}

	file, err := os.Open(t.path)
	if err != nil {
		return 0, false, fmt.Errorf("open %s: %w", t.path, err)
	}
	growth := info.Size() - t.offset
	readFrom := t.offset
	skipped := false
	if growth > maxPollReadBytes {
		skipped = true
		// A burst larger than the cap: skip to the last chunk rather
		// than loading an unbounded amount into memory.
		readFrom = info.Size() - maxPollReadBytes
	}
	if _, seekErr := file.Seek(readFrom, io.SeekStart); seekErr != nil {
		file.Close()
		return 0, false, fmt.Errorf("seek %s: %w", t.path, seekErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, info.Size()-readFrom))
	file.Close()
	if readErr != nil {
		return 0, false, fmt.Errorf("read %s: %w", t.path, readErr)
	}
	t.offset = info.Size()

	combined := t.pending + string(data)
	t.pending = ""
	parts := strings.Split(combined, "\n")
	// The final element is either the pending partial line or the empty
	// artifact after a trailing newline; neither is a complete line.
	if !strings.HasSuffix(combined, "\n") {
		t.pending = parts[len(parts)-1]
	}
	parts = parts[:len(parts)-1]
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		texts = append(texts, strings.TrimSuffix(part, "\r"))
	}
	if skipped && len(texts) > 0 {
		// Skipped a partial first line when jumping ahead.
		texts = texts[1:]
	}
	t.buffer.Append(texts)
	return len(texts), false, nil
}

// readTail returns the last maxLines complete lines of a file of the given
// size, reading backwards in chunks, plus any trailing partial line.
func readTail(file *os.File, size int64, maxLines int) ([]string, string, error) {
	if size == 0 {
		return nil, "", nil
	}
	var chunks [][]byte
	start := size
	newlines := 0
	for start > 0 && newlines <= maxLines {
		chunkSize := int64(readChunkSize)
		if start < chunkSize {
			chunkSize = start
		}
		start -= chunkSize
		buf := make([]byte, chunkSize)
		if _, err := file.ReadAt(buf, start); err != nil && err != io.EOF {
			return nil, "", err
		}
		chunks = append(chunks, buf)
		newlines += countNewlines(buf)
		if size-start > maxTailReadBytes {
			// A file of fewer than maxLines enormous lines: stop
			// rather than reading the whole file into memory. The
			// retained window is then approximate.
			break
		}
	}
	// Reassemble oldest chunk first.
	content := make([]byte, 0, size-start)
	for i := len(chunks) - 1; i >= 0; i-- {
		content = append(content, chunks[i]...)
	}
	text := string(content)
	parts := strings.Split(text, "\n")
	pending := ""
	if !strings.HasSuffix(text, "\n") {
		pending = parts[len(parts)-1]
	}
	parts = parts[:len(parts)-1]
	if start > 0 && len(parts) > 0 {
		// First segment is a partial line cut by the tail window.
		parts = parts[1:]
	}
	if len(parts) > maxLines {
		parts = parts[len(parts)-maxLines:]
	}
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		texts = append(texts, strings.TrimSuffix(part, "\r"))
	}
	return texts, pending, nil
}

func countNewlines(b []byte) int {
	n := 0
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	return n
}
