package prefs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ThemePreference selects the interface variant: follow the OS, or force
// one. Values are persisted so a restart restores the user's choice.
type ThemePreference string

const (
	ThemeSystem ThemePreference = "system"
	ThemeDark   ThemePreference = "dark"
	ThemeLight  ThemePreference = "light"
)

func (t ThemePreference) Valid() bool {
	switch t {
	case ThemeSystem, ThemeDark, ThemeLight:
		return true
	default:
		return false
	}
}

// Preferences are the persisted user choices. Stored as JSON under the OS
// user config directory (loglens/preferences.json).
type Preferences struct {
	Theme    ThemePreference `json:"theme"`
	LastFile string          `json:"last_file,omitempty"`
	Follow   bool            `json:"follow"`
}

func Defaults() Preferences {
	return Preferences{Theme: ThemeSystem, Follow: true}
}

// Path returns the default preferences file location.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "loglens", "preferences.json"), nil
}

// Load reads preferences from path. A missing file yields defaults with a
// nil error (first run). A malformed file also yields defaults, plus the
// error so callers can surface it without losing the session.
func Load(path string) (Preferences, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Defaults(), nil
		}
		return Defaults(), fmt.Errorf("read preferences: %w", err)
	}
	var p Preferences
	if err := json.Unmarshal(data, &p); err != nil {
		return Defaults(), fmt.Errorf("parse preferences: %w", err)
	}
	if !p.Theme.Valid() {
		p.Theme = ThemeSystem
	}
	return p, nil
}

// Save writes preferences atomically via a temp file in the same
// directory, so a crash mid-write cannot leave a half-written file.
func Save(path string, p Preferences) error {
	if !p.Theme.Valid() {
		p.Theme = ThemeSystem
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create preferences directory: %w", err)
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encode preferences: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, "preferences-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temporary preferences: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write preferences: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close preferences: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace preferences: %w", err)
	}
	return nil
}
