package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Props is what every component takes. All other props embed it, so its fields are theirs:
//
//	component.Button(component.ButtonProps{ID: "save", Label: "Save", Width: 12, Tone: style.Primary, OnClick: save})
//
// A whole set of props, or a whole style, is passed as the part that it is: ButtonProps{Props: props} and
// Props{Style: base}. A literal cannot set single fields of the same part next to it. Set them first, as in
// props.Label = "Save", or use [style.Merge].
type Props struct {
	Key string                   // Identity among its siblings, so that its state stays with it when they are reordered.
	ID  string                   // Name to find it by, with [app.App.Find].
	Ref state.Ref[*element.Host] // Gets hold of the element while it is mounted.

	Label   string // What it is called. A component that shows a label shows this one.
	Role    string // What it is, as an ARIA role such as "button". The components of this package set it by themselves.
	Tooltip string // Hint to show beside it while the mouse rests on it or it has the focus.

	// Shortcut is the key that does what a press on it does, such as "ctrl+k". The hint shows it. It does not make the
	// key work: a [Command] with [UseCommands] does.
	Shortcut string

	State    style.State // States to add, such as [style.Busy]. Those that only the runtime knows, such as Hovered, are ignored.
	Disabled bool        // Adds [style.Disabled]: it takes no input, and neither does anything inside it.

	Focusable bool // Can have the focus. Controls can in any case.
	AutoFocus bool // Takes the focus when it mounts.
	TabIndex  int  // Place in the order of the Tab key. A negative one leaves it out.
	FocusTrap bool // Keeps the focus inside.

	Scroll   state.Prop[style.Point] // How far it is scrolled, if its Overflow is [style.OverflowScroll].
	CaretAt  *style.Point            // Cell of its content with the text caret, which shows while it has the focus. Nil has none.
	Drag     any                     // Lets it be dragged. This is the Data of the [event.DragEvent]; nil does not.
	OnLayout func(element.Layout)    // Called when its place or size has changed.

	style.Style
	event.Listeners
}

// Field is a form control: [Props] with a value of type T. All controls of this package are one. One of your own embeds
// it, and passes Value to [state.UseBinding].
type Field[T any] struct {
	Props
	Value    state.Prop[T]       // Value to edit.
	Validate func(value T) error // Returns what is wrong with a value. It shows once the user has left the control.
	Err      error               // Something else that is wrong, such as what a server has said. It shows at once.
	Hint     string              // Help to show while nothing is wrong.
	Required bool                // Needs an answer: some text, an option, or to be on.
	ReadOnly bool                // Adds [style.ReadOnly]: the value can be read and copied, but not changed.
}
