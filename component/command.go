package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/choice"
	"github.com/lotekrelay/matrix/state"
)

// Command is something the user can do: with its keys, a [Button], the [HelpBar] or the [CommandPalette].
type Command struct {
	Item
	Keys   []string // Key patterns that run it, such as "ctrl+s". The first is shown to the user.
	Global bool     // Takes its keys before the element with the focus does, so that they work in a text field.
	Run    func()   // Runs it.
}

// UseCommands makes commands available while the component is mounted, by their keys and in [Commands].
func UseCommands(c *state.Ctx, commands ...Command) {
	widget.UseCommands(c, widget.All(commands, func(k Command) widget.Command {
		return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
	}))
}

// Commands are those of all the components that are mounted: state.Use(c, component.Commands).
var Commands state.Usable[[]Command] = widget.CommandsAs(func(k widget.Command) Command {
	return Command{Item: widget.ItemAs[Item](k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
})

// HelpBarProps are the props of a [HelpBar].
type HelpBarProps struct {
	Props
	Commands   []Command        // Commands to show; nil is [Commands].
	Separator  string           // Text between two of them.
	Expandable bool             // Lets the user expand it into a list of all commands by group, also with "?".
	Expanded   state.Prop[bool] // Whether it is that list. It can be without Expandable, as in a dialog of the keys.
}

// HelpBar shows commands with their keys, as many as fit in a row. A click on one runs it.
func HelpBar(props HelpBarProps) *element.Element {
	return choice.HelpBar(choice.HelpBarProps{
		Props: widget.Props(props.Props), Separator: props.Separator, Expandable: props.Expandable,
		Expanded: props.Expanded,
		Commands: widget.All(props.Commands, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}

// CommandPaletteProps are the props of a [CommandPalette].
type CommandPaletteProps struct {
	Props
	Open     state.Prop[bool] // Whether it is on the screen.
	Commands []Command        // Commands to search; nil is [Commands].
	Filter   Filter           // Its search field, which always shows.
	Grouped  bool             // Lists commands on one line each below the heading of their group. Otherwise the description has a line of its own.
	MaxRows  int              // Most commands to show; zero is 8.
}

// CommandPalette is a dialog to search for a command and run it.
func CommandPalette(props CommandPaletteProps) *element.Element {
	return choice.CommandPalette(choice.CommandPaletteProps{
		Props: widget.Props(props.Props), Open: props.Open, Filter: widget.Filter(props.Filter),
		Grouped: props.Grouped, MaxRows: props.MaxRows,
		Commands: widget.All(props.Commands, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}
