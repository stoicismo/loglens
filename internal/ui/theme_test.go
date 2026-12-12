package ui

import (
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/stoicismo/loglens/internal/prefs"
)

// Fyne's built-in theme consults the current app for the primary colour,
// so colour lookups need a started (headless) app.
func TestMain(m *testing.M) {
	_ = test.NewApp()
	os.Exit(m.Run())
}

func alphaOf(c interface {
	RGBA() (uint32, uint32, uint32, uint32)
}) uint32 {
	_, _, _, a := c.RGBA()
	return a >> 8
}

func TestResolveVariant(t *testing.T) {
	if got := ResolveVariant(prefs.ThemeDark, theme.VariantLight); got != theme.VariantDark {
		t.Fatalf("dark pref: got %v", got)
	}
	if got := ResolveVariant(prefs.ThemeLight, theme.VariantDark); got != theme.VariantLight {
		t.Fatalf("light pref: got %v", got)
	}
	if got := ResolveVariant(prefs.ThemeSystem, theme.VariantDark); got != theme.VariantDark {
		t.Fatalf("system pref should follow OS dark: got %v", got)
	}
	if got := ResolveVariant(prefs.ThemeSystem, theme.VariantLight); got != theme.VariantLight {
		t.Fatalf("system pref should follow OS light: got %v", got)
	}
}

func TestGlassThemeOverridesAreTranslucent(t *testing.T) {
	for _, pref := range []prefs.ThemePreference{prefs.ThemeDark, prefs.ThemeLight} {
		gt := NewGlassTheme(pref)
		for _, name := range []fyne.ThemeColorName{
			theme.ColorNameBackground,
			theme.ColorNameMenuBackground,
			theme.ColorNameInputBackground,
			theme.ColorNameButton,
		} {
			c := gt.Color(name, theme.VariantDark)
			if alphaOf(asRGBA(c)) == 255 {
				t.Errorf("%s in %s theme is opaque, want translucent", name, pref)
			}
		}
	}
}

type rgbaColor interface {
	RGBA() (uint32, uint32, uint32, uint32)
}

func asRGBA(c interface{}) rgbaColor {
	if rc, ok := c.(rgbaColor); ok {
		return rc
	}
	return nil
}

func TestGlassThemeForcesVariantForBaseColors(t *testing.T) {
	darkForced := NewGlassTheme(prefs.ThemeDark)
	got := darkForced.Color(theme.ColorNameForeground, theme.VariantLight)
	want := theme.DefaultTheme().Color(theme.ColorNameForeground, theme.VariantDark)
	gr, gg, gb, _ := got.RGBA()
	wr, wg, wb, _ := want.RGBA()
	if gr != wr || gg != wg || gb != wb {
		t.Fatalf("forced dark foreground = %v, want dark-variant %v", got, want)
	}
}

func TestGlassThemeLevelColorsDifferByVariant(t *testing.T) {
	gt := NewGlassTheme(prefs.ThemeSystem)
	darkErr := gt.Color(colorLevelError, theme.VariantDark)
	lightErr := gt.Color(colorLevelError, theme.VariantLight)
	dr, _, _, _ := darkErr.RGBA()
	lr, _, _, _ := lightErr.RGBA()
	if dr == lr {
		t.Fatal("level error colour should differ between variants")
	}
}
