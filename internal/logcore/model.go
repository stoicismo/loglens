package logcore

import "strings"

// Level is the severity classified from a log line's text.
type Level int

const (
	LevelUnknown Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// Line is one retained log line with its 1-based number in the file
// segment currently being viewed.
type Line struct {
	Number int64
	Text   string
	Level  Level
}

type levelMarker struct {
	text  string
	level Level
}

// Ordered by severity so "FATAL" and "ERR"-style markers win ties at the
// same position; the earliest marker in the line otherwise decides.
var levelMarkers = []levelMarker{
	{"FATAL", LevelError},
	{"ERROR", LevelError},
	{"WARN", LevelWarn},
	{"WARNING", LevelWarn},
	{"INFO", LevelInfo},
	{"DEBUG", LevelDebug},
	{"TRACE", LevelDebug},
}

func isWordByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('A' <= b && b <= 'Z') || ('a' <= b && b <= 'z')
}

// DetectLevel classifies a line by the earliest level marker it contains.
// Markers must stand on word boundaries so "information" does not match
// INFO and "terror" does not match ERROR. Matching is case-insensitive.
func DetectLevel(line string) Level {
	upper := strings.ToUpper(line)
	bestPos := -1
	bestLevel := LevelUnknown
	bestSeverity := -1
	for _, marker := range levelMarkers {
		for searchFrom := 0; ; {
			idx := strings.Index(upper[searchFrom:], marker.text)
			if idx < 0 {
				break
			}
			pos := searchFrom + idx
			beforeOK := pos == 0 || !isWordByte(upper[pos-1])
			afterIdx := pos + len(marker.text)
			afterOK := afterIdx >= len(upper) || !isWordByte(upper[afterIdx])
			if beforeOK && afterOK {
				severity := int(marker.level)
				if bestPos == -1 || pos < bestPos || (pos == bestPos && severity > bestSeverity) {
					bestPos = pos
					bestLevel = marker.level
					bestSeverity = severity
				}
				break
			}
			searchFrom = pos + 1
		}
	}
	return bestLevel
}
