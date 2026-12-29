// Package guide implements Matrix's interactive documentation viewer, pairing
// prose pages with runnable examples and their extracted Go source code.
//
// Callers pass [Chapter] values to [New] to validate chapters and extract
// source snippets, then mount [Guide.App] as a Matrix application. The viewer
// uses only Matrix's public API.
package guide

import (
	"math"
	"slices"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Theme is the default [style.Seed] for the guide viewer, using a slate
// background, green accent, and muted blue secondary color. Dark or light mode
// follows the terminal default until toggled by the user.
var Theme = style.Seed{Background: 0x181C24, Primary: 0x35C26D, Secondary: 0x8FA8F0}

// App returns the root [element.Node] for the guide viewer, opening at the page
// matching id or at the first page if id is empty or not found.
func (g *Guide) App(id string) element.Node {
	return component.ToastProvider(component.ToastProviderProps{},
		viewer(viewerProps{guide: g, start: max(slices.Index(g.PageIDs(), id), 0)}),
	)
}

// place identifies the active page and example index within that page.
type place struct {
	page    int
	example int
}

// view holds user toggles controlling how examples are displayed.
type view struct {
	whole    bool // Show the full source file rather than extracted declarations.
	behavior bool // Show the live behavior log panel.
}

type viewerProps struct {
	guide *Guide
	start int // Initial page index.
}

// viewer is the top-level guide shell combining the sidebar, header, active
// page, command palette, and keyboard shortcut dialog.
var viewer = component.New(func(c *state.Ctx, props viewerProps) element.Node {
	pages := props.guide.pages
	terminal := state.Use(c, app.Viewport)
	at, setAt := state.UseState(c, place{page: props.start})
	seen := state.UseBinding(c, state.Default(view{behavior: true}))
	finding, find := state.UseState(c, false)
	listing, list := state.UseState(c, false)
	dragged, drag := state.UseState(c, 0) // User-dragged sidebar width offset in cells.

	open := state.UseCallback(c, func(page int) { setAt(place{page: page}) }, state.OnMount)
	all := commands(c, pages, at, setAt, seen, func() { find(true) }, func() { list(true) })
	component.UseCommands(c, all...)

	current := &pages[at.page]
	// In tall viewports, give the header full 3-row button height and leave a
	// bottom margin below the page.
	roomy, wide := terminal.H >= roomyFrom, terminal.W >= sidebarFrom
	below := 0
	if roomy {
		below = 1
	}
	var beside element.Node
	if wide {
		beside = sidebar(sidebarProps{guide: props.guide, current: at.page, open: open, roomy: roomy}).Memo()
	}
	// Keep the sidebar at a fixed cell width across terminal resizes by
	// converting between cell offsets and SplitPane's fractional ratio.
	fits := props.guide.sidebarWidth()
	room := float64(max(terminal.W-1, 1))
	inset := pageInset
	if !wide {
		inset = 1
	}
	return component.Col(component.Props{Width: style.Full, Height: style.Full},
		component.Dock(component.DockProps{FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero},
			component.SplitPane(component.SplitPaneProps{
				ID: "guide-split-pages", Label: "Sidebar and page",
				FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero, MinFirst: 20, MinSecond: 60,
				Ratio: state.Bind(float64(fits+dragged)/room, func(share float64) {
					drag(int(math.Round(share*room)) - fits)
				}),
			},
				beside,
				component.Col(component.Props{
					FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
					Padding: style.Edges{Left: style.Cells(inset), Right: style.Cells(inset), Bottom: style.Cells(below)},
					Gap:     style.Cells(below),
				},
					header(headerProps{
						chapter: current.chapter, title: current.Title, brand: !wide, roomy: roomy,
						cover: current.Cover != nil,
						find:  byID(all, finderID), scheme: byID(all, schemeID), keys: byID(all, keysID),
					}),
					pageView(pageProps{
						page: current, example: at.example, whole: seen.Get().whole, behavior: seen.Get().behavior,
						pick: func(i int) { setAt(place{page: at.page, example: i}) },
					}).Key(current.ID),
				),
			),
		),
		finder(finderProps{guide: props.guide, open: open, shown: state.Bind(finding, find)}),
		shortcuts(shortcutsProps{shown: state.Bind(listing, list)}),
	)
})

// brand renders the Matrix wordmark shown at the top of the sidebar (or header
// when the sidebar is hidden).
func brand(theme style.Theme) element.Node {
	return component.RichText(component.Props{TextWrap: style.WrapNone, FlexShrink: style.Off},
		text.Span{Text: "◆ ", Ink: style.Ink{FG: theme.Primary}},
		text.Span{Text: "Matrix", Ink: style.Ink{FG: theme.FGHighlight, Attrs: style.Bold}})
}

// searchWidth is the cell width of the header search trigger button.
const searchWidth = 32

// searchButton renders a field-styled trigger with its keycap hint that opens
// the command palette.
func searchButton(theme style.Theme, find component.Command) element.Node {
	return component.Button(component.ButtonProps{
		Icon: component.IconSearch, Label: "Search",
		OnClick:  func(*event.MouseEvent) { find.Run() },
		Material: style.Panel, Elevation: -1, JustifyContent: style.Start, FG: theme.FGSecondary, TabIndex: -1,
		Width: searchWidth, FlexShrink: style.Off,
	},
		component.Spacer(),
		component.Text(event.KeyName(find.Keys[0]), style.Style{
			FG: theme.FGSecondary, BG: theme.BGSecondary, Padding: style.XY(1, 0), TextWrap: style.WrapNone,
			FlexShrink: style.Off,
		}),
	)
}

type headerProps struct {
	chapter, title string
	brand          bool // Show the brand wordmark when the sidebar is hidden.
	roomy          bool // Use 3-row header height when viewport height allows.
	cover          bool // Suppress the chapter/page breadcrumb on cover pages.

	find, scheme, keys component.Command
}

// header renders the top page bar containing the breadcrumb (or brand mark) on
// the left and the search, theme-toggle, and shortcut buttons on the right.
var header = component.New(func(c *state.Ctx, props headerProps) element.Node {
	theme := state.Use(c, app.Theme)
	terminal := state.Use(c, app.Viewport)
	quiet, faint := style.Style{FG: theme.FGSecondary}, style.Style{FG: theme.FGDisabled}
	// Exclude header icon buttons from Tab order so keyboard focus lands on page content.
	icon := func(k component.Command, icon component.Icon) element.Node {
		p := component.ButtonProps{
			Icon: icon, Tooltip: k.Label, Shortcut: k.Keys[0], OnClick: func(*event.MouseEvent) { k.Run() },
			Material: style.Plain, TabIndex: -1, FlexShrink: style.Off,
		}
		if props.roomy {
			p.Height = 3
		}
		return component.Button(p)
	}
	var name element.Node
	if props.brand {
		name = component.Row(component.Props{Gap: 1, FlexShrink: style.Off}, brand(theme), component.Text("/", faint))
	}
	search := searchButton(theme, props.find)
	if !props.roomy || terminal.W < sidebarFrom {
		search = icon(props.find, component.IconSearch) // Fall back to an icon button in compact headers.
	}
	height := 1
	if props.roomy {
		height = 3
	}
	var chapter, slash, title element.Node
	if props.cover {
		if props.brand {
			name = brand(theme) // Omit the breadcrumb separator on cover pages.
		}
	} else {
		chapter = component.Text(props.chapter, quiet, style.Style{TextWrap: style.WrapTruncate})
		slash = component.Text("/", faint)
		title = component.Text(props.title, style.Style{
			FG: theme.FGHighlight, Attrs: style.Bold, TextWrap: style.WrapTruncate,
		})
	}
	return component.Row(component.Props{
		Gap: 1, Height: style.Cells(height), FlexShrink: style.Off, AlignItems: style.Center,
	},
		name, chapter, slash, title,
		component.Spacer(),
		component.Row(component.Props{Gap: 1, FlexShrink: style.Off, AlignItems: style.Center},
			search,
			icon(props.scheme, component.IconTheme),
			icon(props.keys, "?"),
		),
	)
})

func byID(all []component.Command, id string) component.Command {
	i := slices.IndexFunc(all, func(k component.Command) bool { return k.ID == id })
	return all[i]
}

// commands builds the guide's command list. Most commands use global Alt/Ctrl
// chords that do not conflict with controls, so they remain active while typing
// inside an example.
func commands(
	c *state.Ctx, pages []page, at place, setAt func(place), seen state.Binding[view], find, list func(),
) []component.Command {
	program, toasts := state.Use(c, app.Current), state.Use(c, component.Toasts)
	theme, seed := state.Use(c, app.Theme), state.Use(c, app.ThemeSeed)
	examples := pages[at.page].examples

	all := []component.Command{
		{ID: finderID, Label: "Search", Keys: []string{"ctrl+o"}, Run: find},
		{Label: "Quit", Keys: []string{"ctrl+q"}, Run: program.Quit},
		{
			Label: "Next page", Keys: []string{"alt+down"}, Disabled: at.page == len(pages)-1,
			Run: func() { setAt(place{page: at.page + 1}) },
		},
		{
			Label: "Previous page", Keys: []string{"alt+up"}, Disabled: at.page == 0,
			Run: func() { setAt(place{page: at.page - 1}) },
		},
		{
			Label: "Next example", Keys: []string{"alt+right"}, Disabled: at.example >= len(examples)-1,
			Run: func() { setAt(place{page: at.page, example: at.example + 1}) },
		},
		{
			Label: "Previous example", Keys: []string{"alt+left"}, Disabled: at.example == 0,
			Run: func() { setAt(place{page: at.page, example: at.example - 1}) },
		},
		{
			ID: wholeID, Label: "Whole file", Keys: []string{"alt+w"}, Disabled: len(examples) == 0,
			Run: func() { seen.Update(func(v view) view { v.whole = !v.whole; return v }) },
		},
		{
			ID: copyID, Label: "Copy code", Keys: []string{"alt+c"}, Disabled: len(examples) == 0,
			Run: func() { copyCode(program, toasts, examples[at.example].source(seen.Get().whole)) },
		},
		{
			Label: "Behavior", Keys: []string{"alt+e"}, Disabled: len(examples) == 0,
			Run: func() { seen.Update(func(v view) view { v.behavior = !v.behavior; return v }) },
		},
		{
			ID: schemeID, Label: "Dark or light", Keys: []string{"alt+t"},
			Run: func() {
				seed.Update(func(s style.Seed) style.Seed { s.Scheme = theme.Scheme.Toggle(); return s })
			},
		},
	}
	for i := range all {
		all[i].Group, all[i].Global = guideGroup, true
	}
	// Keep "?" non-global so text inputs inside examples can still receive it.
	return append(all, component.Command{
		ID: keysID, Label: "Keyboard shortcuts", Keys: []string{"?"}, Group: guideGroup, Run: list,
	})
}

// copyCode writes code to the system clipboard and pushes a status toast.
func copyCode(program *app.App, toasts component.ToastHandle, code string) {
	told := app.Notification{ID: "copy", Title: "Copied the code", Tone: style.Success}
	if err := program.Clipboard().Write(code); err != nil {
		told = app.Notification{ID: "copy", Title: "Could not copy the code", Body: err.Error(), Tone: style.Danger}
	}
	toasts.Push(component.Toast{Notification: told})
}

// allCommands returns all registered commands, tagging commands registered by
// the active example so they appear in their own group after guide commands.
func allCommands(c *state.Ctx) []component.Command {
	all := slices.Clone(state.Use(c, component.Commands))
	for i := range all {
		switch all[i].Group {
		case guideGroup:
		case "":
			all[i].Group = "This example"
		default:
			all[i].Group = "This example: " + all[i].Group
		}
	}
	return all
}

type shortcutsProps struct {
	shown state.Binding[bool]
}

// shortcuts renders a modal dialog listing all active keyboard shortcuts.
var shortcuts = component.New(func(c *state.Ctx, props shortcutsProps) element.Node {
	return component.Dialog(component.DialogProps{Open: props.shown, Title: "Keyboard shortcuts"},
		component.HelpBar(component.HelpBarProps{Commands: allCommands(c), Expanded: state.Default(true)}),
	)
})

const guideGroup = "Guide"

// Command IDs referenced by header/panel buttons or excluded from the palette.
const (
	finderID = "finder"
	schemeID = "scheme"
	keysID   = "keys"
	wholeID  = "whole"
	copyID   = "copy"
)

type finderProps struct {
	guide *Guide
	open  func(page int)
	shown state.Binding[bool]
}

// finder renders the command palette containing all guide pages and commands.
var finder = component.New(func(c *state.Ctx, props finderProps) element.Node {
	pages, known := props.guide.pages, allCommands(c)
	all := make([]component.Command, 0, len(pages)+len(known))
	for i := range pages {
		p := &pages[i]
		all = append(all, component.Command{
			ID: "page:" + p.ID, Label: p.Title, Group: p.chapter, Keywords: []string{p.ID},
			Run: func() { props.open(i) },
		})
	}
	for _, k := range known {
		if k.ID != finderID {
			all = append(all, k)
		}
	}
	return component.CommandPalette(component.CommandPaletteProps{
		Open: props.shown, Commands: all, Grouped: true,
		Filter: component.Filter{Placeholder: "Go to a page or run a command"},
	})
})
