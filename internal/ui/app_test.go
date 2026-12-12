package ui

import (
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/stoicismo/loglens/internal/logcore"
	"github.com/stoicismo/loglens/internal/prefs"
)

// newTestApp builds the full window headlessly (Fyne's test driver, no
// display required) so construction and theme switching are covered by
// the normal test run, including on headless CI runners.
func newTestApp(t *testing.T) *App {
	t.Helper()
	fyneApp := test.NewApp()
	p := prefs.Defaults()
	p.Theme = prefs.ThemeDark
	fyneApp.Settings().SetTheme(NewGlassTheme(p.Theme))

	a := &App{
		fyneApp: fyneApp,
		prefs:   p,
		filter:  logcore.DefaultFilter(),
		follow:  true,
		stopCh:  make(chan struct{}),
	}
	a.window = test.NewWindow(widget.NewLabel("placeholder"))
	a.buildUI()
	a.ready = true
	return a
}

func TestBuildUIAndPopulateFromTailer(t *testing.T) {
	a := newTestApp(t)

	path := filepath.Join(t.TempDir(), "app.log")
	content := "INFO started\nERROR failed\nWARN retrying\nplain continuation\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	tailer, err := logcore.Open(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	a.setTailer(tailer)
	a.showCenter(a.list)
	a.refreshFromTailer(true)

	if len(a.viewLines) != 4 {
		t.Fatalf("expected 4 view lines, got %d", len(a.viewLines))
	}
	if a.list.Length() != 4 {
		t.Fatalf("list length = %d", a.list.Length())
	}

	// Hiding errors keeps the unclassified continuation line.
	a.updateFilter(func(f *logcore.Filter) { f.ShowError = false })
	if len(a.viewLines) != 3 {
		t.Fatalf("expected 3 view lines after hiding errors, got %d", len(a.viewLines))
	}
	for _, line := range a.viewLines {
		if line.Level == logcore.LevelError {
			t.Fatalf("error line visible: %+v", line)
		}
	}
}

func TestApplyThemeSwitchesWithoutPanic(t *testing.T) {
	a := newTestApp(t)
	a.applyTheme(prefs.ThemeLight)
	if a.prefs.Theme != prefs.ThemeLight {
		t.Fatalf("theme = %q", a.prefs.Theme)
	}
	if len(a.rootStack.Objects) == 0 || a.rootStack.Objects[0] == nil {
		t.Fatal("gradient layer missing after theme switch")
	}
	a.applyTheme(prefs.ThemeDark)
	a.applyTheme(prefs.ThemeSystem)
}
