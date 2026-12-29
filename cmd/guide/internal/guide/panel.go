package guide

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Horizontal page margins and inter-pane spacing in cells.
const (
	pageInset = 3 // Left and right margin around page content.
	partGap   = 3 // Horizontal gap between side-by-side panels.
)

// roomyFrom is the minimum terminal height that enables the 3-row header and
// bottom page margin.
const roomyFrom = 30

type panelProps struct {
	id      string
	title   string
	actions element.Node // Trailing header controls.
	sunk    bool         // Render as a sunken well (elevation -1) instead of a bordered card.
	fixed   bool         // Size to content height instead of flexing to fill available space.
}

// panel wraps a page section in a bordered card or sunken well with an optional
// title and action row.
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
