# Composing a Matrix screen

Define components once with `View` or `Component`. Read hooks in the same order on each render. A render callback passed to `Responsive` or a row renderer returns a node. Put hooks in a child component when that callback needs state.

## Workbench

Run `cd examples && go run ./workbench`. Drag the `SplitPane` divider (or focus it and use arrow keys), filter the fleet from the `Clusters` `Tree` or `/` search box, click any table column header to sort, press **Enter** to slide open the `Inspector` `Drawer`, press **1–4** to switch across `KeepMounted` tabs (`Overview`, 1,200-event sticky-group `Timeline`, 50,000-line `Activity` `Stream`, and live `Engine Perf` `FrameStats`), or press **Ctrl+K** for the command palette.

Press **D** to configure a rolling, canary, or blue/green rollout and choose **Start rollout**. The [workbench](../examples/workbench/main.go) replaces one simulated replica per second, streams events into the 50,000-line log, updates the terminal's `OSC 9;4` tab progress, and posts `Toast` notifications. Press **D** while a rollout is active to cancel. All changes live in memory and reset on exit.

![Workbench — Light Mode](wide.png)

## Layout and motion

Stack methods return a new value. Use `Box`, `Row` or `Col` when you need host props such as refs and event handlers. Give a measured container a size independent of the children it produces.

```go
m.Responsive(m.NewStyle().WPct(100).H(8), func(r m.Rect) m.Node {
    if r.W < 72 {
        return m.VStack(summary, chart)
    }
    return m.HStack(summary, chart).Gap(2)
})
```

Wrap each moving sibling in `m.Motion(m.MotionProps{}, child).Key(id)`. Its previous committed position supplies the starting point after a reorder. The slot stays in normal flow. `X` and `Y` translate the contents in cells. `ThemeProviderProps.DisableMotion` stops themed springs, spinners and shader animation.

`Popover` takes a trigger plus `Open`, `Content` and `OnClose` props. The panel uses the trigger's measured bounds, flips at an edge and closes on Escape or an outside click. Supply the open state from the parent.

Pass two children to `SplitPane`. Drag the divider or focus it and use the arrow keys. Nest another split in either pane to divide it again.

```go
m.SplitPane(m.SplitPaneProps{ID: "workspace", DefaultRatio: .3},
    navigation,
    m.SplitPane(m.SplitPaneProps{ID: "editor", Vertical: true},
        document,
        console,
    ),
)
```

Each split manages its own ratio by default. To save a workspace, wrap the tree in `Dock`, give each split a unique ID and save the map from `DockProps.OnChange`. Supplying `DockProps.Ratios` puts the parent in charge of that map. A split with its own `Ratio` takes precedence.

## Data and identity

Click the scrollbar track to jump, drag the thumb to scrub, or use the wheel. Scrolling a list or table leaves the selection in place. Arrow keys bring the selection back into view.

Use a stable unique string key for each sibling. An index key changes what state belongs to which item after a prepend or sort.

- `VirtualList` renders fixed-height items. `Table` sorts a copy of the input using the active column comparator. A table's `Selected` is an index into `Rows`, so the selection stays on the same row through a sort; a list's is its position in `Items`. `ItemKey` and `RowKey` control component identity.
- A table column’s `Cell` returns a node. Use `Text`, `RichText` or any interactive component. The header and visible rows use the same grid template. At narrow widths it reduces gaps and padding before shrinking fixed columns to keep flexible columns visible.
- `VirtualViewport` indexes variable heights in cells. The first visible item and its offset are retained when its key survives an update. `Group` supplies a sticky heading for that item. Replace data immutably and keep sizing and key callbacks stable to reuse the index.
- `Stream` handles append-only lines. Scroll up to pause following, click or use arrows to select, extend with Shift, copy with **Y** and resume with **End**. Supply `OnCopy` to handle text locally. Otherwise the terminal must permit OSC 52 clipboard writes.
- `Inspector` displays exported Go fields, maps, arrays and slices through `Tree`. It limits depth and node count. Pass a display-safe value, since exported fields can include sensitive data.

```go
type record struct{ ID, Day, Title, Detail string }

func timeline(items []record) m.Node {
    return m.VirtualViewport(m.VirtualViewportProps[record]{
        Items: items,
        ItemKey: func(r record) string { return r.ID },
        ItemHeight: func(r record) int {
            if r.Detail == "" { return 1 }
            return 2
        },
        Group: func(r record) string { return r.Day },
        RenderItem: func(r record, _ int) m.Node {
            if r.Detail == "" { return m.Heading(r.Title) }
            return m.VStack(m.Heading(r.Title), m.Text(r.Detail))
        },
    })
}
```

## Appearance and graphics

Explore Matrix's perceptual OKLCH theme engine and analytic SDF surfaces in [neo-studio](../examples/neo-studio/main.go) (`cd examples && go run ./neo-studio`), 60 FPS Z-buffered 3D meshes and automatic 4-piece Kitty/Sixel occlusion in [pixels-3d](../examples/pixels-3d/main.go) (`cd examples && go run ./pixels-3d`), and 3-layer parallax text animation beneath a draggable frosted `Glass` card in [rain](../examples/rain/main.go) (`cd examples && go run ./rain`).

In `rain`, drag on the background to launch phosphor shockwaves, drag the `Glass` HUD header to reposition it, press **O** to hide the controls, **Space** to pause, **T** to cycle phosphor palettes, **X** to trace a figure eight, or **Q** to quit. Each row is a `RichText` node driven by `UseFrame` while live `WithFrameStats` telemetry reports actual paint and diff timings.

![Digital rain with translucent Glass controls and live FrameStats](rain.png)

Wrap the app in `ThemeProvider` to set the application theme. Nest a provider inside a layout to theme just that section. `DensityCompact`, `DensityComfortable` and `DensitySpacious` set default button and card padding. Choose a button appearance with `Variant`. The available choices are `ButtonDefault`, `ButtonText`, `ButtonFlat`, `ButtonRaised`, `ButtonSolid` and `ButtonFilled`. `Compact: true` makes a one-row button.

Horizontal radio groups render as wrapping segments. Click a segment or use the arrow keys to move between enabled options. The command palette supports the wheel and Page Up and Page Down.

`Plot` adds a vertical scale when space permits. Hover to preview a sample without changing selection. Click, drag or use Left, Right, Home and End to select a sample. `OnChange` receives its index. Replace `Values` when the data changes so the chart can reuse its projection while the cursor moves. Non-finite samples create gaps.

`Shader` evaluates a function per pixel. Leave `Interval` at zero for a static image and choose an explicit interval for animation. Reuse the sample function to avoid unnecessary rasterization.

```go
func gradient(x, y float64, _ time.Duration) m.Color {
    return m.RGB(uint8(220*x), uint8(160*y), 190)
}

func banner() m.Node {
    return m.Shader(m.ShaderProps{
        Style: m.NewStyle().WPct(100).H(4),
        Mode: m.GraphicsHalfBlock, Sample: gradient,
    })
}
```

The automatic backend depends on terminal capability negotiation. Native pixels offer higher resolution. Sixel quantizes colors. Half blocks encode two vertical samples per cell. Quadrant, sextant and Braille modes approximate a tile using two colors. For text-only operation set `ThemeProviderProps.DefaultRenderMode` to `RenderText` and choose a Unicode or ASCII mode for each graphics component.

## Form state

Pass a pointer to the current value when a parent owns the state. Only a new render from the parent changes the displayed value. The callback receives the proposed edit, including an empty string, zero or false.

```go
var NameField = m.View(func(c *m.Ctx) m.Node {
    name, setName := m.UseState(c, "")
    return m.Input(m.InputProps{
        Value: &name,
        OnChange: func(next string) {
            if m.StringWidth(next) <= 20 {
                setName(next)
            }
        },
    })
})
```

For local edits, omit `Value`. An optional `DefaultValue` supplies the initial text. You can still observe edits with `OnChange`. Change the element’s key to start a fresh editing session.

```go
m.Input(m.InputProps{DefaultValue: "Untitled", OnSubmit: save})
```

## Migrating existing code

- Remove `Controlled`. Use `Value` and `DefaultValue` for inputs, text areas, sliders, radio groups and selects. Switches, checkboxes and toggle buttons use `Checked` and `DefaultChecked`.
- Lists and tables use `Selected` and `DefaultSelected`. Trees use `SelectedID` and `DefaultSelectedID`, tabs use `ActiveID` and `DefaultActiveID`, and plots use `Index` and `DefaultIndex`.
- Use `Scroll` and `DefaultScroll` on host elements and `ScrollView`. Both report a `ScrollOffset` with `X` and `Y` in cells to `OnScroll`.
- Use `[]Choice[T]` for both radio and select options. Set input and select widths in `Style`.
- Choose one button `Variant` in place of the old appearance flags. Pass custom children after `ButtonProps`. A simple button can still use `Label`.
- Replace `DockPane` trees and the `First` and `Second` fields with nested `SplitPane` calls. Rename `InitialRatio` to `DefaultRatio`.
- Replace a string column renderer with a node, such as `Cell: func(row Record, _ bool) m.Node { return m.Text(row.Name) }`.
- Replace `Canvas` callbacks with components returning styled nodes. Use `Pixels` for raster images.
- `UseKeyMap` dispatches the first enabled matching handler. Order specific shortcuts first. Use `Command` and `UseCommands` to share actions across buttons, a palette and `HelpBar`. Click a shortcut to invoke it. A custom binding handler receives `KeyUnknown` for pointer activation. Click `+N` to show more commands and the back arrow to return.
- Set `KeepMounted` on `Tabs` to preserve panel state. Assign distinct IDs to all tabs and tree nodes.
- Every default is now named `Default` plus the controlled field: `ThemeProviderProps` uses `DefaultMode`, `DefaultLight` and `DefaultRenderMode` in place of `InitialMode`, `InitialLight` and `InitialRenderMode`, and tabs use `DefaultActiveID` in place of `DefaultID`.
- The callback for a component's value is `OnChange`. Rename `ButtonProps.OnChecked` and `SplitPaneProps.OnRatioChange` to `OnChange`, and `ThemeProviderProps.OnRenderChange` to `OnRenderModeChange`.
- The render mode is `RenderMode` on `Theme`, `ThemeOpts` and `ThemeControls`, replacing `Render`.
- Rename `ToastViewportProps` to `ToastProviderProps` and `MouseInherit` to `MouseModeInherit`.
- Detect a terminal with `DetectCapabilities()` or `DetectCapabilitiesEnv(env)`; the color profile is its `ColorProfile` field. `DetectColorProfile`, `DetectColorProfileFromEnv`, `DetectCapabilitiesFromEnv` and `EnvLookup` are no longer exported.
- `HostNode.Rect` is gone; `Bounds` returns the same rectangle. The unused constants `DefaultHoverElevation`, `DefaultActiveElevation` and `DefaultPressedElevation` are gone.
- These were internal and are no longer exported: `CoerceElevation`, `ResolveElevation`, `Color.ToLinearSRGBRaw`, `Buffer.DrawImageWithID`, `Buffer.DrawImagePrehashed`, the type `SurfaceTweenFrom`, and the `Style` animation fields `SurfaceWave`, `SurfaceWaveElev`, `SurfaceWaveCoalesce`, `SurfaceTween`, `SurfaceTweenT` and `SurfacePulsePhase`. Use `SurfaceProps.Wave` and `Style.Skeleton` to set them.
- `TableProps.Selected`, `DefaultSelected` and the index passed to `OnSelect` and `OnActivate` now refer to `Rows`, not to the sorted display order.
- `UseEffect` callbacks run on the render loop between frames, never alongside a render or an event handler. Start a goroutine for work that blocks.
- A panic in a `UseInterval` or `UseTimeout` callback, or in a `UseActionState` or `UseAsyncTransition` action, reaches the nearest `ErrorBoundary` like a panic in an effect. Without a boundary it ends the program.
- `Run` returns `ErrInterrupted` when SIGINT, SIGTERM or SIGHUP stops the program, as it does for Ctrl+C.
- `Style.Merge` carries surface settings one field at a time, like every other field: merging `Role` or `Glass` onto a raised style keeps its elevation and radius.
- A `Slider` keeps its value between `Min` and `Max` in either order. Only an unset range defaults to 0–100.
- With standard output redirected, the default terminal draws on the controlling terminal instead of writing escape sequences into the file.
- Use keyed struct literals for props. Added fields can break positional literals.
- Use `Memo(render, compare)` in place of `Component(render)` for custom prop comparison. Keep props immutable so the previous render remains available for comparison.
- `WithFrameStats` receives completed write results on the render loop. Check `WriteError` and `BytesWritten` together. `CellsPainted` counts paint work, while `CellsChanged` describes the diff. Native image data can change without changing a text cell.
