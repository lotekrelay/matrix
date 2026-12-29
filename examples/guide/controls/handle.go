package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
)

// Comment has buttons that write into its field.
var Comment = component.View(func(c *state.Ctx) element.Node {
	text, setText := state.UseState(c, "Read the manual first")
	field := state.UseRef(c, component.TextHandle{})
	bold := func(*event.MouseEvent) {
		at := field.Current.Caret()
		start := min(at.Anchor, at.Offset)
		end := max(at.Anchor, at.Offset)
		field.Current.Insert("**" + text[start:end] + "**")
		field.Current.Focus()
	}
	sign := func(*event.MouseEvent) {
		end := len(text)
		field.Current.Replace(end, end, " (Ada)")
		field.Current.Focus()
	}

	return component.Col(component.Props{Gap: 1},
		component.ButtonGroup(component.Props{Label: "Format"},
			component.Button(component.ButtonProps{
				Label: "Bold", OnClick: bold,
			}),
			component.Button(component.ButtonProps{
				Label: "Sign", OnClick: sign,
			}),
		),
		component.TextArea(component.TextAreaProps{
			Ref: field, Label: "Comment",
			Value: state.Bind(text, setText),
		}),
	)
})
