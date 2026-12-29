package choice

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// helpKey is the key that expands a help bar.
const helpKey = "?"

// HelpBarProps are the props of a component.HelpBar.
type HelpBarProps struct {
	widget.Props
	Commands   []widget.Command
	Separator  string
	Expandable bool
	Expanded   state.Prop[bool]
}

// HelpBar is component.HelpBar.
func HelpBar(p HelpBarProps) *element.Element {
	return widget.Render("HelpBar", p.Key, renderHelpBar, p)
}

func renderHelpBar(c *state.Ctx, p HelpBarProps) element.Node {
	th := widget.UseTheme(c)
	ref := state.UseRef[*element.Host](c, nil)
	expanded := state.UseBinding(c, p.Expanded)
	commands := p.Commands
	if commands == nil {
		commands = state.Use(c, widget.Commands)
	}
	open := expanded.Get()

	app.UseEvents(c, event.Listeners{Handlers: event.Handlers{OnKeyDown: func(ev *event.KeyEvent) {
		if !p.Expandable || p.Disabled || ev.DefaultPrevented() || !ev.Matches(helpKey) {
			return
		}
		if slices.ContainsFunc(commands, func(k widget.Command) bool { return k.Runs() && k.Matches(ev) }) {
			return // Someone else has a use for the key.
		}
		widget.Take(ev)
		if !ev.Repeat {
			expanded.Set(!open)
		}
	}}})

	props := p.Props
	props.Ref = state.JoinRefs[*element.Host](p.Ref, ref)
	// A click on a command leaves the focus where it is, as that may be what the command is about.
	props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) { ev.PreventDefault() })
	var chip element.Node
	if p.Expandable {
		chip = widget.Host("Hint", widget.Props{
			Role: "button", Label: helpKey, State: style.Expanded.If(open), Style: hintStyle(c, th),
			Listeners: event.Listeners{Handlers: event.Handlers{
				OnClick: func(*event.MouseEvent) { expanded.Set(!open) },
			}},
		}, keyCap(c, th, helpKey, 0, false))
	}
	if open {
		return widget.Host("HelpBar", props.Dress(style.Style{
			FlexShrink: style.Off, Gap: style.Cells(widget.Spaced(th, 0, 1, 1)),
		}).As("toolbar"), append(p.sections(c, th, commands), chip)...)
	}

	room := state.Use(c, state.Select(element.WatchLayout(ref), func(l element.Layout) int {
		if l.Bounds.Empty() {
			return -1
		}
		return l.Content.W
	}))
	if room < 0 {
		room = state.Use(c, app.Viewport).W
	}
	if chip != nil {
		room -= text.Width(helpKey) + capSpace + 2
	}
	hints := slices.DeleteFunc(slices.Clone(commands), func(k widget.Command) bool {
		return k.Disabled || len(k.Keys) == 0
	})
	separator := cmp.Or(p.Separator, "  ")
	n, rest := fitting(hints, room, text.Width(separator))
	row := make([]element.Node, 0, 2*n+3)
	for i := range n {
		if i > 0 {
			row = append(row, widget.Fixed(separator, style.Ink{FG: th.Border}))
		}
		row = append(row, p.hint(c, th, &hints[i], 0))
	}
	if rest != "" {
		row = append(row, widget.Fixed("  "+rest, widget.Quiet(th)))
	}
	if chip != nil {
		row = append(row, widget.Fixed("  ", style.Ink{}), chip)
	}
	return widget.Host("HelpBar", props.Dress(style.Style{
		FlexDirection: style.Row, Height: 1, FlexShrink: style.Off, Overflow: style.OverflowHidden,
	}).As("toolbar"), row...)
}

// fitting returns how many of hints fit into room cells, with gap cells between them, and what to say about the rest.
// The first one shows in any case, even if there is no room for all of it.
func fitting(hints []widget.Command, room, gap int) (n int, rest string) {
	if len(hints) == 0 {
		return 0, ""
	}
	used := 0
	for i := range hints {
		width := hintWidth(&hints[i])
		if i > 0 {
			width += gap
		}
		// What is left out takes some room as well, unless this is the last one.
		more := 0
		if left := len(hints) - i - 1; left > 0 {
			more = 2 + text.Width(restOf(left))
		}
		if used+width+more > room {
			// The last ones may fit without it.
			for j := i; j < len(hints); j++ {
				if used += hintWidth(&hints[j]); j > 0 {
					used += gap
				}
			}
			if used <= room {
				return len(hints), ""
			}
			break
		}
		used += width
		n++
	}
	if n = max(n, 1); n == len(hints) {
		return n, ""
	}
	return n, restOf(len(hints) - n)
}

func restOf(n int) string { return "+" + strconv.Itoa(n) }

func hintWidth(k *widget.Command) int {
	n := text.Width(k.Keys[0]) + capSpace
	if k.Label != "" {
		n += 1 + text.Width(k.Label)
	}
	return n
}

// capSpace is the cells that the cap of a key has around what is written on it.
const capSpace = 2

// keyCap returns a key as the cap that it has on a keyboard: what is written on it, on a patch that stands out from
// what the bar is on. It is at least cells wide before its space, and without a patch if it is off.
func keyCap(c *state.Ctx, th *style.Theme, key string, cells int, off bool) *element.Element {
	look := style.Style{
		Ink: style.Ink{FG: th.FG, BG: widget.Band(c, th)}, Padding: style.XY(capSpace/2, 0),
		TextWrap: style.WrapNone, FlexShrink: style.Off, MinWidth: style.Cells(cells + capSpace),
	}
	if off {
		look.Ink = style.Ink{}
	}
	return widget.Text(key, look)
}

func hintStyle(c *state.Ctx, th *style.Theme) style.Style {
	return style.Style{
		FlexDirection: style.Row, Gap: 1, Ink: widget.Quiet(th), MouseShape: style.MouseShapePointer,
		When: style.When{style.Hovered: {Ink: style.Ink{FG: th.FGHighlight, BG: widget.Band(c, th)}}},
	}
}

// hint returns a command with its key, which has at least the given number of cells. A click runs the command.
func (p *HelpBarProps) hint(c *state.Ctx, th *style.Theme, k *widget.Command, cells int) *element.Element {
	props := widget.Props{Label: k.Label, Tooltip: k.Description, Style: hintStyle(c, th), Disabled: k.Disabled}
	switch {
	case k.Disabled:
		props.Style = style.Style{FlexDirection: style.Row, Gap: 1, Ink: style.Ink{FG: th.FGDisabled}}
	case k.Run == nil:
		props.Style = style.Style{FlexDirection: style.Row, Gap: 1, Ink: widget.Quiet(th)}
	default:
		props.Role = "button"
		props.OnClick = func(*event.MouseEvent) { k.Run() }
	}
	var key, label element.Node
	if len(k.Keys) > 0 || cells > 0 {
		first := ""
		if len(k.Keys) > 0 {
			first = k.Keys[0]
		}
		key = keyCap(c, th, event.KeyName(first), cells, k.Disabled)
	}
	if k.Label != "" {
		label = widget.Line(k.Label, style.Ink{})
	}
	return widget.Host("Hint", props, key, label)
}

// sections returns all commands by group, in as many columns as there is room for.
func (p *HelpBarProps) sections(c *state.Ctx, th *style.Theme, commands []widget.Command) []element.Node {
	var titles []string
	groups := make(map[string][]*widget.Command)
	keys, labels := 0, 0
	for i := range commands {
		k := &commands[i]
		if groups[k.Group] == nil {
			titles = append(titles, k.Group)
		}
		groups[k.Group] = append(groups[k.Group], k)
		if labels = max(labels, text.Width(k.Label)); len(k.Keys) > 0 {
			keys = max(keys, text.Width(k.Keys[0]))
		}
	}
	column := style.MinMax(style.Cells(keys+capSpace+1+labels), style.Fr(1))
	sections := make([]element.Node, 0, len(titles)+1)
	for _, title := range titles {
		hints := make([]element.Node, len(groups[title]))
		for i, k := range groups[title] {
			hints[i] = p.hint(c, th, k, keys)
		}
		var heading element.Node
		if title != "" || len(titles) > 1 {
			heading = widget.Line(cmp.Or(title, widget.UseWords(c).General),
				style.Ink{FG: th.FGSecondary, Attrs: style.Bold})
		}
		sections = append(sections, widget.Host("Group", widget.Props{Role: "group", Label: title}, heading,
			widget.Host("Hints", widget.Props{Style: style.Style{
				Display: style.DisplayGrid, GridTemplateColumns: []style.Dimension{style.AutoFill(column)},
				ColumnGap: 3, JustifyItems: style.Start,
			}}, hints...)))
	}
	return sections
}
