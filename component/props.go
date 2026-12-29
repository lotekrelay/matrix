package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Props holds the common attributes accepted by every component. Component-specific prop structs embed Props so its
// fields can be written directly in struct literals:
//
//	component.Button(component.ButtonProps{ID: "save", Label: "Save", Width: 12, Tone: style.Primary, OnClick: save})
//
// Pass a prebuilt Props or [style.Style] via its embedded field name (for example, ButtonProps{Props: props} or
// Props{Style: base}). Because Go prohibits mixing an embedded struct field with its promoted fields in the same
// literal, mutate individual fields beforehand (props.Label = "Save") or combine styles with [style.Merge].
type Props struct {
	Key string                   // Reconciliation key among siblings, preserving state across reorders.
	ID  string                   // Identifier used to look up the element via [app.App.Find].
	Ref state.Ref[*element.Host] // Receives the underlying *[element.Host] while mounted.

	Label   string // Accessible name and visible label for components that display one.
	Role    string // ARIA role (for example, "button"); built-in components set this automatically.
	Tooltip string // Tooltip text displayed while hovered or focused.

	// Shortcut is a display-only key hint (for example, "ctrl+k") shown in the tooltip. To bind an actual shortcut,
	// register a [Command] with [UseCommands].
	Shortcut string

	State    style.State // Additional visual states (for example, [style.Busy]); runtime-managed states like Hovered are ignored.
	Disabled bool        // Applies [style.Disabled], blocking input to this element and its descendants.

	Focusable bool // Allows the element to receive keyboard focus; interactive controls are focusable by default.
	AutoFocus bool // Moves keyboard focus to this element when it mounts.
	TabIndex  int  // Position in Tab traversal order; negative values exclude the element from Tab navigation.
	FocusTrap bool // Constrains Tab focus traversal within this element's subtree.

	Scroll   state.Prop[style.Point] // Scroll offset when Overflow is [style.OverflowScroll].
	CaretAt  *style.Point            // Content-relative cell for the text caret shown while focused; nil hides the caret.
	Drag     any                     // Non-nil enables dragging and supplies the Data field of [event.DragEvent].
	OnLayout func(element.Layout)    // Called when the element's position or size changes.

	style.Style
	event.Listeners
}

// Field extends [Props] with common form-control attributes for a value of type T. Custom controls can embed Field and
// pass Value to [state.UseBinding].
type Field[T any] struct {
	Props
	Value    state.Prop[T]       // Bound field value.
	Validate func(value T) error // Validates value; returned errors display after the control loses focus.
	Err      error               // External error (for example, from a server response); displays immediately.
	Hint     string              // Helper text displayed when no error is active.
	Required bool                // Marks the field as requiring a non-empty, selected, or true value.
	ReadOnly bool                // Applies [style.ReadOnly], allowing the value to be read and copied but not edited.
}
