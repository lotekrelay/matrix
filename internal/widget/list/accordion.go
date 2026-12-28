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
			Style: sectionStyle(th, p.Tone),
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
		icon := "▸"
		if open {
			icon = "▾"
		}
		mark := style.Ink{FG: widget.Accent(th, p.Tone, style.Primary)}
		if o.Disabled {
			mark = style.Ink{}
		}
		var content element.Node
		if open {
			indent := widget.Spaced(th, 1, 1, 2) + 2 // In line with the label.
			content = widget.Host("Content", widget.Props{Role: "region", Label: o.Label, Style: style.Style{
				Padding: style.Edges{
					Left: style.Cells(indent), Right: 1,
					Top: style.Cells(widget.Spaced(th, 0, 0, 1)), Bottom: style.Cells(widget.Spaced(th, 0, 1, 1)),
				},
				MinHeight: style.Zero, Overflow: style.OverflowHidden, // Where there is no room, the headings stay.
			}}, o.Content)
		}
		sections[i] = widget.Host("Section", widget.Props{Key: key, Style: style.Style{MinHeight: 1}},
			widget.Host("Heading", heading, widget.Fixed(icon, mark), itemContent(th, &o.Item, true),
				widget.ItemEnd(th, &o.Item)), content)
	}
	return widget.Host("Accordion", p.Dress(style.Style{Gap: style.Cells(widget.Spaced(th, 0, 0, 1))}), sections...)
}

// sectionStyle returns how the heading of a section looks: a band that lights up under the mouse, with a mark at its
// start while it has the focus.
func sectionStyle(th *style.Theme, tone style.Tone) style.Style {
	bar := style.Border{Frame: style.FrameBar, Color: widget.Accent(th, tone, style.Primary)}
	return style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, Height: 1, FlexShrink: style.Off,
		Padding: style.Edges{Left: style.Cells(widget.Spaced(th, 0, 0, 1)), Right: 1}, Border: noMark,
		Ink: style.Ink{BG: th.BGSecondary}, MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:      {Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}},
			style.FocusVisible: {Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}, Border: bar},
			style.Disabled: {
				Ink: style.Ink{BG: th.BGSecondary, FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed,
			},
		},
	}
}
