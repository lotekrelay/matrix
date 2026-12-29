package guide

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// The space of the guide. It is a page: the sidebar is at its edge, with a thin line to the rest, and what a page of
// the guide shows keeps the same space from that line, from the end of the terminal and between its parts.
const (
	pageInset = 3 // Cells from the line of the sidebar and from the end of the terminal to what a page shows.
	partGap   = 3 // Cells between two parts beside each other, which looks like the line between two above each other.
)

// roomyFrom is the height of the terminal from which the line at the top of the guide is as high as a button, and the
// last row stays free.
const roomyFrom = 30

type panelProps struct {
	id      string       // Name to find it by.
	title   string       // What it is, above what it shows. It may be empty.
	actions element.Node // Buttons at the end of the line of the title, for what the reader can do with the part.
	sunk    bool         // It is a well in the page, as a block of code is on a page. Otherwise it is a card.
	fixed   bool         // It is as high as what is in it. Otherwise it takes the room there is.
}

// panel is a part of a page of the guide: a card with its title above what it shows, as a section of a page on the web
// is in a container of its own. A card is a region with a thin line around it. Code is in a well instead, which is
// filled, as a block of code is.
var panel = component.New(func(c *state.Ctx, props panelProps) element.Node {
	theme := state.Use(c, app.Theme)
	card := component.CardProps{}
	card.ID, card.MinWidth = props.id, style.Zero
	if props.fixed {
		card.FlexShrink = style.Off
	} else {
		card.FlexGrow, card.FlexBasis, card.MinHeight = 1, style.Zero, style.Zero
	}
	ink := style.Ink{FG: theme.FGHighlight, Attrs: style.Bold}
	if props.sunk {
		card.Elevation, ink = -1, style.Ink{FG: theme.FGSecondary}
	}
	if props.title != "" || props.actions != nil {
		card.Header = component.Row(component.Props{Gap: 1, AlignItems: style.Center},
			component.Text(props.title, style.Style{Ink: ink, TextWrap: style.WrapTruncate}),
			component.Spacer(),
			props.actions,
		)
	}
	return component.Card(card, element.Children(c)...)
})
