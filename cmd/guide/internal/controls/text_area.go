package controls

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Note starts at two rows and grows up to five rows as lines are added.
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

const settings = `# What the server says
motd = "Welcome to the machine, please wipe your feet"
port = 8080`

// Settings demonstrates line numbers and toggling word wrap in a TextArea.
var Settings = component.View(func(c *state.Ctx) element.Node {
	wrap, setWrap := state.UseState(c, false)
	how := style.WrapNone
	if wrap {
		how = style.WrapWord
	}

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "Wrap", Value: state.Bind(wrap, setWrap),
		}),
		component.TextArea(component.TextAreaProps{
			Label: "Settings", Value: state.Default(settings),
			Rows: 5, LineNumbers: true, TextWrap: how,
		}),
	)
})

// Message submits on Enter and inserts newlines with Shift+Enter.
var Message = component.View(func(c *state.Ctx) element.Node {
	draft, setDraft := state.UseState(c, "")
	sent, setSent := state.UseState(c, "Nothing sent yet")
	send := func(message string) {
		setSent(message)
		setDraft("")
	}

	return component.Col(component.Props{Gap: 1},
		component.Text(sent),
		component.TextArea(component.TextAreaProps{
			Label: "Message", Rows: 1, MaxRows: 4,
			Value:         state.Bind(draft, setDraft),
			SubmitOnEnter: true, OnSubmit: send,
			Hint: "Shift+Enter for a new line",
		}),
	)
})
