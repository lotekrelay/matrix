package overlay

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// ConfirmProps are the props of a component.Confirm.
type ConfirmProps struct {
	widget.Props
	widget.Parts
	Value    state.Prop[bool]
	Yes      string
	No       string
	OnSubmit func(yes bool)
}

// Confirm is component.Confirm. In a dialog or a popover it is a part of that, unless it is given a surface of its own.
func Confirm(p ConfirmProps, children ...element.Node) *element.Element {
	return widget.Render("Confirm", p.Key, renderConfirm, p, children...)
}

func renderConfirm(c *state.Ctx, p ConfirmProps) element.Node {
	th := widget.UseTheme(c)
	value := state.UseBinding(c, p.Value)
	ref := state.UseRef[*element.Host](c, nil)
	yes, no := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	answer := value.Get()
	single := p.FlexDirection == style.Row || p.FlexDirection == style.RowReverse

	// The focus goes along with the highlight, so that there is one place to look at.
	state.UseLayoutEffect(c, func() state.Cleanup {
		if ref.Current.State().Has(style.FocusWithin) {
			if answer {
				yes.Current.Focus()
			} else {
				no.Current.Focus()
			}
		}
		return nil
	}, state.On(answer))

	choose := func(next bool) {
		if next != answer {
			value.Set(next)
		}
	}
	submit := func(next bool) {
		choose(next)
		if p.OnSubmit != nil {
			p.OnSubmit(next)
		}
	}
	words := widget.UseWords(c)
	button := func(is bool, part, label string, tone style.Tone, at *state.RefObject[*element.Host]) element.Node {
		b := widget.ButtonProps{}
		b.ID, b.Ref, b.Label, b.TabIndex = widget.SuffixID(p.ID, part), at, label, -1
		b.Padding, b.FlexShrink = style.XY(2, 0), style.Off
		b.Material = style.Tint
		if single {
			b.Height, b.Padding = 1, style.XY(1, 0)
		}
		if is == answer {
			b.Material, b.Tone = style.Solid, tone
			b.State, b.TabIndex, b.AutoFocus = style.Selected, p.TabIndex, p.AutoFocus
		}
		b.OnClick = func(*event.MouseEvent) { submit(is) }
		return widget.Button(b)
	}
	yesTone, noTone := cmp.Or(p.Tone, style.Primary), cmp.Or(p.Tone, style.Primary)
	if p.Tone == style.Danger {
		noTone = style.Primary // The tone is that of what is done, and not of leaving it.
	}
	answers := widget.Host("Answers", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, AlignItems: style.Center, FlexShrink: style.Off,
	}}, p.Actions, button(true, "yes", cmp.Or(p.Yes, words.Yes), yesTone, yes),
		button(false, "no", cmp.Or(p.No, words.No), noTone, no))

	props := p.Props
	props.Ref = state.JoinRefs(p.Ref, ref)
	props.Label = cmp.Or(p.Label, p.Title)
	props.TabIndex, props.AutoFocus = 0, false // Those are for the answers.
	props.OnKeyDown = widget.Then(p.OnKeyDown, func(ev *event.KeyEvent) {
		switch {
		case p.Disabled:
			return
		case ev.Matches("y") || ev.Matches("Y"):
			widget.Take(ev)
			if !ev.Repeat {
				submit(true)
			}
		case ev.Matches("n") || ev.Matches("N"):
			widget.Take(ev)
			if !ev.Repeat {
				submit(false)
			}
		case ev.Mod == 0 && (ev.Key == event.KeyLeft || ev.Key == event.KeyRight) || ev.Matches("h") || ev.Matches("l"):
			widget.Take(ev)
			choose(!answer)
		}
	})
	props = props.As("group")
	children := element.Children(c)
	if single {
		return p.row(th, props, answers, children)
	}
	parts := p.Parts
	parts.Actions = answers
	if state.Use(c, around).holds && p.Surface == (style.Surface{Tone: p.Tone}) && p.BG == style.NoColor {
		props.Material = style.Plain
	}
	return widget.Panel(th, "Confirm", widget.CardProps{Props: props, Parts: parts}, children...)
}

// row returns the question in a single row, with the answers right behind it.
func (p *ConfirmProps) row(
	th *style.Theme, props widget.Props, answers element.Node, children []element.Node,
) *element.Element {
	head := p.Header
	if widget.IsNothing(head) {
		var title, subtitle element.Node
		if p.Title != "" {
			title = widget.Line(p.Title, style.Ink{Attrs: style.Bold})
		}
		if p.Subtitle != "" {
			// It gets the space that is left over, up to its length, so that it gives way before the title does.
			subtitle = widget.Text(p.Subtitle, style.Style{
				Ink: widget.Quiet(th), TextWrap: style.WrapTruncate, FlexGrow: 1, FlexBasis: style.Zero,
				MinWidth: style.Zero, MaxWidth: style.Cells(text.Width(p.Subtitle)),
			})
		}
		head = element.Fragment(title, subtitle)
	}
	props = props.Dress(style.Style{FlexDirection: style.Row, AlignItems: style.Center, Gap: 2})
	return widget.Host("Confirm", props, head, element.Fragment(children...), p.Footer, answers)
}
