# loglens

A small desktop log viewer written in Go with [Fyne](https://fyne.io).
Open a log file and it shows the tail of it, live: new lines appear as
they are appended, levels are colour-coded, and you can search and filter
without losing the unclassified lines (stack traces, continuations) that
make errors readable.

It is the desktop counterpart to writing log-parsing code on servers:
the interesting problems — reading backwards from the end of a huge file,
noticing rotation, bounding memory while a producer writes as fast as it
can — are the same, just with a window attached.

## Run it

You need Go (1.23 or later), a C compiler (Fyne uses cgo/OpenGL), and on
Linux the usual Fyne dependencies (`libgl1-mesa-dev`, `xorg-dev`,
`libwayland-dev`, `libxkbcommon-dev`).

```bash
go build -o loglens .
./loglens examples/sample.log
```

`loglens <path>` opens that file on start. With no argument it reopens
the last file from your preferences, if any. You can also drag and drop
a file onto the window, or press **Ctrl+O**. **Ctrl+F** focuses search.

## What it does

- Shows the last 5,000 lines of a file (read backwards from the end in
  chunks, so opening a 2 GB log does not load it)
- Follows appends by polling every 500 ms; **Follow** can be switched off
  to freeze the view while the file keeps growing underneath
- Detects truncation/rotation (file shrinks below the read offset) and
  restarts the view from the new file's tail
- Classifies lines by level (`DEBUG`/`TRACE`, `INFO`, `WARN`/`WARNING`,
  `ERROR`/`FATAL`) using word-boundary matching, and colour-codes them
- Filters by level and by case-insensitive substring; unclassified lines
  always pass the level filter, on purpose
- Persists theme preference (System/Dark/Light), Follow state, and the
  last opened file under your OS config directory
  (`loglens/preferences.json`), written atomically

## Theming, honestly

The interface has a deliberately designed dark theme and light theme,
switchable from the toolbar and persisted across restarts. Surfaces
(cards, buttons, inputs) are translucent over a gradient backdrop, which
gives the frosted, layered look associated with glassmorphism.

One caveat, stated plainly: Fyne has no OS backdrop-blur API, so the
translucency is *inside* the window — panels blend with the gradient
behind them, not with your desktop background showing through the window.
loglens uses Fyne, a Go-native toolkit (all application logic, tailing,
filtering, and preferences are Go; nothing is delegated to a webview).
The trade-off is a less pixel-perfect glass effect than a webview would
allow, in exchange for a single-language codebase.

## How it works

```
main.go ──► internal/ui ──► internal/logcore ──► file on disk
                │                  │
                │                  ├── tail.go    backwards chunk reads, polling, rotation
                │                  ├── buffer.go  bounded 5,000-line ring semantics
                │                  ├── model.go   level detection
                │                  └── filter.go  level + substring filtering
                └── internal/prefs  JSON preferences (theme, follow, last file)
```

- **Tail reading** (`internal/logcore/tail.go`): the initial view is
  found by reading 32 KB chunks backwards until enough newlines are
  collected (hard cap: 64 MB scanned). No file handle is kept between
  polls, which matters on Windows where a held handle can block writers.
  A trailing partial line (no newline yet) is held as *pending* and
  completed by the next poll instead of flickering.
- **Bounded memory**: retained lines are capped; a polling burst larger
  than 32 MB skips ahead to the newest chunk instead of loading it all.
- **Threading**: the poll goroutine reads snapshots and hands work to
  the UI thread with `fyne.Do`; filter changes carry a generation counter
  so a stale poll result cannot overwrite a newer filter state.
- **Glass theme** (`internal/ui/theme.go`): wraps Fyne's default theme,
  forces the chosen variant, and substitutes translucent surface colours
  plus per-level colours registered as custom theme colour names, so log
  lines recolour through the normal theme refresh when you switch.

## Project structure

```
main.go                     entry point
internal/logcore/
  model.go                  Level, Line, DetectLevel
  buffer.go                 bounded retained-lines buffer
  tail.go                   Tailer: open-at-tail, Poll, rotation, Stats
  filter.go                 Filter (levels + query)
internal/prefs/
  prefs.go                  Preferences load/save (atomic JSON)
internal/ui/
  app.go                    window, toolbar, list, polling glue
  theme.go                  GlassTheme, ResolveVariant, level colours
examples/sample.log         a small log to open on first run
```

## Design decisions

- **Logic lives below the UI.** Everything testable (tailing, filtering,
  preferences, theme resolution) is in `internal/logcore`, `internal/prefs`,
  and pure functions in `internal/ui`. The window itself is assembled
  headlessly in tests with Fyne's test driver.
- **Polling over fsnotify.** Polling is portable, survives editors that
  replace files, and at 500 ms with a stat call is cheap. The cost —
  appends appear within half a second — is fine for reading logs.
- **Unclassified lines always show.** A level filter that hides stack
  traces hides the context you opened the log for.
- **Custom theme colours for levels.** Registering `loglens.level.*`
  names in the theme means a variant switch recolours every line through
  the standard refresh path, no manual repainting.

## Limitations

- Rotation is detected by size shrinking below the read offset. A
  same-size-or-larger replacement is not detectable by polling and will
  be treated as appends (garbled until the view is reopened).
- A file with fewer than 5,000 lines but enormously long lines is scanned
  up to the 64 MB tail cap; beyond that the retained window is approximate.
- Level detection is textual heuristics on common markers. Structured
  (JSON) log lines containing `"level":"error"` will classify by the
  marker they contain; heavily custom formats may classify as unknown,
  which — per the rule above — still displays.
- Lists render one text row per line with truncation; there is no
  horizontal scrolling for very long lines yet.
- Live tail is polling-based, so latency is up to ~500 ms.

## Tests

```bash
go test ./...
go vet ./...
gofmt -l .
```

The suite covers tail-window reads, pending partial lines, append
polling, rotation, CRLF handling, level detection boundaries, filtering,
preference round-trips (including malformed files), theme variant
resolution and translucency, and a headless build of the full window.

## License

MIT — see [LICENSE](LICENSE).
