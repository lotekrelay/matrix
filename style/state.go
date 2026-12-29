package style

import (
	"github.com/lotekrelay/matrix/internal/cond"
	"github.com/lotekrelay/matrix/internal/names"
)

// State is a bitmask of interactive and semantic element states combined with |.
//
// The runtime tracks element states for conditional [When] styling, components accept additional state flags via
// props, and list renderers pass item state to item render functions.
type State uint16

// Element states. Flags from Hovered through Dragged are managed exclusively by the runtime.
const (
	Selected     State = 1 << iota // Selected, checked, or active item.
	Mixed                          // Indeterminate or partially selected state.
	Expanded                       // Disclosed or expanded container.
	ReadOnly                       // Value is readable but not editable.
	Hovered                        // Pointer is over the element.
	FocusWithin                    // Element or one of its descendants has focus.
	Focused                        // Element has focus.
	FocusVisible                   // Element has focus and should display a focus indicator (e.g., after keyboard navigation).
	Editing                        // Element is actively capturing text input.
	Pressed                        // Element is being pressed or held down.
	DropTarget                     // A dragged item is hovering over the element.
	Dragged                        // Element is currently being dragged.
	Invalid                        // Element value failed validation.
	Busy                           // Element has an asynchronous operation in progress.
	Disabled                       // Element is non-interactive and ignores input.
)

// Has reports whether s contains all flags in o.
func (s State) Has(o State) bool {
	return s&o == o
}

// If returns s when on is true and 0 otherwise, for example State: style.Busy.If(saving).
func (s State) If(on bool) State {
	if on {
		return s
	}
	return 0
}

// String returns the flag names in s joined by "|".
func (s State) String() string {
	return names.State(uint16(s))
}

// When maps [Condition] rules to conditional styles, similar to CSS pseudo-classes, media queries, and container
// queries. The runtime evaluates When rules without re-rendering the component.
//
// When multiple rules match, later entries in this precedence order win: theme conditions; width conditions then
// height conditions (narrower ranges win over broader ones); state conditions ordered first by flag count and then by
// the highest-declared flag in the [State] enum. [Not] and [Any] inherit the precedence of their inner conditions.
// Nested When maps inside a matched style combine with the outer condition.
type When map[Condition]Style

// Condition matches an element or theme state for [When]. [State] matches when all of its flags are active. [Scheme],
// [Density], [RenderMode], and [MotionLevel] match against the active theme. Size and boolean combinator conditions
// are created with the functions below.
type Condition interface {
	condition()
}

// MinWidth matches when the parent provides at least cells columns.
func MinWidth(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MinWidth, cells)}
}

// MaxWidth matches when the parent provides at most cells columns.
func MaxWidth(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MaxWidth, cells)}
}

// MinHeight matches when the parent provides at least cells rows.
func MinHeight(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MinHeight, cells)}
}

// MaxHeight matches when the parent provides at most cells rows.
func MaxHeight(cells int) Condition {
	return struct {
		Condition
		cond.Rule
	}{Rule: cond.Space(cond.MaxHeight, cells)}
}

// Any matches when at least one of conditions matches, for example Any(Hovered, FocusVisible).
func Any(conditions ...Condition) Condition {
	return cond.Any(conditions, func(r cond.Rule) Condition {
		return struct {
			Condition
			cond.Rule
		}{Rule: r}
	})
}

// Not matches when condition does not match.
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
