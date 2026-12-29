package collections

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Mail is an item with more to say than fits in a row.
type Mail struct{ From, Subject, Body string }

var mails = []Mail{
	{"Ada", "Notes on the engine", "It weaves algebraic " +
		"patterns just as the loom weaves flowers and leaves."},
	{"Grace", "Found the bug", "It was a moth. It is " +
		"taped into the log book now."},
	{"Edsger", "On the last program", "Testing shows the " +
		"presence of bugs, and never their absence."},
	{"Barbara", "Types", "What is true of a thing has to " +
		"be true of everything that takes its place."},
}

// Mails draws its rows. The one that is selected is higher.
var Mails = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	subject := func(m Mail) string { return m.Subject }

	row := func(e component.Entry[Mail]) element.Node {
		from := style.Style{FG: theme.FGSecondary}
		if e.State.Has(style.Hovered) {
			from.FG = theme.Primary
		}
		var body element.Node
		if e.State.Has(style.Selected) {
			body = component.Text(e.Item.Body)
		}
		return component.Col(component.Props{},
			component.Text(e.Item.From, from),
			component.RichText(component.Props{},
				text.Mark(e.Item.Subject, style.Ink{
					Attrs: style.Bold,
				}, e.Matches...)...),
			body,
		)
	}
	return component.List(component.ListProps[Mail]{
		Label: "Mail", Height: style.Full,
		Items: mails, ItemKey: subject, ItemText: subject,
		Selected: state.Default("Found the bug"),
		Filter:   component.Filter{Show: true},
		Render:   row,
	})
})
