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

// Toast represents a user notification used for pushing, rendering, and recording toast history.
type Toast struct {
	app.Notification
	Detail   string        // Extended text revealed when the toast is expanded.
	Icon     Icon          // Icon displayed before the title; defaults based on Tone when empty.
	Action   element.Node  // Optional action element rendered below the message, such as an undo button.
	Duration time.Duration // Display lifetime; zero defaults based on Tone, and negative persists until dismissed.

	// Populated by [ToastProvider].

	Count  int       // Number of times this toast has been pushed.
	Time   time.Time // Timestamp of the most recent push.
	Active bool      // Whether the toast is currently visible.
	Unread bool      // Whether the toast has not yet been viewed in the history center.
}

// ToastHandle manages toast notifications for a [ToastProvider]. Its methods are safe for concurrent use; the zero
// handle is a no-op.
type ToastHandle struct{ t *overlay.Toaster }

// Toasts provides the [ToastHandle] of the enclosing [ToastProvider] via state.Use(c, component.Toasts).
var Toasts *state.Context[ToastHandle] = state.NewContext(ToastHandle{})

// Push displays t and returns its ID, replacing any existing toast with the same ID.
func (h ToastHandle) Push(t Toast) (id string) {
	return h.t.Push(overlay.ToastOf(t))
}

// Dismiss removes the toast with the given id from the screen.
func (h ToastHandle) Dismiss(id string) {
	h.t.Dismiss(id)
}

// Clear dismisses all visible toasts.
func (h ToastHandle) Clear() {
	h.t.Clear()
}

// History returns a [state.Usable] yielding active and past toasts, ordered newest first.
func (h ToastHandle) History() state.Usable[[]Toast] {
	return overlay.HistoryAs[Toast](h.t)
}

// ClearHistory discards dismissed toasts from the history list.
func (h ToastHandle) ClearHistory() {
	h.t.ClearHistory()
}

// Center returns a [state.Usable] binding that reads and toggles whether the toast history panel is open.
func (h ToastHandle) Center() state.Usable[state.Binding[bool]] {
	return h.t.Center()
}

// ToastProviderProps configures a [ToastProvider].
type ToastProviderProps struct {
	style.Style                                                // Style applied to each toast; Margin offsets toasts from the terminal edges.
	Side        style.Side                                     // Terminal edge or corner where toasts appear; defaults to bottom right.
	MaxVisible  int                                            // Maximum visible toasts at once; zero defaults to 3.
	MaxHistory  int                                            // Maximum historical toasts retained; zero defaults to 50, and negative disables history.
	Duration    time.Duration                                  // Default lifetime for toasts whose Duration is zero.
	Render      func(toast Toast, dismiss func()) element.Node // Custom toast renderer; nil renders a [ToastCard].
}

// ToastProvider renders toast notifications pushed by descendants and manages the toast history panel.
func ToastProvider(props ToastProviderProps, children ...element.Node) *element.Element {
	return overlay.ToastProvider(overlay.ToastProviderProps{
		Style: props.Style, Side: props.Side, MaxVisible: props.MaxVisible, MaxHistory: props.MaxHistory,
		Duration: props.Duration, Render: overlay.RenderAs(props.Render),
		Provide: func(t *overlay.Toaster, inside ...element.Node) *element.Element {
			return element.Provide(Toasts, ToastHandle{t}, inside...)
		},
	}, children...)
}

// ToastCardProps configures a [ToastCard].
type ToastCardProps struct {
	Props
	Toast    Toast  // Toast notification to display.
	MaxLines int    // Maximum body lines shown before expansion; zero defaults to 4, and negative shows all lines.
	OnClose  func() // Callback for the close button; nil omits the close button.
	OnOpen   func() // Click callback that replaces the default inline expansion behavior.
}

// ToastCard renders a single [Toast].
func ToastCard(props ToastCardProps) *element.Element {
	return overlay.ToastCard(overlay.ToastCardProps{
		Props: widget.Props(props.Props), Toast: overlay.ToastOf(props.Toast), MaxLines: props.MaxLines,
		OnClose: props.OnClose, OnOpen: props.OnOpen,
	})
}

// ToastTrigger renders a button displaying the unread toast count that opens the toast history panel.
func ToastTrigger(props ButtonProps) *element.Element {
	return overlay.ToastTrigger(widget.ButtonProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Action: props.Action, Submit: props.Submit,
		Command: widget.CommandOf(props.Command, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}
