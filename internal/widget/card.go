package widget

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// CardProps holds the props for component.Card.
type CardProps struct {
	Props
	Parts
	OnClose func()
}

// Card implements component.Card.
func Card(p CardProps, children ...element.Node) *element.Element {
	return Render("Card", p.Key, renderCard, p, children...)
}

func renderCard(c *state.Ctx, p CardProps) element.Node {
	th := UseTheme(c)
	if th.Render != style.PixelMode && p.isRegion() {
		// In Text Mode, an unstyled, non-clickable card renders as a bordered transparent
		// region inheriting the background behind it. Cards with an explicit material,
		// elevation, tone, background, or click handler render as filled surfaces.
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

// isRegion reports whether p specifies no explicit surface fill, tone, elevation, or click handler.
func (p *CardProps) isRegion() bool {
	return p.Material == style.MaterialAuto && p.Elevation == 0 && p.Tone <= style.Neutral &&
		p.BG == style.NoColor && p.OnClick == nil
}

// raised is the default elevation for a filled card.
const raised = 2

// Panel builds a card-style surface element (also used by dialogs) with p's header, footer, and actions around children.
func Panel(th *style.Theme, tag string, p CardProps, children ...element.Node) *element.Element {
	props, inside := PanelParts(th, p, children...)
	return Host(tag, props, inside)
}

// PanelParts splits [Panel] into the outer host props and the inner content subtree.
// Callers that only reposition the panel can update props while reusing inside without re-rendering it.
func PanelParts(th *style.Theme, p CardProps, children ...element.Node) (props Props, inside element.Node) {
	content, box := SplitContent(p.Style)
	props = p.Props
	look := CardStyle(th, &box, raised)
	if p.OnClick != nil {
		look.When, look.MouseShape = nil, style.MouseShapePointer // Allow hover and press states on clickable cards.
	}
	props.Style = Dress(look, box)
	// Omit the content wrapper when empty so parent gaps do not leave blank space.
	var body element.Node
	if !HasNothing(children) {
		grows := style.Style{FlexGrow: 1, MinHeight: style.Zero}
		body = Host("Content", Props{Style: Dress(grows, content)}, children...)
	}
	return props, OnSurface(th, &props.Style, p.header(th), body, p.footer())
}

func (p *CardProps) header(th *style.Theme) element.Node {
	head := p.Header
	if IsNothing(head) && (p.Title != "" || p.Subtitle != "") {
		var title, subtitle element.Node
		if p.Title != "" {
			ink := style.Ink{Attrs: style.Bold, FG: th.FGHighlight}
			switch {
			case p.Material == style.Solid || p.FG != style.NoColor || p.BG != style.NoColor:
				ink.FG = style.NoColor // Inherit the surface foreground color for contrast.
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

// CloseButton returns a close button derived from ID of (suffixed with "-close"
// when non-empty) that invokes onClose without propagating clicks to its parent.
// If noFocus is true, the button is not keyboard-focusable.
func CloseButton(of string, onClose func(), noFocus bool) *element.Element {
	return Render("CloseButton", "", renderCloseButton, closeButton{of, onClose, noFocus})
}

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
		Padding: style.All(0), Margin: style.Edges{Right: -1}, // Pull the right side border into the card's padding.
		When: style.When{style.Any(style.Hovered, style.FocusVisible): {Surface: style.Surface{Tone: style.Danger}}},
	}
	p.OnClick = func(ev *event.MouseEvent) {
		ev.StopPropagation()
		b.onClose()
	}
	return Button(p)
}
