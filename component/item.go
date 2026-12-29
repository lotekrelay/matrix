package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Item describes an entry in a list, option set, tab bar, or command registry.
type Item struct {
	ID          string   // Unique identifier among sibling items; defaults to Label when empty.
	Label       string   // Primary display label.
	Icon        Icon     // Icon displayed before the label.
	Badge       string   // Short trailing text, such as a count.
	Description string   // Secondary descriptive text.
	Group       string   // Group heading under which to list the item.
	Keywords    []string // Additional search terms for filtering.
	Disabled    bool     // Prevents selecting or activating the item.
}

// Choice pairs an [Item] with a typed value for selection controls.
//
// When no selection has been made, the control's value is the zero value of T. If a Choice has that zero value, it
// starts selected.
type Choice[T comparable] struct {
	Item
	Value T // Value represented by this choice.
}

// Panel pairs an [Item] with body content for [Tabs] and [Accordion].
type Panel struct {
	Item
	Content element.Node // Body displayed when the panel is active or expanded.
}

// Entry wraps an item with rendering and interaction metadata passed to item callbacks.
type Entry[T any] struct {
	Item    T            // Underlying item value.
	Key     string       // Resolved unique key for the item.
	Index   int          // 0-based index of the item in the input slice.
	Depth   int          // 0-based nesting depth in a [Tree].
	State   style.State  // Active visual states, such as Selected and Hovered.
	Matches []text.Range // Filter match ranges styled for use with [text.Mark].
}

// Filter configures the search input of a collection or choice component.
type Filter struct {
	Show        bool               // Displays the search input.
	Query       state.Prop[string] // Current search query text.
	Placeholder string             // Placeholder text displayed when the query is empty.
	Empty       element.Node       // Content shown when no items match; nil displays a default message.
	Manual      bool               // Disables built-in filtering so the caller can filter items using Query directly.
	Loading     bool               // Displays a loading indicator while more results are pending.
}

// Icon identifies a one- or two-cell glyph: either one of the built-in constants below or any literal string (for
// example, "★").
type Icon string

// Built-in icons.
const (
	IconPlus         Icon = ":plus:"
	IconMinus        Icon = ":minus:"
	IconReset        Icon = ":reset:"
	IconTheme        Icon = ":theme:"
	IconClose        Icon = ":close:"
	IconCheck        Icon = ":check:"
	IconSearch       Icon = ":search:"
	IconPlay         Icon = ":play:"
	IconPause        Icon = ":pause:"
	IconChevronLeft  Icon = ":chevron-left:"
	IconChevronRight Icon = ":chevron-right:"
	IconChevronUp    Icon = ":chevron-up:"
	IconChevronDown  Icon = ":chevron-down:"
)

// Glyph returns the text representation used to draw i in Text Mode.
func (i Icon) Glyph() string {
	return widget.Icon(i).Glyph()
}
