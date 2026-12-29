package guide

import (
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// sidebarFrom is the minimum terminal width required to display the sidebar;
// narrower viewports navigate through the command palette.
const sidebarFrom = 104

// Sidebar horizontal padding and per-row tree chrome width (row padding,
// chapter/page indentation and chevrons, trailing gap, and scrollbar).
const (
	railInset = 2
	rowAround = 2 + 2 + 2 + 1 + 1
)

// sidebarWidth returns the default sidebar width in cells, sized to fit the
// longest chapter or page title without truncation.
func (g *Guide) sidebarWidth() int {
	return railInset + rowAround + g.longest + 3
}

// nav is a node in the sidebar tree, representing either a chapter or a page.
type nav struct {
	title string
	page  int   // Page index, or -1 for a chapter header.
	pages []nav // Child pages when page == -1.
}

func (n nav) key() string {
	if n.page < 0 {
		return "chapter " + n.title
	}
	return strconv.Itoa(n.page)
}

// chapters groups flat pages into a two-level chapter/page navigation tree.
func chapters(pages []page) []nav {
	var all []nav
	for i := range pages {
		p := &pages[i]
		if len(all) == 0 || all[len(all)-1].title != p.chapter {
			all = append(all, nav{title: p.chapter, page: -1})
		}
		at := &all[len(all)-1]
		at.pages = append(at.pages, nav{title: p.Title, page: i})
	}
	return all
}

type sidebarProps struct {
	guide   *Guide
	current int
	open    func(page int)
	roomy   bool // Match the 3-row header height on tall viewports.
}

// sidebar renders the Matrix brand header and collapsible chapter/page tree.
// Selecting a page row opens that page immediately so arrow keys step through
// the guide.
var sidebar = component.New(func(c *state.Ctx, props sidebarProps) element.Node {
	pages := props.guide.pages
	theme := state.Use(c, app.Theme)
	tree := state.UseMemo(c, func() []nav { return chapters(pages) }, state.On(len(pages)))
	here := "chapter " + pages[props.current].chapter
	selected, setSelected := state.UseState(c, strconv.Itoa(props.current))
	open, setOpen := state.UseState(c, []string{here})
	// Sync tree selection and expansion when navigation comes from search or keyboard shortcuts.
	state.UseEffect(c, func() state.Cleanup {
		setSelected(strconv.Itoa(props.current))
		if !slices.Contains(open, here) {
			setOpen(append(slices.Clone(open), here))
		}
		return nil
	}, state.On(props.current))

	visit := func(e component.Entry[nav]) {
		setSelected(e.Key)
		if e.Item.page >= 0 {
			props.open(e.Item.page)
		}
	}
	height := 1
	if props.roomy {
		height = 3
	}
	return component.Col(component.Props{
		ID: "guide-pages", FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
		Padding: style.Edges{Left: railInset, Right: 1},
	},
		// Align the brand mark with the chapter tree icons.
		component.Row(component.Props{
			Height: style.Cells(height), FlexShrink: style.Off, AlignItems: style.Center, Padding: style.XY(2, 0),
		}, brand(theme)),
		component.Tree(component.TreeProps[nav]{
			Label: "Pages", Items: tree,
			ItemKey:  nav.key,
			ItemText: func(n nav) string { return n.title },
			Children: func(n nav) []nav { return n.pages },
			Leaf:     func(n nav) bool { return n.page >= 0 },
			Expanded: state.Bind(open, setOpen),
			Selected: state.Bind(selected, nil),
			OnSelect: visit,
			Render: func(e component.Entry[nav]) element.Node {
				// Style chapters as bold headings and highlight the active page with the primary accent.
				look := style.Style{TextWrap: style.WrapTruncate, FG: theme.FGSecondary}
				switch {
				case e.Item.page < 0:
					look.Ink = style.Ink{FG: theme.FG, Attrs: style.Bold}
				case e.State.Has(style.Selected):
					look.Ink = style.Ink{FG: theme.Primary, Attrs: style.Bold}
				}
				return component.Text(e.Item.title, look)
			},
			ScrollMargin: 1,
		}),
	)
})
