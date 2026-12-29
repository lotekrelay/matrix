package component

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/choice"
	"github.com/lotekrelay/matrix/state"
)

// Command defines a user action invocable via keyboard shortcuts, a [Button], [HelpBar], or [CommandPalette].
type Command struct {
	Item
	Keys   []string // Key patterns that trigger the command (for example, "ctrl+s"); the first is displayed as the shortcut hint.
	Global bool     // Intercepts matching keys before the focused element, allowing shortcuts to fire inside text inputs.
	Run    func()   // Callback executed when the command triggers.
}

// UseCommands registers commands for the lifetime of the current component, binding their shortcuts and exposing them
// through [Commands].
func UseCommands(c *state.Ctx, commands ...Command) {
	widget.UseCommands(c, widget.All(commands, func(k Command) widget.Command {
		return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
	}))
}

// Commands yields all commands registered by currently mounted components via state.Use(c, component.Commands).
var Commands state.Usable[[]Command] = widget.CommandsAs(func(k widget.Command) Command {
	return Command{Item: widget.ItemAs[Item](k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
})

// HelpBarProps configures a [HelpBar].
type HelpBarProps struct {
	Props
	Commands   []Command        // Commands to display; nil defaults to [Commands].
	Separator  string           // Text placed between adjacent command entries.
	Expandable bool             // Allows expanding the bar into a grouped list of all commands, including via "?".
	Expanded   state.Prop[bool] // Controls whether the full grouped list is shown; works even when Expandable is false.
}

// HelpBar displays as many commands and key hints as fit on a single row. Clicking a command runs it.
func HelpBar(props HelpBarProps) *element.Element {
	return choice.HelpBar(choice.HelpBarProps{
		Props: widget.Props(props.Props), Separator: props.Separator, Expandable: props.Expandable,
		Expanded: props.Expanded,
		Commands: widget.All(props.Commands, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}

// CommandPaletteProps configures a [CommandPalette].
type CommandPaletteProps struct {
	Props
	Open     state.Prop[bool] // Controls whether the palette is visible.
	Commands []Command        // Commands to search; nil defaults to [Commands].
	Filter   Filter           // Search input configuration; the input is always shown.
	Grouped  bool             // Renders one command per line under group headings instead of placing descriptions on a second line.
	MaxRows  int              // Maximum number of visible commands; zero defaults to 8.
}

// CommandPalette renders a searchable dialog for finding and running commands.
func CommandPalette(props CommandPaletteProps) *element.Element {
	return choice.CommandPalette(choice.CommandPaletteProps{
		Props: widget.Props(props.Props), Open: props.Open, Filter: widget.Filter(props.Filter),
		Grouped: props.Grouped, MaxRows: props.MaxRows,
		Commands: widget.All(props.Commands, func(k Command) widget.Command {
			return widget.Command{Item: widget.ItemOf(k.Item), Keys: k.Keys, Global: k.Global, Run: k.Run}
		}),
	})
}
