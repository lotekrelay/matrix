# Matrix

**React 19 + Perceptual OKLCH Morphonic UI for the Terminal, in Go — one flat package, zero VDOM bypasses.**

Matrix replaces fragmented multi-module Elm-loop TUI stacks (and heavyweight desktop wrappers) with a **single flat Go package** (`package matrix`) uniting:

- **Pure React 19 Concurrent Fiber VDOM (`UI = f(state)`)** — `Component`, `View`, `Memo`, `MemoBy`, `Fragment`, `Portal`, `Suspense`, `Activity`, `ErrorBoundary`, `Profiler`, `StrictMode`, `Window`, and the complete React 19 hook suite (`UseState`, `UseUpdater`, `UseReducer`, `UseEffect`, `UseLayoutEffect`, `UseInsertionEffect`, `UseEffectEvent`, `UseMemo`, `UseCallback`, `UseRef`, `UseContext`, `Use`, `UseTransition`, `UseAsyncTransition`, `UseDeferredValue`, `UseActionState`, `UseOptimistic`, `UseSyncExternalStore`, `UseSpring`).
- **First-Class Neo Morphonic Design System** — Native CSS Color 4 perceptual **OKLCH** color space, `BuildTheme(ThemeOpts)` deriving 45+ accessible tokens from one background seed, 4-corner directional `LightSource`, analytic **SDF Gaussian (`erfc`)** 4-strip Kitty/Sixel perimeter shaders with automatic curved OKLCH text-mode parity, and fluent immutable `NewStyle()` builder.
- **2D CSS Flexbox, CSS Grid & Sticky Positioning** — Intrinsic content measurement, `fr` tracks, spans, sticky headers, z-ordered `Portal` compositing, and exact sub-region damage tracking with cell-level occlusion.
- **Modern Terminal Protocol Superset** — Declarative `<Window>` metadata hoisting (title, dynamic `ScreenAlt` ↔ `ScreenInline`, `MouseMode`, `OSC 9;4` native tab progress, `OSC 7501` agent/program status, `OSC 10`/`11` colors, Kitty keyboard protocol), `OSC 12` + `DECSCUSR` hardware cursor color/shape/blink, `OSC 52` system & primary clipboard read/write, DEC Mode 2026 sync output, DEC Mode 2027 Unicode Core, DEC Mode 2031 live dark/light switching, `/dev/tty` (`CONIN$`) pipe fallback, zero-stolen-keystroke `Exec` / `Suspend` (`Ctrl+Z`), and inline `PrintAbove`.
- **Complete Tactile VDOM Component Suite** — `ThemeProvider`, `Surface`, `Card`, `Divider`, `Pill`, `Badge`, `Progress`, `Spinner`, `LoadingMatrix`, `Button`, `CloseButton`, `ButtonGroup`, `Input`, `TextArea`, `Switch`, `Checkbox`, `RadioGroup[T]`, `Slider`, `Select[T]`, `ScrollView`, `SplitPane`, `Tabs`, `VirtualList[T]`, `Table[T]`, `Tree`, `Accordion`, `HelpBar`, `Dialog`, `Drawer`, `Tooltip`, `ToastProvider`, and `CommandPalette`.

```bash
go get github.com/nickheyer/matrix
```

---

## Quickstart

```go
package main

import (
	"fmt"
	"os"

	"github.com/nickheyer/matrix"
)

var Counter = matrix.View(func(c *matrix.Ctx) matrix.Node {
	app := matrix.UseApp(c)
	count, setCount := matrix.UseState(c, 42)
	smooth := matrix.UseSpring(c, float64(count), matrix.SpringSnappy)

	keys := matrix.UseKeyMap(c,
		matrix.NewBinding("up", "k", "+").WithHelp("↑/+", "increment").WithAction(func() {
			setCount(min(100, count+5))
		}),
		matrix.NewBinding("down", "j", "-").WithHelp("↓/-", "decrement").WithAction(func() {
			setCount(max(0, count-5))
		}),
		matrix.NewBinding("q", "esc").WithHelp("q", "quit").WithAction(app.Quit),
	)

	return matrix.Col(matrix.Props{
		Style: matrix.NewStyle().WPct(100).HPct(100).Justify(matrix.JustifyCenter).Align(matrix.AlignCenter),
	},
		matrix.Window(matrix.WindowProps{
			Title:    fmt.Sprintf("Counter (%d%%)", count),
			HasTitle: true,
			Progress: matrix.NewProgressBar(matrix.ProgressDefault, count),
		}),
		matrix.Card(matrix.CardProps{
			Title:     "Matrix Counter",
			Subtitle:  "Pure React 19 Fiber • Perceptual OKLCH Neo Surfaces",
			Elevation: 3,
			Shadow:    true,
			Style:     matrix.NewStyle().W(54),
			Footer:    matrix.HelpBar(keys),
		},
			matrix.Textf("Value: %d%% (Spring: %.1f%%)", count, smooth),
			matrix.Progress(matrix.ProgressProps{Value: smooth / 100.0, ShowPercent: true}),
			matrix.Row(matrix.Props{Style: matrix.NewStyle().GapAll(2)},
				matrix.Button(matrix.ButtonProps{Label: "−5", OnClick: func() { setCount(max(0, count-5)) }}),
				matrix.Button(matrix.ButtonProps{
					Label:     "+5",
					Role:      matrix.RolePrimary,
					AutoFocus: true,
					OnClick:   func() { setCount(min(100, count+5)) },
				}),
			),
		),
	)
})

func main() {
	root := matrix.ThemeProvider(matrix.ThemeProviderProps{SyncRoot: true}, Counter())
	if err := matrix.Run(root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

---

## Architecture Highlights

| Domain | Capabilities |
| :--- | :--- |
| **VDOM & Fiber** | Keyed fiber reconciliation, 31-lane priority scheduler, `Memo` bailout, `Suspense` + `NewResource`/`Use`, `<Activity>` offscreen state preservation, `ErrorBoundary` render & effect recovery, DOM capture/bubble events. |
| **Neo OKLCH Styling** | `OKLCH(L, C, H)`, `Hex`, `RGB`, `BlendOver`, `ContrastRatio`, `EnsureContrast`, `BuildTheme(ThemeOpts)`, directional lighting (`LightTL`/`TR`/`BL`/`BR`), elevation `-5..+5`, glass, convex bevels, analytic SDF pixel strips & curved text borders. |
| **Layout & Graphics** | CSS Flexbox, 2D CSS Grid (`Fr`, `Cells`, `Pct`, `Repeat`, `GridSpan`), `PositionSticky`, `Pixels[D]` / `PixelsMode[D]` declarative `*Framebuffer` memoization across Kitty, Sixel, Sextant (2×3), Quadrant (2×2), Half-Block (1×2), Braille (2×4), and ASCII. |
| **Terminal Runtime** | `<Window>` hoisting, `WithInline()`, `PrintAbove`/`PrintfAbove`, `Exec` & `Suspend` (`InputPauser` zero-stolen-keystroke reader parking), `UseClipboard`, `UseWindowFocus`, `UseWindowSize`, `UseBeforeQuit`, `UseResume`, VT102 `DECSTBM` scroll optimization. |

---

## Showcase Examples

Run any example from `examples/`:

```bash
cd examples
go run ./counter       # Minimal React 19 + Neo tactile starter
go run ./neo-studio    # Interactive OKLCH & Analytic SDF Morphonic Design Studio
go run ./inline-agent  # Inline CLI streaming agent (PrintfAbove + OSC 7501 + OSC 9;4)
go run ./workbench     # Desktop-class IDE/ops workbench (SplitPane, Tabs, 50k VirtualList, Ctrl+K Palette)
go run ./pixels-3d     # 60fps declarative Pixels[D] 3D shader & wireframe viewport
```

---

## Verification

All tests live strictly in `tests/` (with deterministic virtual-clock & Kitty graphics simulation utilities in `tests/utils/`):

```bash
make check             # go vet, golangci-lint, go test -race, and examples build
make fuzz FUZZTIME=5s  # FuzzInputParser and FuzzDiffRenderer
```

## License

MIT — see [LICENSE](LICENSE).
