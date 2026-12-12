package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/stoicismo/loglens/internal/logcore"
	"github.com/stoicismo/loglens/internal/prefs"
)

// Custom color names understood by GlassTheme. The level colours are
// registered here (rather than hard-coded in widgets) so a theme switch
// recolours log lines through the normal Fyne refresh path.
const (
	colorLevelError = fyne.ThemeColorName("loglens.level.error")
	colorLevelWarn  = fyne.ThemeColorName("loglens.level.warn")
	colorLevelInfo  = fyne.ThemeColorName("loglens.level.info")
	colorLevelDebug = fyne.ThemeColorName("loglens.level.debug")
)

func levelColorName(level logcore.Level) fyne.ThemeColorName {
	switch level {
	case logcore.LevelError:
		return colorLevelError
	case logcore.LevelWarn:
		return colorLevelWarn
	case logcore.LevelInfo:
		return colorLevelInfo
	case logcore.LevelDebug:
		return colorLevelDebug
	default:
		return theme.ColorNameForeground
	}
}

func rgba(r, g, b, a uint8) color.Color { return color.NRGBA{R: r, G: g, B: b, A: a} }

// glassColors returns the translucent surface palette for a variant. The
// window content draws a gradient behind everything, so semi-transparent
// surfaces read as frosted panels over it. This is translucency *inside*
// the window: Fyne has no OS backdrop-blur API, and loglens does not
// pretend otherwise.
func glassColors(dark bool) map[fyne.ThemeColorName]color.Color {
	if dark {
		return map[fyne.ThemeColorName]color.Color{
			theme.ColorNameBackground:        rgba(22, 24, 34, 215),
			theme.ColorNameMenuBackground:    rgba(38, 40, 56, 200),
			theme.ColorNameOverlayBackground: rgba(30, 32, 46, 225),
			theme.ColorNameInputBackground:   rgba(255, 255, 255, 22),
			theme.ColorNameButton:            rgba(255, 255, 255, 30),
			theme.ColorNameHover:             rgba(255, 255, 255, 48),
			theme.ColorNameSeparator:         rgba(255, 255, 255, 38),
			theme.ColorNameSelection:         rgba(122, 162, 255, 70),
			colorLevelError:                  rgba(255, 124, 124, 255),
			colorLevelWarn:                   rgba(255, 190, 92, 255),
			colorLevelInfo:                   rgba(125, 211, 252, 255),
			colorLevelDebug:                  rgba(196, 167, 255, 255),
		}
	}
	return map[fyne.ThemeColorName]color.Color{
		theme.ColorNameBackground:        rgba(255, 255, 255, 205),
		theme.ColorNameMenuBackground:    rgba(255, 255, 255, 185),
		theme.ColorNameOverlayBackground: rgba(255, 255, 255, 220),
		theme.ColorNameInputBackground:   rgba(0, 0, 0, 14),
		theme.ColorNameButton:            rgba(0, 0, 0, 18),
		theme.ColorNameHover:             rgba(0, 0, 0, 30),
		theme.ColorNameSeparator:         rgba(0, 0, 0, 34),
		theme.ColorNameSelection:         rgba(59, 110, 246, 55),
		colorLevelError:                  rgba(200, 30, 30, 255),
		colorLevelWarn:                   rgba(176, 106, 0, 255),
		colorLevelInfo:                   rgba(30, 100, 190, 255),
		colorLevelDebug:                  rgba(109, 40, 217, 255),
	}
}

// ResolveVariant maps a stored preference (possibly "system") to the
// concrete variant Fyne should use, given the OS variant.
func ResolveVariant(pref prefs.ThemePreference, systemVariant fyne.ThemeVariant) fyne.ThemeVariant {
	switch pref {
	case prefs.ThemeDark:
		return theme.VariantDark
	case prefs.ThemeLight:
		return theme.VariantLight
	default:
		return systemVariant
	}
}

func isDarkVariant(v fyne.ThemeVariant) bool {
	return v == theme.VariantDark
}

// GlassTheme wraps Fyne's default theme, forcing the requested variant and
// substituting translucent surface colours. Everything not overridden —
// fonts, icons, sizes, primary colour — delegates to the default theme so
// platform conventions still apply.
type GlassTheme struct {
	pref  prefs.ThemePreference
	base  fyne.Theme
	dark  map[fyne.ThemeColorName]color.Color
	light map[fyne.ThemeColorName]color.Color
}

func NewGlassTheme(pref prefs.ThemePreference) *GlassTheme {
	if !pref.Valid() {
		pref = prefs.ThemeSystem
	}
	return &GlassTheme{
		pref:  pref,
		base:  theme.DefaultTheme(),
		dark:  glassColors(true),
		light: glassColors(false),
	}
}

func (t *GlassTheme) effective(variant fyne.ThemeVariant) fyne.ThemeVariant {
	switch t.pref {
	case prefs.ThemeDark:
		return theme.VariantDark
	case prefs.ThemeLight:
		return theme.VariantLight
	default:
		return variant
	}
}

func (t *GlassTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	effective := t.effective(variant)
	palette := t.light
	if isDarkVariant(effective) {
		palette = t.dark
	}
	if c, ok := palette[name]; ok {
		return c
	}
	return t.base.Color(name, effective)
}

func (t *GlassTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *GlassTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *GlassTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}

// gradientColors returns the backdrop gradient endpoints for a variant.
func gradientColors(dark bool) (from, to color.Color) {
	if dark {
		return rgba(24, 28, 48, 255), rgba(46, 32, 58, 255)
	}
	return rgba(216, 228, 245, 255), rgba(245, 224, 238, 255)
}
