package logcore

import "strings"

// Filter selects which lines are shown. Unclassified lines (stack traces,
// continuations, plain output) always pass the level check: hiding them
// would make filtered views misleading exactly when they matter most.
type Filter struct {
	Query     string
	ShowDebug bool
	ShowInfo  bool
	ShowWarn  bool
	ShowError bool
}

func DefaultFilter() Filter {
	return Filter{ShowDebug: true, ShowInfo: true, ShowWarn: true, ShowError: true}
}

func (f Filter) levelEnabled(level Level) bool {
	switch level {
	case LevelDebug:
		return f.ShowDebug
	case LevelWarn:
		return f.ShowWarn
	case LevelError:
		return f.ShowError
	case LevelInfo:
		return f.ShowInfo
	default:
		return true
	}
}

func (f Filter) Matches(line Line) bool {
	if !f.levelEnabled(line.Level) {
		return false
	}
	query := strings.TrimSpace(f.Query)
	if query == "" {
		return true
	}
	return strings.Contains(strings.ToLower(line.Text), strings.ToLower(query))
}

func FilterLines(lines []Line, f Filter) []Line {
	out := make([]Line, 0, len(lines))
	for _, line := range lines {
		if f.Matches(line) {
			out = append(out, line)
		}
	}
	return out
}
