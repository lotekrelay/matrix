// Package overlay has the components that show something above everything else: dialogs, popovers and toasts. It
// also has the question of a component.Confirm, which often comes with them.
//
// # Layers
//
// Each of them is a [layer]: a portal with a box over all of the screen, which places the panel and gets the clicks
// beside it. One that keeps the focus takes the mouse from all that is behind it, too. Layers open above those that
// they are opened from, and otherwise in the order in which they open. Toasts are above all of them.
//
// Keys start at the element with the focus, which is in the topmost layer that keeps it. So Escape closes that one
// first. A popover that does not keep the focus listens at the root instead.
//
// # Embedding
//
// Other components use [Dialog] and [Popover] as they are. Both take a state.Prop for whether they are open, and lay
// out the panel by the style in their props.
package overlay
