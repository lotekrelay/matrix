package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Item is what there is to say about one of many: an option, a tab, a command.
type Item struct {
	ID          string   // Identity among the others. If it is empty, that is the Label.
	Label       string   // Name to show.
	Icon        Icon     // Icon before the label.
	Badge       string   // Short text after the label, such as a count.
	Description string   // Secondary text.
	Group       string   // Heading to list it under.
	Keywords    []string // Other words that a search finds it by.
	Disabled    bool     // Cannot be chosen.
}

// Choice is an [Item] that stands for a value.
//
// Where nothing has been chosen yet the value is the zero value of T. If an option has that as well, it is chosen from
// the start.
type Choice[T comparable] struct {
	Item
	Value T // Value that it stands for.
}

// Panel is an [Item] with content, for [Tabs] and [Accordion].
type Panel struct {
	Item
	Content element.Node // Shown when the panel is chosen.
}

// Entry is an item as a component draws it. Functions that draw or handle a single item get one.
type Entry[T any] struct {
	Item    T            // The item.
	Key     string       // Identity of the item.
	Index   int          // Index of the item among those that were given.
	Depth   int          // Level of the item in a tree, from 0.
	State   style.State  // States that it is in, such as Selected and Hovered.
	Matches []text.Range // Parts of its text that the filter has found, in the ink to show them in, for [text.Mark].
}

// Filter is the search field of a component with many items.
type Filter struct {
	Show        bool               // Has the field.
	Query       state.Prop[string] // Text in the field.
	Placeholder string             // Text to show while the field is empty.
	Empty       element.Node       // Shown when nothing matches. Nil is a line that says so.
	Manual      bool               // Shows all items as they are, for a caller that searches by Query itself.
	Loading     bool               // Shows that there are more to come.
}

// Icon is a picture of one or two cells: one of those below, or any characters, as in Icon: "★".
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

// Glyph returns the characters that i is drawn with in Text Mode.
func (i Icon) Glyph() string {
	return widget.Icon(i).Glyph()
}
