package controls

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Note starts with two rows and grows up to five.
var Note = component.View(func(c *state.Ctx) element.Node {
	note, setNote := state.UseState(c, "")
	words := len(strings.Fields(note))

	return component.TextArea(component.TextAreaProps{
		Label: "Note", Placeholder: "Press Enter a few times",
		Value: state.Bind(note, setNote),
		Rows:  2, MaxRows: 5,
		Hint: fmt.Sprintf("%d words", words),
	})
})
