package controls

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const poem = "The sea is blue,\nthe sea is wide."

// Finder selects a word, and says where the caret is.
var Finder = component.View(func(c *state.Ctx) element.Node {
	at, setAt := state.UseState(c, component.TextCaret{})
	field := state.UseRef(c, component.TextHandle{})
	find := func(*event.MouseEvent) {
		from := max(at.Anchor, at.Offset)
		i := strings.Index(poem[from:], "sea")
		if i < 0 { // Start over from the top.
			from, i = 0, strings.Index(poem, "sea")
		}
		field.Current.Select(from+i, from+i+len("sea"))
		field.Current.Focus()
	}

	where := fmt.Sprintf("Line %d, column %d", at.Line+1, at.Column+1)
	if n := max(at.Offset-at.Anchor, at.Anchor-at.Offset); n > 0 {
		where += fmt.Sprintf(", %d selected", n)
	}
	return component.Col(component.Props{Gap: 1},
		component.TextArea(component.TextAreaProps{
			Ref: field, Label: "Poem", ReadOnly: true,
			Value: state.Default(poem), OnCaretMove: setAt,
		}),
		component.Text(where),
		component.Button(component.ButtonProps{
			Label: "Find the sea", AlignSelf: style.Start,
			OnClick: find,
		}),
	)
})
