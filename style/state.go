package style

import (
	"github.com/lotekrelay/matrix/internal/cond"
	"github.com/lotekrelay/matrix/internal/names"
)

// State is what an element is going through, as a set of flags combined with |.
//
// It is the one vocabulary for it. The runtime keeps it for every element on the screen, styles react to it with
// [When], components are given further states in their props, and lists hand it to the functions that draw their items.
type State uint16

// States. Those from Hovered to Dragged are kept by the runtime alone.
const (
	Selected     State = 1 << iota // It is the chosen one: checked, current or picked.
	Mixed                          // Part of what it stands for is selected.
	Expanded                       // What it discloses shows.
	ReadOnly                       // Its value cannot be changed.
	Hovered                        // The mouse is over it.
	FocusWithin                    // It, or something inside it, has the focus.
	Focused                        // It has the focus.
	FocusVisible                   // It has the focus and should show it, as after a key press.
	Editing                        // Keys that are typed go into it.
	Pressed                        // It is held down.
	DropTarget                     // Something is dragged over it.
	Dragged                        // It is being dragged.
	Invalid                        // Its value is not acceptable.
	Busy                           // It is working on something.
	Disabled                       // It takes no input.
)

// Has reports whether s includes every state in o.
func (s State) Has(o State) bool {
	return s&o == o
}

// If returns s if on is true and no state otherwise, as in State: style.Busy.If(saving).
func (s State) If(on bool) State {
	if on {
		return s
	}
	return 0
}

// String returns the names of the states in s joined with "|".
func (s State) String() string {
	return names.State(uint16(s))
}

// When is a set of styles that apply only under a [Condition], like CSS pseudo-classes, media queries and container
// queries. The runtime applies them without rendering the component again.
//
// Where several apply, later ones in this order win: conditions on the theme; on width, then on height, those that are
// met less often after the others; on states, first by how many states they name and then by the last one in the order
// of their declaration. [Not] and [Any] rank as what they are made of. A When inside one of the styles adds to its
// condition.
type When map[Condition]Style

// Condition is when a style in [When] applies. A [State] is met by an element that is in all of its states. A [Scheme],
// a [Density], a [RenderMode] and a [MotionLevel] are met under a theme that has them. The functions below make the
// others.
type Condition interface {
	condition()
}

// MinWidth is met where the parent offers at least that many columns.
func MinWidth(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MinWidth, cells)}
}

// MaxWidth is met where the parent offers at most that many columns.
func MaxWidth(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MaxWidth, cells)}
}

// MinHeight is met where the parent offers at least that many rows.
func MinHeight(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MinHeight, cells)}
}

// MaxHeight is met where the parent offers at most that many rows.
func MaxHeight(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MaxHeight, cells)}
}

// Any is met where one of conditions is, as in Any(Hovered, FocusVisible).
func Any(conditions ...Condition) Condition {
	return cond.Any(conditions, func(r cond.Rule) Condition {
		return struct {
			Condition
			cond.Rule
		}{Rule: r}
	})
}

// Not is met where condition is not.
func Not(condition Condition) Condition {
	return cond.Not(condition, func(r cond.Rule) Condition {
		return struct {
			Condition
			cond.Rule
		}{Rule: r}
	})
}

func (State) condition()       {}
func (Scheme) condition()      {}
func (Density) condition()     {}
func (RenderMode) condition()  {}
func (MotionLevel) condition() {}
