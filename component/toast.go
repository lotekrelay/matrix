package component

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/overlay"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Toast is a message to the user. The same type is pushed, drawn, and kept in the history.
type Toast struct {
	app.Notification
	Detail   string        // Further text, shown once the toast is opened.
	Icon     Icon          // Icon before the title; empty goes by the Tone.
	Action   element.Node  // Shown below the text, such as a button to undo something.
	Duration time.Duration // Time to show it for. Zero goes by the Tone, and negative is until it is dismissed.

	// Set by the provider.

	Count  int       // Number of times it was pushed.
	Time   time.Time // Time it was last pushed.
	Active bool      // It is on the screen.
	Unread bool      // The user has not seen it in the history yet.
}

// ToastHandle shows toasts. It can be used from any goroutine. The zero handle does nothing.
type ToastHandle struct{ t *overlay.Toaster }

// Toasts is the handle of the [ToastProvider] around a component: state.Use(c, component.Toasts).
var Toasts *state.Context[ToastHandle] = state.NewContext(ToastHandle{})

// Push shows t and returns its ID. It takes the place of a toast with the same ID.
func (h ToastHandle) Push(t Toast) (id string) {
	return h.t.Push(overlay.ToastOf(t))
}

// Dismiss takes the toast with an ID off the screen.
func (h ToastHandle) Dismiss(id string) {
	h.t.Dismiss(id)
}

// Clear takes all toasts off the screen.
func (h ToastHandle) Clear() {
	h.t.Clear()
}

// History returns the toasts there were and are, the newest first.
func (h ToastHandle) History() state.Usable[[]Toast] {
	return overlay.HistoryAs[Toast](h.t)
}

// ClearHistory forgets the toasts that are no longer on the screen.
func (h ToastHandle) ClearHistory() {
	h.t.ClearHistory()
}

// Center returns whether the list of all toasts is open, as a binding to open and close it.
func (h ToastHandle) Center() state.Usable[state.Binding[bool]] {
	return h.t.Center()
}

// ToastProviderProps are the props of a [ToastProvider].
type ToastProviderProps struct {
	style.Style                                                // Style of each toast. Its Margin is kept from the sides of the terminal.
	Side        style.Side                                     // Side or corner to show toasts at; zero is the bottom right.
	MaxVisible  int                                            // Most toasts to show at a time; zero is 3.
	MaxHistory  int                                            // Most toasts to remember; zero is 50, and negative is none.
	Duration    time.Duration                                  // Duration of toasts that have none.
	Render      func(toast Toast, dismiss func()) element.Node // Draws a toast; nil draws a [ToastCard].
}

// ToastProvider shows the toasts that children push, and a list of past ones.
func ToastProvider(props ToastProviderProps, children ...element.Node) *element.Element {
	return overlay.ToastProvider(overlay.ToastProviderProps{
		Style: props.Style, Side: props.Side, MaxVisible: props.MaxVisible, MaxHistory: props.MaxHistory,
		Duration: props.Duration, Render: overlay.RenderAs(props.Render),
		Provide: func(t *overlay.Toaster, inside ...element.Node) *element.Element {
			return element.Provide(Toasts, ToastHandle{t}, inside...)
		},
	}, children...)
}

// ToastCardProps are the props of a [ToastCard].
type ToastCardProps struct {
	Props
	Toast    Toast  // The toast.
	MaxLines int    // Most lines of text to show before it is opened; zero is 4, and negative is all.
	OnClose  func() // Called by the close button. Nil has none.
	OnOpen   func() // Called on a click, in place of showing all of the text.
}

// ToastCard draws a [Toast].
func ToastCard(props ToastCardProps) *element.Element {
	return overlay.ToastCard(overlay.ToastCardProps{
		Props: widget.Props(props.Props), Toast: overlay.ToastOf(props.Toast), MaxLines: props.MaxLines,
		OnClose: props.OnClose, OnOpen: props.OnOpen,
	})
}

// ToastTrigger is a button that shows the number of unread toasts and opens the list of all.
func ToastTrigger(props ButtonProps) *element.Element {
	return overlay.ToastTrigger(widget.ButtonProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Action: props.Action, Submit: props.Submit,
		Command: widget.CommandOf(props.Command, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}
