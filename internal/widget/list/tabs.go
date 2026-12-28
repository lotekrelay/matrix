package list

import (
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Panel is component.Panel.
type Panel struct {
	widget.Item
	Content element.Node
}

// TabsProps are the props of a component.Tabs.
type TabsProps struct {
	widget.Props
	Panels      []Panel
	Selected    state.Prop[string]
	KeepMounted bool
}

// Tabs is component.Tabs.
func Tabs(p TabsProps) *element.Element { return widget.Render("Tabs", p.Key, renderTabs, p) }

func renderTabs(c *state.Ctx, p TabsProps) element.Node {
	th := widget.UseTheme(c)
	selected := state.UseBinding(c, p.Selected)
	current := state.UseRef[*element.Host](c, nil) // The tab that is selected.
	moved := state.UseRef(c, false)                // The keys have moved to another tab, so the focus follows.

	disabled := func(i int) bool { return p.Panels[i].Disabled }
	at := slices.IndexFunc(p.Panels, func(o Panel) bool { return o.Key() == selected.Get() })
	if at < 0 || selected.Get() == "" {
		at = widget.Step(len(p.Panels), -1, 1, false, disabled)
	}
	state.UseLayoutEffect(c, func() state.Cleanup {
		if moved.Current {
			moved.Current = false
			current.Current.Focus()
		}
		return nil
	}, state.On(at))
	keys := func(ev *event.KeyEvent) {
		delta := 0
		switch ev.Key {
		case event.KeyLeft:
			delta = -1
		case event.KeyRight:
			delta = 1
		case event.KeyHome:
			delta = -len(p.Panels)
		case event.KeyEnd:
			delta = len(p.Panels)
		}
		if delta == 0 || ev.Mod != 0 {
			return
		}
		widget.Take(ev)
		if to := widget.Step(len(p.Panels), at, delta, true, disabled); to >= 0 && to != at {
			moved.Current = true
			selected.Set(p.Panels[to].Key())
		}
	}

	flat := th.Density == style.Compact
	tabs := make([]element.Node, 0, len(p.Panels))
	var panels []element.Node
	for i := range p.Panels {
		o := &p.Panels[i]
		key := o.Key()
		look := widget.ButtonStyle(th, style.Surface{Material: style.Plain, Tone: p.Tone}, true)
		look.FG = th.FGSecondary
		props := widget.Props{
			ID: widget.SuffixID(p.ID, "tab-"+key), Role: "tab", Label: o.Label, Tooltip: o.Description,
			Disabled: o.Disabled, State: style.Selected.If(i == at), Focusable: true, TabIndex: -1,
		}
		if i == at {
			look.FG = th.FGHighlight
			props.TabIndex, props.Ref = 0, current
			if !flat {
				delete(look.When, style.Selected) // The line below it shows that.
			}
		}
		props.Style = look
		props.OnClick = func(*event.MouseEvent) { selected.Set(key) }
		tabs = append(tabs, widget.Host("Tab", widget.Props{Key: key, Style: style.Style{FlexShrink: style.Off}},
			widget.Host("Tab", props, itemContent(th, &o.Item, i == at)), underline(th, p.Tone, i == at, flat)))

		if i != at && !p.KeepMounted {
			continue
		}
		panel := widget.Host("Panel", widget.Props{
			Key: key, ID: widget.SuffixID(p.ID, "panel-"+key), Role: "tabpanel", Label: o.Label,
			Style: style.Style{FlexGrow: 1, MinHeight: style.Zero},
		}, o.Content)
		if p.KeepMounted {
			panel = element.Activity(i == at, panel).Key(key)
		}
		panels = append(panels, panel)
	}
	bar := widget.Props{ID: widget.SuffixID(p.ID, "bar"), Role: "tablist", Style: style.Style{
		FlexDirection: style.Row, FlexWrap: style.On, FlexShrink: style.Off, Overflow: style.OverflowHidden,
	}}
	bar.OnKeyDown = keys
	top := widget.Host("Bar", bar, append(rules(th, len(p.Panels), flat), tabs...)...)
	return widget.Host("Tabs", p.Props, append([]element.Node{top}, panels...)...)
}

// rules returns the lines that run on below a bar of tabs where there are none. Those that do not fit in a line go to
// the next one, so there can be as many lines as tabs. The bar cuts off what is below its last one.
func rules(th *style.Theme, lines int, flat bool) []element.Node {
	if flat {
		return nil
	}
	all := make([]element.Node, lines)
	for i := range all {
		all[i] = widget.Host("Rule", widget.Props{Style: style.Style{
			Position: style.PositionAbsolute, Top: style.Cells(2*i + 1), Left: style.Zero, Right: style.Zero,
		}}, underline(th, 0, false, flat))
	}
	return all
}

// itemContent returns the icon, the label and the badge of a panel.
func itemContent(th *style.Theme, o *widget.Item, selected bool) element.Node {
	ink := style.Ink{}
	if selected {
		ink.Attrs = style.Bold
	}
	return widget.ItemHead(th, o, ink, nil)
}

// underline returns the line below a tab, which is thicker for the one that is selected. There is none if flat is true.
func underline(th *style.Theme, tone style.Tone, selected, flat bool) element.Node {
	if flat {
		return nil
	}
	line := style.Border{Frame: style.FrameSingle, Sides: style.Top, Color: th.Border}
	if selected {
		line.Frame, line.Color = style.FrameHeavy, widget.Accent(th, tone, style.Primary)
	}
	return widget.Host("Line", widget.Props{Style: style.Style{Height: 1, Border: line, Ornament: style.On}})
}
