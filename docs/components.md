# Composing a Matrix screen

Define components once with `View` or `Component`. Read hooks in the same order on each render. A render callback passed to `Responsive` or a row renderer returns a node. Put hooks in a child component when that callback needs state.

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

Build a `DockPane` tree with content at the leaves and an ID on every split. Drag a divider or focus it and use the arrow keys. Pass `DockProps.Ratios` and replace the map with the value received by `OnChange` for controlled sizing. Persist this map in your app to restore sizes across runs. Omit it for local sizing.

## Data and identity

Use a stable unique string key for each sibling. An index key changes what state belongs to which item after a prepend or sort.

- `VirtualList` renders fixed-height items. `Table` sorts a copy of the input using the active column comparator. `Selected` is a display index. `ItemKey` and `RowKey` control component identity. To retain selection by ID, store that ID and supply its new display index.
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

Wrap the app in `ThemeProvider` to set the application theme. Nest a provider inside a layout to theme just that section. `DensityCompact`, `DensityComfortable` and `DensitySpacious` set default button and card padding. Choose a button appearance with `Variant`. The available choices are `ButtonDefault`, `ButtonText`, `ButtonFlat`, `ButtonRaised`, `ButtonSolid` and `ButtonFilled`. `Compact: true` makes a one-row button.

`Plot` scales a series to its bounds. Click or drag across it, or focus it and use Left, Right, Home and End. `OnChange` receives the sample index. Non-finite samples create gaps. `Shader` evaluates a function per pixel. Leave `Interval` at zero for a static image and choose an explicit interval for animation. Reuse the sample function to avoid unnecessary rasterization.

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

The automatic backend depends on terminal capability negotiation. Native pixels offer higher resolution. Sixel quantizes colors. Half blocks encode two vertical samples per cell. Quadrant, sextant and Braille modes approximate a tile using two colors. For text-only operation set `ThemeProviderProps.InitialRenderMode` to `RenderText` and choose a Unicode or ASCII mode for each graphics component.

## Migrating existing code

**Callbacks can now observe local edits.** Set `Controlled: true` when the parent must approve, transform or reject an edit, including when the supplied value is zero, false or empty. This applies to text inputs, toggles, selects, sliders, plots, tabs and row selection. With local ownership, changing the supplied value resets the local edit. `DefaultValue` and `DefaultID` seed local state. Prefer a stable ownership mode for the lifetime of the control.

```go
m.Input(m.InputProps{
    Value: name, Controlled: true,
    OnChange: func(next string) {
        if m.StringWidth(next) <= 20 { setName(next) }
    },
})
```

- Replace legacy button appearance flags with one `Variant`. An explicit non-default variant takes precedence.
- `UseKeyMap` dispatches the first enabled matching handler. Order specific shortcuts first. Use `Command` and `UseCommands` to share actions across buttons, a palette and `HelpBar`.
- Set `KeepMounted` on `Tabs` to preserve panel state. Assign distinct IDs to all tabs and tree nodes.
- Use keyed struct literals for props. Added fields can break positional literals.
- Use `Memo(component, compare)` for custom prop comparison. Keep props immutable so the previous render remains available for comparison.
- `WithFrameStats` receives completed write results on the render loop. Check `WriteError` and `BytesWritten` together. `CellsPainted` counts paint work, while `CellsChanged` describes the diff. Native image data can change without changing a text cell.
