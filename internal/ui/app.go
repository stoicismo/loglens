package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/stoicismo/loglens/internal/logcore"
	"github.com/stoicismo/loglens/internal/prefs"
)

const (
	maxRetainedLines = 5000
	pollInterval     = 500 * time.Millisecond
	appID            = "dev.espone.loglens"
)

// App is the whole loglens window and its state. Widget mutations happen
// on the Fyne main thread (directly or via fyne.Do); the poll goroutine
// only reads snapshots and hands finished work back.
type App struct {
	fyneApp fyne.App
	window  fyne.Window

	prefsPath string
	prefs     prefs.Preferences

	// stateMu guards tailer/filter/follow/filterGen, which the poll
	// goroutine reads while UI callbacks write them.
	stateMu   sync.RWMutex
	tailer    *logcore.Tailer
	filter    logcore.Filter
	filterGen int64
	follow    bool

	viewLines []logcore.Line // main thread only

	searchEntry   *widget.Entry
	levelGroup    *widget.CheckGroup
	followCheck   *widget.Check
	themeSelect   *widget.Select
	fileLabel     *widget.Label
	statusLabel   *widget.Label
	errorText     *widget.RichText
	errorCard     *widget.Card
	list          *widget.List
	centerStack   *fyne.Container
	progress      *widget.ProgressBarInfinite
	rootStack     *fyne.Container
	openGen       int64
	lastPollError string

	stopCh chan struct{}
	ready  bool
}

func Run() {
	a := newApp()
	a.run()
}

func newApp() *App {
	p := prefs.Defaults()
	prefsPath, pathErr := prefs.Path()
	if pathErr == nil {
		// Load returns defaults alongside any error, so a corrupt
		// preferences file degrades to defaults instead of no window.
		p, _ = prefs.Load(prefsPath)
	}
	return &App{
		prefsPath: prefsPath,
		prefs:     p,
		filter:    logcore.DefaultFilter(),
		follow:    p.Follow,
		stopCh:    make(chan struct{}),
	}
}

func (a *App) run() {
	fa := fyneapp.NewWithID(appID)
	a.fyneApp = fa
	fa.Settings().SetTheme(NewGlassTheme(a.prefs.Theme))

	w := fa.NewWindow("loglens")
	a.window = w
	w.SetIcon(theme.ListIcon())

	a.buildUI()
	a.ready = true

	w.Canvas().AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyO,
		Modifier: fyne.KeyModifierControl,
	}, func(fyne.Shortcut) { a.showOpenDialog() })
	w.Canvas().AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyF,
		Modifier: fyne.KeyModifierControl,
	}, func(fyne.Shortcut) { a.window.Canvas().Focus(a.searchEntry) })

	w.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		for _, uri := range uris {
			if uri.Path() != "" {
				a.openFile(uri.Path())
				return
			}
		}
	})
	w.SetOnClosed(func() { close(a.stopCh) })

	w.Resize(fyne.NewSize(980, 640))
	w.CenterOnScreen()

	go a.pollLoop()

	if len(os.Args) > 1 && os.Args[1] != "" {
		a.openFile(os.Args[1])
	} else if a.prefs.LastFile != "" {
		a.openFile(a.prefs.LastFile)
	}

	w.ShowAndRun()
}

func (a *App) buildUI() {
	title := widget.NewLabel("loglens")
	title.TextStyle = fyne.TextStyle{Bold: true}
	a.fileLabel = widget.NewLabel("No file open")
	a.fileLabel.Truncation = fyne.TextTruncateEllipsis

	openButton := widget.NewButtonWithIcon("Open log file", theme.FileIcon(), a.showOpenDialog)

	header := widget.NewCard("", "", container.NewBorder(nil, nil, nil,
		container.NewHBox(openButton),
		container.NewVBox(title, a.fileLabel),
	))

	a.searchEntry = widget.NewEntry()
	a.searchEntry.SetPlaceHolder("Search loaded lines")
	a.searchEntry.OnChanged = func(text string) {
		a.updateFilter(func(f *logcore.Filter) { f.Query = text })
	}

	a.followCheck = widget.NewCheck("Follow", func(checked bool) {
		a.setFollow(checked)
		a.prefs.Follow = checked
		if a.ready {
			a.savePrefs()
		}
		if checked {
			a.refreshFromTailer(true)
		}
	})
	a.followCheck.SetChecked(a.follow)

	toolbar := widget.NewCard("", "", container.NewBorder(nil, nil,
		nil, a.followCheck, a.searchEntry))

	a.levelGroup = widget.NewCheckGroup(
		[]string{"Debug", "Info", "Warn", "Error"},
		func(selected []string) {
			a.updateFilter(func(f *logcore.Filter) {
				f.ShowDebug = contains(selected, "Debug")
				f.ShowInfo = contains(selected, "Info")
				f.ShowWarn = contains(selected, "Warn")
				f.ShowError = contains(selected, "Error")
			})
		},
	)
	a.levelGroup.Horizontal = true
	a.levelGroup.SetSelected([]string{"Debug", "Info", "Warn", "Error"})

	themeCaption := widget.NewLabel("Theme")
	a.themeSelect = widget.NewSelect(
		[]string{"System", "Dark", "Light"},
		func(selected string) { a.applyTheme(themePrefFromLabel(selected)) },
	)
	a.themeSelect.SetSelected(themeLabel(a.prefs.Theme))

	hint := widget.NewLabel("Unclassified lines (stack traces, continuations) are always shown. Ctrl+O opens a file.")
	hint.TextStyle = fyne.TextStyle{Italic: true}

	filterBar := widget.NewCard("", "", container.NewBorder(nil, nil,
		container.NewHBox(themeCaption, a.themeSelect),
		nil,
		container.NewVBox(a.levelGroup, hint),
	))

	a.statusLabel = widget.NewLabel("Ready")
	a.errorText = widget.NewRichText()
	a.errorText.Truncation = fyne.TextTruncateEllipsis
	a.errorCard = widget.NewCard("", "", a.errorText)
	a.errorCard.Hide()

	a.list = widget.NewList(
		func() int { return len(a.viewLines) },
		func() fyne.CanvasObject {
			return widget.NewRichText()
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			a.updateListItem(id, obj)
		},
	)

	a.progress = widget.NewProgressBarInfinite()
	a.progress.Hide()
	a.centerStack = container.NewStack()
	a.showCenter(a.emptyState())

	footer := widget.NewCard("", "", a.statusLabel)

	content := container.NewBorder(
		container.NewVBox(header, toolbar, filterBar, a.errorCard),
		footer,
		nil, nil,
		a.centerStack,
	)

	a.rootStack = container.NewStack(a.newGradient(), container.NewPadded(content))
	a.window.SetContent(a.rootStack)
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func themeLabel(pref prefs.ThemePreference) string {
	switch pref {
	case prefs.ThemeDark:
		return "Dark"
	case prefs.ThemeLight:
		return "Light"
	default:
		return "System"
	}
}

func themePrefFromLabel(label string) prefs.ThemePreference {
	switch label {
	case "Dark":
		return prefs.ThemeDark
	case "Light":
		return prefs.ThemeLight
	default:
		return prefs.ThemeSystem
	}
}

func (a *App) newGradient() fyne.CanvasObject {
	variant := ResolveVariant(a.prefs.Theme, a.fyneApp.Settings().ThemeVariant())
	from, to := gradientColors(variant == theme.VariantDark)
	return canvas.NewLinearGradient(from, to, 45)
}

func (a *App) applyTheme(pref prefs.ThemePreference) {
	a.prefs.Theme = pref
	a.fyneApp.Settings().SetTheme(NewGlassTheme(pref))
	// Selecting the initial value fires this callback during buildUI,
	// before the root stack exists; there is nothing to rebuild yet.
	if a.rootStack == nil {
		return
	}
	a.savePrefs()
	if len(a.rootStack.Objects) > 0 {
		a.rootStack.Objects[0] = a.newGradient()
		a.rootStack.Refresh()
	}
}

func (a *App) emptyState() fyne.CanvasObject {
	title := widget.NewLabel("No log file open")
	title.TextStyle = fyne.TextStyle{Bold: true}
	body := widget.NewLabel("Open a log file to view its tail, live. You can also drop a file onto this window.")
	body.Wrapping = fyne.TextWrapWord
	openButton := widget.NewButtonWithIcon("Open log file", theme.FileIcon(), a.showOpenDialog)
	card := widget.NewCard("", "", container.NewVBox(title, body, openButton))
	return container.NewCenter(card)
}

func (a *App) loadingState(path string) fyne.CanvasObject {
	label := widget.NewLabel(fmt.Sprintf("Reading tail of %s", filepath.Base(path)))
	card := widget.NewCard("", "", container.NewVBox(a.progress, label))
	return container.NewCenter(card)
}

func (a *App) showCenter(obj fyne.CanvasObject) {
	a.centerStack.RemoveAll()
	a.centerStack.Add(obj)
	a.centerStack.Refresh()
}

func (a *App) showOpenDialog() {
	dlg := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if reader == nil {
			return
		}
		defer reader.Close()
		if err != nil {
			a.showError(fmt.Sprintf("Could not open file: %v", err))
			return
		}
		path := reader.URI().Path()
		if path != "" {
			a.openFile(path)
		}
	}, a.window)
	dlg.SetTitleText("Open log file")
	dlg.Resize(fyne.NewSize(720, 480))
	dlg.Show()
}

func (a *App) openFile(path string) {
	a.openGen++
	gen := a.openGen
	a.progress.Show()
	a.progress.Start()
	a.showCenter(a.loadingState(path))
	a.setStatus(fmt.Sprintf("Opening %s", path))

	go func() {
		tailer, err := logcore.Open(path, maxRetainedLines)
		fyne.Do(func() {
			if gen != a.openGen {
				return
			}
			a.progress.Stop()
			if err != nil {
				a.showError(fmt.Sprintf("Could not open %s: %v", path, err))
				a.setStatus("Open failed")
				if a.currentTailer() == nil {
					a.showCenter(a.emptyState())
				}
				return
			}
			a.setTailer(tailer)
			a.hideError()
			a.lastPollError = ""
			a.prefs.LastFile = path
			a.savePrefs()
			a.fileLabel.SetText(path)
			a.window.SetTitle(fmt.Sprintf("loglens - %s", filepath.Base(path)))
			a.showCenter(a.list)
			a.refreshFromTailer(true)
		})
	}()
}

func (a *App) pollLoop() {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-a.stopCh:
			return
		case <-ticker.C:
		}
		tailer := a.currentTailer()
		if tailer == nil {
			continue
		}
		if !a.followOn() {
			continue
		}
		filter, gen := a.filterSnapshot()
		n, rotated, err := tailer.Poll()
		if err != nil {
			msg := err.Error()
			fyne.Do(func() {
				if msg != a.lastPollError {
					a.lastPollError = msg
					a.showError(fmt.Sprintf("Watching %s failed: %s", tailer.Path(), msg))
				}
			})
			continue
		}
		if n == 0 && !rotated {
			continue
		}
		lines := tailer.SnapshotFiltered(filter)
		fyne.Do(func() {
			if gen != a.currentFilterGen() {
				// Filter changed while polling; recompute on the UI thread.
				a.refreshFromTailer(a.followOn())
				return
			}
			a.lastPollError = ""
			a.hideError()
			a.viewLines = lines
			a.list.Refresh()
			if a.followOn() && len(lines) > 0 {
				a.list.ScrollToBottom()
			}
			a.updateStatus()
		})
	}
}

func (a *App) updateListItem(id widget.ListItemID, obj fyne.CanvasObject) {
	if int(id) < 0 || int(id) >= len(a.viewLines) {
		return
	}
	text, ok := obj.(*widget.RichText)
	if !ok {
		return
	}
	line := a.viewLines[id]
	text.Truncation = fyne.TextTruncateEllipsis
	text.Segments = []widget.RichTextSegment{
		&widget.TextSegment{
			Text: fmt.Sprintf("%5d  ", line.Number),
			Style: widget.RichTextStyle{
				ColorName: theme.ColorNameDisabled,
				Inline:    true,
				TextStyle: fyne.TextStyle{Monospace: true},
			},
		},
		&widget.TextSegment{
			Text: line.Text,
			Style: widget.RichTextStyle{
				ColorName: levelColorName(line.Level),
				Inline:    true,
				TextStyle: fyne.TextStyle{Monospace: true},
			},
		},
	}
	text.Refresh()
}

// -- state helpers (poll goroutine safe) -------------------------------------

func (a *App) currentTailer() *logcore.Tailer {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.tailer
}

func (a *App) setTailer(t *logcore.Tailer) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.tailer = t
}

func (a *App) followOn() bool {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.follow
}

func (a *App) setFollow(on bool) {
	a.stateMu.Lock()
	defer a.stateMu.Unlock()
	a.follow = on
}

func (a *App) filterSnapshot() (logcore.Filter, int64) {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.filter, a.filterGen
}

func (a *App) currentFilterGen() int64 {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.filterGen
}

func (a *App) updateFilter(mutator func(*logcore.Filter)) {
	a.stateMu.Lock()
	mutator(&a.filter)
	a.filterGen++
	a.stateMu.Unlock()
	a.refreshFromTailer(false)
}

func (a *App) refreshFromTailer(scrollBottom bool) {
	tailer := a.currentTailer()
	if tailer == nil {
		return
	}
	filter, _ := a.filterSnapshot()
	a.viewLines = tailer.SnapshotFiltered(filter)
	a.list.Refresh()
	if scrollBottom && len(a.viewLines) > 0 {
		a.list.ScrollToBottom()
	}
	a.updateStatus()
}

func (a *App) updateStatus() {
	tailer := a.currentTailer()
	if tailer == nil {
		a.setStatus("Ready")
		return
	}
	stats := tailer.Stats()
	a.setStatus(fmt.Sprintf("%s · %d shown / %d retained (%d lines read) · %s",
		filepath.Base(stats.Path), len(a.viewLines), stats.Retained, stats.Total, humanBytes(stats.Size)))
}

func (a *App) setStatus(text string) {
	a.statusLabel.SetText(text)
}

func (a *App) showError(message string) {
	a.errorText.Segments = []widget.RichTextSegment{
		&widget.TextSegment{
			Text:  message,
			Style: widget.RichTextStyle{ColorName: colorLevelError},
		},
	}
	a.errorText.Refresh()
	a.errorCard.Show()
}

func (a *App) hideError() {
	a.errorCard.Hide()
}

func (a *App) savePrefs() {
	if a.prefsPath == "" {
		return
	}
	if err := prefs.Save(a.prefsPath, a.prefs); err != nil {
		a.setStatus(fmt.Sprintf("Preferences could not be saved: %v", err))
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	value := float64(n)
	suffixes := []string{"KB", "MB", "GB"}
	for _, suffix := range suffixes {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f TB", value/unit)
}
