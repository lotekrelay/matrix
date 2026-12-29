package content

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Compare works out what has changed between two texts.
var Compare = component.View(func(c *state.Ctx) element.Node {
	split, setSplit := state.UseState(c, true)
	words, setWords := state.UseState(c, true)
	more, setMore := state.UseState(c, false)

	around := 1
	if more {
		around = 4
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{ColumnGap: 2, FlexWrap: style.On},
			component.Checkbox(component.ToggleProps{
				Label: "Split", Value: state.Bind(split, setSplit),
			}),
			component.Checkbox(component.ToggleProps{
				Label: "Words", Value: state.Bind(words, setWords),
			}),
			component.Checkbox(component.ToggleProps{
				Label: "Context", Value: state.Bind(more, setMore),
			}),
		),
		component.DiffView(component.DiffViewProps{
			Old: before, New: after, FileName: "app.yaml",
			Split: split, SplitMinWidth: 36,
			WordDiff: words, ContextLines: around,
		}),
	)
})

const before = `name: oven
port: 8080
host: local
debug: true
log: info
retries: 3
`

const after = `name: oven
port: 9090
host: local
debug: true
log: info
retries: 5
`
