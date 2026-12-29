package list

import (
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Panel defines a labeled content section, matching component.Panel.
type Panel struct {
	widget.Item
	Content element.Node
}

// TabsProps holds the properties for component.Tabs.
type TabsProps struct {
	widget.Props
	Panels      []Panel
	Selected    state.Prop[string]
	KeepMounted bool
}

// Tabs implements component.Tabs.
func Tabs(p TabsProps) *element.Element { return widget.Render("Tabs", p.Key, renderTabs, p) }

func renderTabs(c *state.Ctx, p TabsProps) element.Node {
	th := widget.UseTheme(c)
	selected := state.UseBinding(c, p.Selected)
	current := state.UseRef[*element.Host](c, nil) // Currently selected tab element.
	moved := state.UseRef(c, false)                // Set on keyboard navigation so focus moves to the new tab.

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

	accent := widget.Accent(th, p.Tone, style.Primary)
	ruled := th.Density != style.Compact
	tabs := make([]element.Node, 0, 2*len(p.Panels)+1)
	var panels []element.Node
	for i := range p.Panels {
		o := &p.Panels[i]
		key := o.Key()
		props := widget.Props{
			Key: key, ID: widget.SuffixID(p.ID, "tab-"+key), Role: "tab", Label: o.Label, Tooltip: o.Description,
			Disabled: o.Disabled, State: style.Selected.If(i == at), Focusable: true, TabIndex: -1,
			Style: tabStyle(th, accent, ruled, i == at),
		}
		if i == at {
			props.TabIndex, props.Ref = 0, current
		}
		props.OnClick = func(*event.MouseEvent) { selected.Set(key) }
		if ruled && i > 0 {
			tabs = append(tabs, widget.Host("Rule", widget.Props{Style: ruleStyle(th, tabGap, 0)}))
		}
		tabs = append(tabs, widget.Host("Tab", props, itemContent(th, &o.Item, i == at)))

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
	if ruled {
		tabs = append(tabs, widget.Host("Rule", widget.Props{Style: ruleStyle(th, 0, 1)})) // Fill remaining width with the bottom rule.
	}
	bar := widget.Props{ID: widget.SuffixID(p.ID, "bar"), Role: "tablist", Style: stripStyle(th)}
	bar.OnKeyDown = keys
	if p.Role == "" {
		bar.Label, p.Label = p.Label, "" // Assign the accessible label to the tablist bar.
	}
	top := widget.Host("Bar", bar, tabs...)
	// Apply the default bar-to-panel gap on the root so callers can override it via Style.Gap.
	return widget.Host("Tabs", p.Props.Dress(style.Style{Gap: widget.Gap(th)}), append([]element.Node{top}, panels...)...)
}

// tabGap is the horizontal spacing in cells between ruled tabs.
const tabGap = 3

// underline is a bottom border frame drawn along the top edge of the row directly below tab labels.
const underline style.Frame = "     ▔▔▔"

// stripStyle returns the container style for the tab bar.
func stripStyle(th *style.Theme) style.Style {
	strip := style.Style{
		FlexDirection: style.Row, FlexWrap: style.On, FlexShrink: style.Off, Overflow: style.OverflowHidden,
	}
	if th.Density == style.Compact {
		strip.ColumnGap = 2
	}
	return strip
}

// ruleStyle returns a bottom-rule segment of fixed width cells or flex-grow weight grow.
func ruleStyle(th *style.Theme, cells int, grow float64) style.Style {
	return style.Style{
		Width: style.Cells(cells), Height: 2, FlexGrow: grow, FlexShrink: style.Off, Ornament: style.On,
		Border: style.Border{Frame: underline, Sides: style.Bottom, Color: th.Border},
	}
}

// tabStyle returns the style for a tab button. Active tabs use accent color,
// highlighting either the bottom rule (when ruled) or a text underline (in compact density).
func tabStyle(th *style.Theme, accent style.Color, ruled, shown bool) style.Style {
	look := style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, FlexShrink: style.Off, Height: 1,
		MouseShape: style.MouseShapePointer, Ink: style.Ink{FG: th.FGSecondary},
		When: style.When{
			style.Hovered:      {Ink: style.Ink{FG: th.FGHighlight}},
			style.FocusVisible: {Ink: style.Ink{FG: th.FGHighlight, BG: th.Selection}},
			style.Disabled:     {Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}
	if shown {
		look.FG = accent
		look.When[style.Hovered] = style.Style{}
		look.When[style.FocusVisible] = style.Style{Ink: style.Ink{BG: th.Selection}}
	}
	switch {
	case ruled:
		look.Height, look.Border = 2, style.Border{Frame: underline, Sides: style.Bottom, Color: th.Border}
		if shown {
			look.Border.Color = accent
		}
	case shown:
		look.Underline = style.UnderlineSingle
	}
	return look
}

// itemContent renders a panel's icon, label, and badge, bolding the active item.
func itemContent(th *style.Theme, o *widget.Item, selected bool) element.Node {
	ink := style.Ink{}
	if selected {
		ink.Attrs = style.Bold
	}
	return widget.ItemHead(th, o, ink, nil)
}
