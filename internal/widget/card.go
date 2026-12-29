package widget

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// CardProps are the props of a component.Card.
type CardProps struct {
	Props
	Parts
	OnClose func()
}

// Card is component.Card.
func Card(p CardProps, children ...element.Node) *element.Element {
	return Render("Card", p.Key, renderCard, p, children...)
}

func renderCard(c *state.Ctx, p CardProps) element.Node {
	th := UseTheme(c)
	if th.Render != style.PixelMode && p.isRegion() {
		// A card that nothing else is said about is a region of the page, as on the web: it has the fill of what it is
		// on, a thin line around it, and room between that and what is in it. A card with a material, a level or a tone
		// is filled, and so is one to press, which has to show that.
		p.Material = style.Plain
		if p.Border.Frame == "" {
			p.Border.Frame = style.FrameRounded
			p.Border.Color = cmp.Or(p.Border.Color, th.Border)
		}
		if p.Padding == (style.Edges{}) {
			p.Padding = style.XY(Spaced(th, 1, 2, 3), Spaced(th, 0, 1, 1))
		}
	}
	return Panel(th, "Card", p, element.Children(c)...)
}

// isRegion reports whether nothing says what the card is made of.
func (p *CardProps) isRegion() bool {
	return p.Material == style.MaterialAuto && p.Elevation == 0 && p.Tone <= style.Neutral &&
		p.BG == style.NoColor && p.OnClick == nil
}

// raised is the level of a card that is filled, where nothing says which it has.
const raised = 2

// Panel returns the element of a card: a surface with the parts of p around children. A dialog is one as well.
func Panel(th *style.Theme, tag string, p CardProps, children ...element.Node) *element.Element {
	props, inside := PanelParts(th, p, children...)
	return Host(tag, props, inside)
}

// PanelParts returns a [Panel] in two parts: the props of its element, and all that is in it. What only moves the panel
// can go on with the same inside, which does not render again then.
func PanelParts(th *style.Theme, p CardProps, children ...element.Node) (props Props, inside element.Node) {
	content, box := SplitContent(p.Style)
	props = p.Props
	look := CardStyle(th, &box, raised)
	if p.OnClick != nil {
		look.When, look.MouseShape = nil, style.MouseShapePointer // It is something to press itself.
	}
	props.Style = Dress(look, box)
	// Without anything in it there is no content either, or the gap around it would show on both of its sides.
	var body element.Node
	if !HasNothing(children) {
		grows := style.Style{FlexGrow: 1, MinHeight: style.Zero}
		body = Host("Content", Props{Style: Dress(grows, content)}, children...)
	}
	return props, OnSurface(th, &props.Style, p.header(th), body, p.footer())
}

// header returns the row above the content of a card, or nil.
func (p *CardProps) header(th *style.Theme) element.Node {
	head := p.Header
	if IsNothing(head) && (p.Title != "" || p.Subtitle != "") {
		var title, subtitle element.Node
		if p.Title != "" {
			ink := style.Ink{Attrs: style.Bold, FG: th.FGHighlight}
			switch {
			case p.Material == style.Solid || p.FG != style.NoColor || p.BG != style.NoColor:
				ink.FG = style.NoColor // That of the surface, which reads on it.
			case p.Tone > style.Neutral:
				ink.FG = ToneInk(th, p.Surface)
			}
			title = Line(p.Title, ink)
		}
		if p.Subtitle != "" {
			ink := Quiet(th)
			if p.Material == style.Solid || p.BG != style.NoColor {
				ink = style.Ink{}
			}
			subtitle = Line(p.Subtitle, ink)
		}
		head = Host("Heading", Props{}, title, subtitle)
	}
	if IsNothing(head) && p.OnClose == nil {
		return nil
	}
	var shut element.Node
	if p.OnClose != nil {
		shut = CloseButton(p.ID, p.OnClose, false)
	}
	return Host("Header", Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, FlexShrink: style.Off,
	}}, Host("Heading", Props{Style: style.Style{FlexGrow: 1, MinWidth: style.Zero}}, head), shut)
}

// footer returns the row below the content of a card, or nil.
func (p *CardProps) footer() element.Node {
	if IsNothing(p.Footer) && IsNothing(p.Actions) {
		return nil
	}
	row := func(node element.Node) element.Node {
		return Host("Actions", Props{Style: style.Style{
			FlexDirection: style.Row, AlignItems: style.Center, Gap: 1,
		}}, node)
	}
	return Host("Footer", Props{Style: style.Style{
		FlexDirection: style.Row, AlignItems: style.Center, Gap: 1, FlexShrink: style.Off,
	}}, row(p.Footer), Spacer(), row(p.Actions))
}

// CloseButton returns the button that closes what has the ID of, or anything if that is empty. With noFocus it is for
// the mouse alone. A click on it is none on what it closes.
func CloseButton(of string, onClose func(), noFocus bool) *element.Element {
	return Render("CloseButton", "", renderCloseButton, closeButton{of, onClose, noFocus})
}

// closeButton is the props of a [CloseButton].
type closeButton struct {
	of      string
	onClose func()
	noFocus bool
}

func renderCloseButton(c *state.Ctx, b closeButton) element.Node {
	p := ButtonProps{Icon: iconClose, NoFocus: b.noFocus, Name: UseWords(c).CloseHint}
	p.ID = SuffixID(b.of, "close")
	p.Style = style.Style{
		Surface: style.Surface{Material: style.Plain}, Height: 1, AlignSelf: style.Start, FlexShrink: style.Off,
		Padding: style.All(0), Margin: style.Edges{Right: -1}, // The bars at its sides are in the padding of the card.
		When: style.When{style.Any(style.Hovered, style.FocusVisible): {Surface: style.Surface{Tone: style.Danger}}},
	}
	p.OnClick = func(ev *event.MouseEvent) {
		ev.StopPropagation()
		b.onClose()
	}
	return Button(p)
}
