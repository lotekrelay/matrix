# Matrix

**Web-grade, HTML/CSS-caliber terminal UIs in Go — React 19 concurrent fiber VDOM, perceptual OKLCH morphonic surfaces, CSS Grid/Flexbox layout, and 60 FPS hybrid pixel graphics in one flat package.**

![Matrix Workbench — Dark Mode](docs/workbench.png)

[Examples](#showcase-examples) · [Components](docs/components.md) · [API](https://pkg.go.dev/github.com/nickheyer/matrix) · [Benchmarks](docs/performance.md)

## Why Matrix

- **Pure React 19 Concurrent Fiber VDOM (`UI = f(state)`)** — `View`, `Component`, `Memo`, `Portal`, `Activity`, `ErrorBoundary`, `Profiler`, `Window`, and the complete hook suite (`UseState`, `UseUpdater`, `UseReducer`, `UseEffect`, `UseLayoutEffect`, `UseMemo`, `UseCallback`, `UseRef`, `UseContext`, `UseTransition`, `UseDeferredValue`, `UseOptimistic`, `UseStore`, `UseFrame`, `UseSpring`).
- **Perceptual OKLCH & Analytic SDF Morphonic Design System** — Derive 45+ accessible tokens from a single background seed, rotate 4-corner directional lighting, nest independent `<ThemeProvider>` islands, and render soft Gaussian SDF shadows, rounded corners, glass translucency, and tactile controls in Kitty/Sixel with automatic TrueColor text parity.
- **2D CSS Flexbox, CSS Grid & Sticky Layouts** — `Fr`/`Cells`/`Pct` grid tracks, resizable `Dock`/`SplitPane` workspaces, `Motion` FLIP spring reordering, `VirtualViewport` with sticky group headers, and `Stream`/`Table` virtualization over 50,000+ rows.
- **60 FPS Hybrid Graphics & Automatic 4-Piece Occlusion** — Declarative `PixelsMode` and `Shader` across Kitty RGBA, DEC Sixel, Sextant (2×3), Quadrant (2×2), Half-Block (1×2), Braille (2×4), and ASCII — with floating `Portal` overlays automatically splitting underlying native images cleanly with zero flicker.
- **Modern Terminal Protocols** — `WithInline()` scrollback-preserving CLI mode + `PrintAbove`, `<Window>` metadata hoisting (`OSC 9;4` native tab progress, `OSC 7501` agent status & `BlockPermission`), `OSC 52` clipboard, DEC Mode 2026 synchronized output, and live `WithFrameStats` microsecond pipeline telemetry.

## Visual Gallery

| Neo Morphonic Studio (Light OKLCH SDF) | Scoped `<ThemeProvider>` Island |
| :---: | :---: |
| ![Neo Studio Light](docs/studio-light.png) | ![Scoped Theme Island](docs/studio-island.png) |

| 60 FPS 3D Studio & 4-Piece Kitty Occlusion | 3-Layer Digital Rain & Frosted Glass HUD |
| :---: | :---: |
| ![Pixels 3D Studio](docs/pixels-3d.png) | ![Digital Rain Glass HUD](docs/rain.png) |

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
		add := m.Command("add", "+5", func() { setCount(min(100, count+5)) }, "+", "up")
		sub := m.Command("sub", "−5", func() { setCount(max(0, count-5)) }, "-", "down")
		quit := m.Command("quit", "Quit", m.UseApp(c).Quit, "q", "esc")
		m.UseCommands(c, add, sub, quit)

		return m.VStack(
			m.Window(m.WindowProps{Title: fmt.Sprintf("Counter · %d%%", count), HasTitle: true}),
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

	if err := m.Run(m.ThemeProvider(m.ThemeProviderProps{}, counter())); err != nil {
		log.Fatal(err)
	}
}
```

## Showcase examples

Every example is a self-contained single `main.go` built strictly on Matrix's public API. Run any of them from `examples/`:

| Example | Command | Highlights |
| :--- | :--- | :--- |
| **[workbench](examples/workbench/main.go)** | `cd examples && go run ./workbench` | Desktop-class ops console ("ORBIT"): resizable `Dock`/`SplitPane`, `Tree`, `KeepMounted` `Tabs`, multi-metric `Plot`, sortable/filterable `Table`, 1,200-event sticky-group `VirtualViewport`, 50,000-line `Stream`, live `FrameStats` perf tab, `Inspector` `Drawer`, `CommandPalette`, `Popover`, `Dialog`, `Toast`. |
| **[neo-studio](examples/neo-studio/main.go)** | `cd examples && go run ./neo-studio` | Perceptual OKLCH & analytic SDF design studio: `-4..+4` elevation deck with `Motion` FLIP spring reordering, 4-corner light rotation, 6 OKLCH seeds + live token inspector, nested scoped `<ThemeProvider>` island, Glass/Convex/Shadow/Density toggles, and the full control suite. |
| **[pixels-3d](examples/pixels-3d/main.go)** | `cd examples && go run ./pixels-3d` | 60 FPS software 3D & shader studio: 4,096-triangle Z-buffered Phong torus, faceted geodesic crystal with orbital rings, 1:1 OKLCH plasma, animated Julia fractal, mouse orbit/spring zoom, all 8 blitters, and a draggable `Portal` `FrameStats` HUD proving automatic 4-piece Kitty/Sixel occlusion. |
| **[rain](examples/rain/main.go)** | `cd examples && go run ./rain` | 60 FPS 3-layer depth-parallax Matrix digital rain behind a draggable translucent `Glass` control HUD with 5 phosphor palettes, 4 alphabets, click/drag shockwaves, Lissajous trace, and live `FrameStats`. |
| **[inline-agent](examples/inline-agent/main.go)** | `cd examples && go run ./inline-agent` | Inline AI coding CLI (`WithInline()`): native scrollback via `PrintAbove`, contextual `/` slash-command picker, colorized unified diff approval card with `OSC 7501` `BlockPermission` + `OSC 9;4` progress, prompt history, and `UseBeforeQuit` guard. |
| **[counter](examples/counter/main.go)** | `cd examples && go run ./counter` | Minimal 60-second starter with `UseSpring`, `Command`/`UseCommands`, `OSC 9;4` progress, and live Dark/Light switching. |

## Verification

```sh
make check   # go vet, golangci-lint, go test -race, and examples test/build
```

[MIT License](LICENSE)
