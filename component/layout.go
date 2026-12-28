package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Responsive measures its container and calls render with the resulting content rectangle.
func Responsive(st style.Style, render func(style.Rect) element.Node) *element.Element {
	panic("not implemented")
}

// MotionProps configures layout-position spring animation in [Motion].
type MotionProps struct {
	Style    style.Style        // Outer measuring container style.
	X        int                // Static horizontal visual offset in cells.
	Y        int                // Static vertical visual offset in cells.
	Spring   state.SpringConfig // Spring physics parameters for layout transitions.
	Disabled bool               // Disable spring animation and apply offsets immediately.
}

// Motion spring-animates visual translation whenever its committed layout position changes.
func Motion(props MotionProps, children ...element.Node) *element.Element {
	panic("not implemented")
}

// DockProps configures a [Dock] split-ratio persistence container.
type DockProps struct {
	Ratios   map[string]float64       // Controlled map of SplitPane IDs to ratios.
	OnChange func(map[string]float64) // Called with an updated ratio map when a pane resizes.
	Style    style.Style              // Outer container style overrides.
}

// Dock persists and shares split ratios across named descendant [SplitPane] components.
func Dock(props DockProps, children ...element.Node) *element.Element {
	panic("not implemented")
}

// SplitPaneProps configures a resizable two-pane [SplitPane].
type SplitPaneProps struct {
	DefaultRatio float64       // Initial first-pane fraction in (0, 1).
	Ratio        *float64      // Controlled first-pane fraction clamped to [0, 1].
	Vertical     bool          // Stack panes vertically instead of side by side.
	MinFirst     int           // Minimum cell size of the first pane.
	MinSecond    int           // Minimum cell size of the second pane.
	ID           string        // Divider focus ID and persistence key within an ancestor Dock.
	Style        style.Style   // Outer container style overrides.
	OnChange     func(float64) // Called with the clamped ratio during drag or keyboard resize.
}

// SplitPane renders two clipped panes separated by a draggable and keyboard-resizable divider.
func SplitPane(props SplitPaneProps, first, second element.Node) *element.Element {
	panic("not implemented")
}
