package collections

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Squares has a hundred thousand items. Those that show are
// all that is drawn.
var Squares = component.View(func(c *state.Ctx) element.Node {
	numbers := state.UseMemo(c, func() []int {
		all := make([]int, 100_000)
		for i := range all {
			all[i] = i + 1
		}
		return all
	}, state.OnMount)

	return component.List(component.ListProps[int]{
		Label: "Squares", Height: style.Full,
		Items: numbers,
		ItemText: func(n int) string {
			return strconv.Itoa(n) + "² = " + strconv.Itoa(n*n)
		},
	})
})
