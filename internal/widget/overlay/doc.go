// Package overlay implements components rendered above the rest of the UI:
// dialogs, popovers, and toasts, along with [Confirm] prompts.
//
// # Layers
//
// Each overlay renders inside a [layer]: a fullscreen portal box that positions
// the panel and catches clicks outside it. Modal layers trap focus and block
// pointer events from reaching underlying content. Nested overlays stack above
// the layer that opened them; sibling layers stack in opening order. Toasts
// stack above all other layers.
//
// Key events start at the focused element, which lives in the topmost
// focus-trapping layer, so Escape closes that layer first. Non-modal popovers
// do not trap focus and listen for dismissal events at the root instead.
//
// # Embedding
//
// Other components embed [Dialog] and [Popover] directly. Both accept a
// state.Prop for open state and lay out their panel using the style in their
// props.
package overlay
