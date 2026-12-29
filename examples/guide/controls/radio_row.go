package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Size has its options side by side.
func Size() element.Node {
	return component.RadioGroup(component.RadioGroupProps[string]{
		Label: "Size", FlexDirection: style.Row,
		Value: state.Default("M"),
		Options: []component.Choice[string]{
			{Label: "Small", Value: "S"},
			{Label: "Medium", Value: "M"},
			{Label: "Large", Value: "L"},
		},
	})
}
