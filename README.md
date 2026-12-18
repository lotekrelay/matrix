# Matrix

**Easy to use TUI framework - React-inspired fiber VDOM, OKLCH Morphonic Surfaces, Coding Agent Friendly, Markdown + Syntax Highlighting, and lag-free hybrid pixel graphics.**

![Matrix Demo](docs/demo.gif)

[Docs](https://pkg.go.dev/github.com/nickheyer/matrix)

## Why Matrix

- **Concurrent Fiber VDOM (`UI = f(state)`)** — `View`, `Component`, `Memo`, `Portal`, `Activity`, `ErrorBoundary`, `Window`, and the hook suite (`UseState`, `UseUpdater`, `UseReducer`, `UseEffect`, `UseLayoutEffect`, `UseMemo`, `UseCallback`, `UseRef`, `UseContext`, `UseTransition`, `UseDeferredValue`, `UseOptimistic`, `UseStore`, `UseFrame`, `UseSpring`).
- **Perceptual OKLCH & Analytic SDF Morphonic Design System** — Derive 45+ accessible tokens from a single background seed, auto-adapt to terminal polarity with `WithAutoTheme` and root `UseThemeControls`, rotate 4-corner directional lighting, nest independent `<ThemeProvider>` islands, style classic borders with unified `Border`, and render soft Gaussian SDF shadows, rounded corners, glass translucency, and tactile controls in Kitty/Sixel with automatic TrueColor text parity.
- **2D CSS Flexbox, CSS Grid & Sticky Layouts** — `Fr`/`Cells`/`Pct` grid tracks, resizable `Dock`/`SplitPane` workspaces, `Motion` FLIP spring reordering, `VirtualViewport` with sticky group headers, and `Stream`/`Table` virtualization over 50,000+ rows.
- **60 FPS Hybrid Graphics & Automatic 4-Piece Occlusion** — Declarative `PixelsMode` and `Shader` across Kitty RGBA, DEC Sixel, Sextant (2×3), Quadrant (2×2), Half-Block (1×2), Braille (2×4), and ASCII — with floating `Portal` overlays automatically splitting underlying native images without flicker.
- **Markdown, Static Output & Terminal Protocols** — Built-in CommonMark/GFM & syntax highlighting (`Markdown`, `CodeBlock`, `Highlight`, `DetectLanguage`), one-shot `RenderString`/`Fprint` CLI output, `WithInline()` scrollback-preserving mode + `PrintAbove(nodes...)`, synchronous subprocess `Exec`, `<Window>` metadata hoisting (`OSC 9;4` native tab progress, `OSC 7501` agent status & `BlockPermission`), `OSC 52` clipboard, and DEC Mode 2026 synchronized output.

## Quick start

Requires Go 1.26+

```sh
go get github.com/nickheyer/matrix
```

```go
// main.go
package main

import (
	"fmt"
	"log"

	m "github.com/nickheyer/matrix"
)

func main() {
	counter := m.View(func(c *m.Ctx) m.Node {
		count, setCount := m.UseState(c, 50)
		smooth := m.UseSpring(c, float64(count), m.SpringSnappy)
		add := m.Command("add", "+1", func() { setCount(min(100, count+1)) }, "+", "up")
		sub := m.Command("sub", "−1", func() { setCount(max(0, count-1)) }, "-", "down")
		quit := m.Command("quit", "Quit", m.UseApp(c).Quit, "q", "esc")
		m.UseCommands(c, add, sub, quit)

		return m.VStack(
			m.Window(m.WindowProps{Title: fmt.Sprintf("Counter · %d%%", count)}),
			m.Card(m.CardProps{
				Title: "Counter", Elevation: 3, Shadow: true, Rounded: m.RadiusLG,
				Style: m.NewStyle().WPct(100).MaxW(48).PadXY(2, 1).GapAll(1),
			},
				m.Progress(m.ProgressProps{Value: smooth / 100, ShowPercent: true, SyncWindow: true}),
				m.HStack(
					sub.Button(m.ButtonProps{Compact: true, Variant: m.ButtonFlat}),
					add.Button(m.ButtonProps{Compact: true, Variant: m.ButtonSolid, AutoFocus: true}),
					m.Spacer(),
					quit.Button(m.ButtonProps{Label: "Quit  Q", Variant: m.ButtonText}),
				).Gap(1),
			),
		).Style(m.NewStyle().WPct(100).HPct(100).Justify(m.JustifyCenter).Align(m.AlignCenter))
	})

	if err := m.Run(counter(), m.WithAutoTheme()); err != nil {
		log.Fatal(err)
	}
}
```

## Testing

Headless testing utilities (in-memory terminal, virtual clock, ANSI/VT emulator, Kitty simulator, and golden snapshots) live in `github.com/nickheyer/matrix/matrixtest`.

## Examples

```sh
cd examples
go run ./counter
go run ./neo-studio
go run ./inline-agent
```

[MIT License](LICENSE)
