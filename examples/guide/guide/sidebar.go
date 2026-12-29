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

// sidebarFrom is the width of the terminal from which there is room for the sidebar. Below it the search leads to the
// pages.
const sidebarFrom = 104

// What the sidebar keeps free at its sides, and the cells that a row of its tree has around the title of a page: the
// cell before a row and the one after it, the room for the marks of a chapter and of a page, the space at the end of a
// row, and the scrollbar.
const (
	railInset = 2
	rowAround = 2 + 2 + 2 + 1 + 1
)

// sidebarWidth returns how many cells the sidebar has until the reader gives it more or less: what it takes to show
// the longest of its titles.
func (g *Guide) sidebarWidth() int {
	return railInset + rowAround + g.longest + 3
}

// nav is a row of the sidebar: a chapter, or one of its pages.
type nav struct {
	title string
	page  int   // Index of the page, or -1 for a chapter.
	pages []nav // Those of a chapter.
}

func (n nav) key() string {
	if n.page < 0 {
		return "chapter " + n.title
	}
	return strconv.Itoa(n.page)
}

// chapters returns the pages as a tree: the chapters, with their pages below them.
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
	roomy   bool // The name is in a line as high as the one at the top of the page.
}

// sidebar is the pages as a tree, below the name of the guide. A chapter shows its pages while it is open, and the one
// of the page that shows is. The page follows the selection, so the arrow keys leaf through the guide.
var sidebar = component.New(func(c *state.Ctx, props sidebarProps) element.Node {
	pages := props.guide.pages
	theme := state.Use(c, app.Theme)
	tree := state.UseMemo(c, func() []nav { return chapters(pages) }, state.On(len(pages)))
	here := "chapter " + pages[props.current].chapter
	selected, setSelected := state.UseState(c, strconv.Itoa(props.current))
	open, setOpen := state.UseState(c, []string{here})
	// The reader may have come to the page by the search or by a key: then the tree goes there as well.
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
		// The name stands in the column of the marks of the chapters.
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
				// A chapter is a heading. The page that shows has the accent, as what is current does.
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
