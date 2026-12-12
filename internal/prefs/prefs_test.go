package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	p, err := Load(filepath.Join(t.TempDir(), "nope.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p != Defaults() {
		t.Fatalf("got %+v want defaults %+v", p, Defaults())
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "preferences.json")
	want := Preferences{Theme: ThemeDark, LastFile: "/var/log/app.log", Follow: false}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	// Overwriting an existing file works (atomic rename over it).
	if err := Save(path, Preferences{Theme: ThemeLight, Follow: true}); err != nil {
		t.Fatal(err)
	}
	got, _ = Load(path)
	if got.Theme != ThemeLight {
		t.Fatalf("overwrite failed: %+v", got)
	}
}

func TestLoadMalformedReturnsDefaultsAndError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err == nil {
		t.Fatal("expected parse error")
	}
	if p != Defaults() {
		t.Fatalf("expected defaults, got %+v", p)
	}
}

func TestLoadInvalidThemeFallsBackToSystem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(path, []byte(`{"theme":"rainbow","follow":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Theme != ThemeSystem {
		t.Fatalf("theme = %q", p.Theme)
	}
}
