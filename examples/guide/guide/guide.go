// Package guide shows documentation that can be used: pages of prose with examples that run beside their own code.
//
// A [Chapter] is data. [New] checks a number of them, and [Guide.App] is the program that shows them. All of it is made
// with the public packages of Matrix, so the guide is an example itself, the largest one.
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

// Theme is the look of the guide: a page of slate, the green of the name as its accent, and a quiet blue beside it,
// which the keywords in code have. It is the Theme of the options that the guide is run with. Whether it is dark or
// light is up to the terminal, until the reader changes it.
var Theme = style.Seed{Background: 0x181C24, Primary: 0x35C26D, Secondary: 0x8FA8F0}

// App returns the guide, opened at the page with an ID, or at the first page if there is none.
func (g *Guide) App(id string) element.Node {
	return component.ToastProvider(component.ToastProviderProps{},
		viewer(viewerProps{guide: g, start: max(slices.Index(g.PageIDs(), id), 0)}),
	)
}

// place is where the reader is.
type place struct {
	page    int
	example int // Of those of the page.
}

// view is how the reader looks at an example.
type view struct {
	whole    bool // Shows the whole file, not only what is below its imports.
	behavior bool // Shows what happens in the example.
}

type viewerProps struct {
	guide *Guide
	start int // Page to open.
}

// viewer is the guide: a line that says where the reader is, the pages beside the one that shows, and the keys.
var viewer = component.New(func(c *state.Ctx, props viewerProps) element.Node {
	pages := props.guide.pages
	terminal := state.Use(c, app.Viewport)
	at, setAt := state.UseState(c, place{page: props.start})
	seen := state.UseBinding(c, state.Default(view{behavior: true}))
	finding, find := state.UseState(c, false)
	listing, list := state.UseState(c, false) // The keys are on the screen.
	dragged, drag := state.UseState(c, 0)     // Cells that the reader has given the sidebar, or taken from it.

	open := state.UseCallback(c, func(page int) { setAt(place{page: page}) }, state.OnMount)
	all := commands(c, pages, at, setAt, seen, func() { find(true) }, func() { list(true) })
	component.UseCommands(c, all...)

	current := &pages[at.page]
	// Where there are rows to spare, the line at the top is as high as the buttons in it, and the last row stays free,
	// as a page on the web does not end at the very edge of its window.
	roomy, wide := terminal.H >= roomyFrom, terminal.W >= sidebarFrom
	below := 0
	if roomy {
		below = 1
	}
	var beside element.Node
	if wide {
		beside = sidebar(sidebarProps{guide: props.guide, current: at.page, open: open, roomy: roomy}).Memo()
	}
	// The sidebar keeps its width in cells while the terminal changes its own, so its share of the room is worked out
	// from that, and a move of the line is turned back into cells.
	fits := props.guide.sidebarWidth()
	room := float64(max(terminal.W-1, 1))
	inset := pageInset
	if !wide {
		inset = 1
	}
	return component.Col(component.Props{Width: style.Full, Height: style.Full},
		component.Dock(component.DockProps{FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero},
			component.SplitPane(component.SplitPaneProps{
				ID: "guide-split-pages", Label: "Pages and page",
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

// brand is the name of the guide, which stands at the top of the sidebar, or of the page where there is none.
func brand(theme style.Theme) element.Node {
	return component.RichText(component.Props{TextWrap: style.WrapNone, FlexShrink: style.Off},
		text.Span{Text: "◆ ", Ink: style.Ink{FG: theme.Primary}},
		text.Span{Text: "Matrix", Ink: style.Ink{FG: theme.FGHighlight, Attrs: style.Bold}})
}

// searchWidth is the cells of the search at the top of a page, where there is room for it.
const searchWidth = 32

// searchButton looks like a search field and opens the palette, which finds a page or a command by what is typed. Its
// key is written on it, as on the search of a page: that is where a reader looks for it.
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
	brand          bool // There is no sidebar that has the name.
	roomy          bool // There are rows for buttons as high as any other.
	cover          bool // The page is a cover, which does not say where the reader is.

	// What the reader can do by a click here.
	find, scheme, keys component.Command
}

// header is the line at the top of a page: where the reader is, and at its end the search and the buttons for the look
// of the guide and for its keys. Those are buttons with an icon, as large as any other button, and say what they do
// and by which key when the mouse is on them: a page does not list its keys all the time.
var header = component.New(func(c *state.Ctx, props headerProps) element.Node {
	theme := state.Use(c, app.Theme)
	terminal := state.Use(c, app.Viewport)
	quiet, faint := style.Style{FG: theme.FGSecondary}, style.Style{FG: theme.FGDisabled}
	// The buttons are for the mouse. Tab goes straight to the pages. They are an icon each, as large as any button,
	// and filled while the mouse is on them. What one does and which key does the same is in its hint.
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
		search = icon(props.find, component.IconSearch) // The field would take the room of the title.
	}
	height := 1
	if props.roomy {
		height = 3
	}
	var chapter, slash, title element.Node
	if props.cover {
		if props.brand {
			name = brand(theme) // Without the slash after it.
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

// byID returns the command with an ID.
func byID(all []component.Command, id string) component.Command {
	i := slices.IndexFunc(all, func(k component.Command) bool { return k.ID == id })
	return all[i]
}

// commands returns everything that the reader can do in the guide. The keys are chords that no control of Matrix has a
// use for, and they are global: they work while the reader types into an example.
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
	// The list of the keys opens with the key that it has on a page. It is a character, so it is one of those that a
	// text field keeps for itself.
	return append(all, component.Command{
		ID: keysID, Label: "Keyboard shortcuts", Keys: []string{"?"}, Group: guideGroup, Run: list,
	})
}

// copyCode puts code on the clipboard and tells the reader how that went.
func copyCode(program *app.App, toasts component.ToastHandle, code string) {
	told := app.Notification{ID: "copy", Title: "Copied the code", Tone: style.Success}
	if err := program.Clipboard().Write(code); err != nil {
		told = app.Notification{ID: "copy", Title: "Could not copy the code", Body: err.Error(), Tone: style.Danger}
	}
	toasts.Push(component.Toast{Notification: told})
}

// allCommands returns the commands of the guide and those of the example that shows, each in a group that tells whose
// they are. The guide registers its own first, so they come first here.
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

// shortcuts is the list of all keys, in a dialog. The reader opens it with the button for it or with its key, as on a
// page, which has no line of keys at its foot. A click on a command runs it.
var shortcuts = component.New(func(c *state.Ctx, props shortcutsProps) element.Node {
	return component.Dialog(component.DialogProps{Open: props.shown, Title: "Keyboard shortcuts"},
		component.HelpBar(component.HelpBarProps{Commands: allCommands(c), Expanded: state.Default(true)}),
	)
})

// guideGroup is the group of the commands of the guide itself.
const guideGroup = "Guide"

// IDs of the commands that something else than their keys has a use for: the palette does not list the one that opens
// it, and there are buttons for it and for the others.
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

// finder is the palette: every page by its name, and every command there is.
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
