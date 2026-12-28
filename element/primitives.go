package element

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Span is an inline styled text run used inside [RichText].
type Span struct {
	Text  string      // Plain text content; ANSI escapes are stripped on construction.
	Style style.Style // Style overriding the enclosing RichText style.
}

// S returns a [Span] with text and an optional style override.
func S(text string, st ...style.Style) Span {
	panic("not implemented")
}

// PortalProps configures a top-level [Portal] overlay layer.
type PortalProps struct {
	ZIndex    int  // Stacking order above the root layer; zero defaults to 100.
	FocusTrap bool // Constrain keyboard focus within the portal while mounted.
}

// ErrorBoundaryProps configures panic recovery in an [ErrorBoundary].
type ErrorBoundaryProps struct {
	Fallback func(err error, stack string, reset func()) Node // Renders replacement UI after a panic.
	OnError  func(err error, stack string)                    // Called once per committed caught panic.
}

// RevealOrder controls how [SuspenseList] reveals direct [Suspense] children.
type RevealOrder uint8

// Suspense reveal policies.
const (
	RevealTogether  RevealOrder = iota // Reveal all children together once all are ready.
	RevealForwards                     // Reveal children in first-to-last order.
	RevealBackwards                    // Reveal children in last-to-first order.
)

// Box creates a flex or grid layout container element.
func Box(props Props, children ...Node) *Element {
	panic("not implemented")
}

// Row creates a horizontal flex container element.
func Row(props Props, children ...Node) *Element {
	panic("not implemented")
}

// Col creates a vertical flex container element.
func Col(props Props, children ...Node) *Element {
	panic("not implemented")
}

// Grid creates a two-dimensional CSS Grid container element.
func Grid(props Props, children ...Node) *Element {
	panic("not implemented")
}

// Spacer returns an expanding empty [Box] that absorbs remaining flex space.
func Spacer() *Element {
	panic("not implemented")
}

// Text creates a plain text element with optional styling.
func Text(content string, st ...style.Style) *Element {
	panic("not implemented")
}

// RichText creates a multi-span styled text element accepting full [Props].
func RichText(props Props, spans ...Span) *Element {
	panic("not implemented")
}

// Pixels creates a pixel-buffer element that redraws when data or bounds change.
func Pixels[D any](mode graphics.Mode, data D, props Props, draw func(fb *graphics.Framebuffer, data D)) *Element {
	panic("not implemented")
}

// Fragment groups children without inserting an extra host layout box.
func Fragment(children ...Node) *Element {
	panic("not implemented")
}

// Portal mounts children in a top-level overlay layer above the main tree.
func Portal(props PortalProps, children ...Node) *Element {
	panic("not implemented")
}

// ErrorBoundary catches panics in descendant renders, effects, and async actions.
func ErrorBoundary(props ErrorBoundaryProps, children ...Node) *Element {
	panic("not implemented")
}

// Suspense renders fallback while any descendant suspends on an unresolved resource.
func Suspense(fallback Node, children ...Node) *Element {
	panic("not implemented")
}

// SuspenseList coordinates the reveal order of direct [Suspense] children.
func SuspenseList(order RevealOrder, children ...Node) *Element {
	panic("not implemented")
}

// Activity shows children when visible is true, or parks them offscreen preserving state.
func Activity(visible bool, children ...Node) *Element {
	panic("not implemented")
}

// StrictMode double-invokes descendant renders and effects in development to expose impurities.
func StrictMode(children ...Node) *Element {
	panic("not implemented")
}
