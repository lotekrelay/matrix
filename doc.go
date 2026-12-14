// Package matrix builds interactive terminal applications from Go components.
//
// A [View] describes a screen as a tree of [Node] values. Use [Component] for
// reusable views with typed props. Hooks such as [UseState] and [UseEffect]
// must be called in the same order on every render. Give moving siblings
// stable keys so their state follows the data.
//
// [Run] mounts the tree and handles input, scheduling, layout and terminal
// output. For one-shot CLI output without an event loop, use [RenderString] or
// [Fprint]. The runtime reconciles changed subtrees and tracks layout, paint
// and pixel updates separately; inspect per-frame work with [UseFrameStats] or
// [WithFrameStats].
//
// Start with [VStack], [HStack], [Text] and [Button]. Configure the root theme
// with [WithTheme] or [WithAutoTheme] and read or adjust it anywhere via
// [UseTheme] and [UseThemeControls]; use [ThemeProvider] for independently
// themed subtrees. [Pixels] and [Plot] negotiate native graphics when available
// and use Unicode blocks on text terminals.
package matrix
