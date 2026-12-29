package list

import (
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// AccordionProps are the props of a component.Accordion.
type AccordionProps struct {
	widget.Props
	Panels   []Panel
	Expanded state.Prop[[]string]
	Multiple bool
}

// Accordion is component.Accordion.
func Accordion(p AccordionProps) *element.Element {
	return widget.Render("Accordion", p.Key, renderAccordion, p)
}

func renderAccordion(c *state.Ctx, p AccordionProps) element.Node {
	th := widget.UseTheme(c)
	expanded := state.UseBinding(c, p.Expanded)
	headings := state.UseMemo(c, func() *[]*state.RefObject[*element.Host] {
		return new([]*state.RefObject[*element.Host])
	}, state.OnMount)
	for len(*headings) < len(p.Panels) {
		*headings = append(*headings, new(state.RefObject[*element.Host]))
	}

	band := widget.Band(c, th)
	sections := make([]element.Node, len(p.Panels))
	shown := false
	for i := range p.Panels {
		o := &p.Panels[i]
		key := o.Key()
		open := slices.Contains(expanded.Get(), key) && (p.Multiple || !shown)
		shown = shown || open

		heading := widget.Props{
			ID: widget.SuffixID(p.ID, "section-"+key), Ref: (*headings)[i], Role: "button", Label: o.Label,
			State: style.Expanded.If(open), Disabled: o.Disabled, Focusable: true,
			Style: sectionStyle(th, band),
		}
		heading.OnClick = func(*event.MouseEvent) {
			expanded.Update(func(keys []string) []string {
				if p.Multiple {
					return toggled(keys, key)
				}
				if open {
					return nil
				}
				return []string{key}
			})
		}
		heading.OnKeyDown = func(ev *event.KeyEvent) {
			delta := 0
			if ev.Key == event.KeyUp || ev.Key == event.KeyDown || ev.Key == event.KeyHome || ev.Key == event.KeyEnd {
				delta = widget.NavKey(ev, len(p.Panels), 1, false)
			}
			to := widget.Step(len(p.Panels), i, delta, false, func(i int) bool { return p.Panels[i].Disabled })
			if delta != 0 && to != i {
				widget.Take(ev)
				(*headings)[to].Current.Focus()
			}
		}
		icon := widget.IconChevronRight.Glyph()
		if open {
			icon = widget.IconChevronDown.Glyph()
		}
		mark := widget.QuietIn(th, o.Disabled)
		var content element.Node
		if open {
			indent := widget.Spaced(th, 1, 1, 2) + 2 // In line with the label.
			content = widget.Host("Content", widget.Props{Role: "region", Label: o.Label, Style: style.Style{
				Padding: style.Edges{
					Left: style.Cells(indent), Right: 1,
					Top: style.Cells(widget.Spaced(th, 0, 1, 1)), Bottom: style.Cells(widget.Spaced(th, 0, 1, 1)),
				},
				MinHeight: style.Zero, Overflow: style.OverflowHidden, // Where there is no room, the headings stay.
			}}, o.Content)
		}
		// A thin line parts two sections, as on a page, where there is a row for it.
		section := style.Style{MinHeight: 1}
		if i < len(p.Panels)-1 && th.Density != style.Compact {
			section.Border = style.Border{Frame: style.FrameSingle, Sides: style.Bottom, Color: th.Border}
		}
		sections[i] = widget.Host("Section", widget.Props{Key: key, Style: section},
			widget.Host("Heading", heading, widget.Fixed(icon, mark), itemContent(th, &o.Item, true),
				widget.ItemEnd(th, &o.Item)), content)
	}
	return widget.Host("Accordion", p.Dress(style.Style{}), sections...)
}

// sectionStyle returns how the heading of a section looks: a line of the page that lights up under the mouse, and has
// the color of a selection while it has the focus.
func sectionStyle(th *style.Theme, band style.Color) style.Style {
	return style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, Height: 1, FlexShrink: style.Off,
		Padding: style.Edges{Left: style.Cells(widget.Spaced(th, 0, 0, 1)), Right: 1}, Border: noMark,
		MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:      {Ink: style.Ink{BG: band, FG: th.FGHighlight}},
			style.FocusVisible: {Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}},
			style.Disabled:     {Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}
}
