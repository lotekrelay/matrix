package overlay

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	toastWidth = 42 // Default toast card width in columns.
	toastLines = 4  // Default visible body lines before expanding.
)

// ToastCardProps holds the properties for component.ToastCard.
type ToastCardProps struct {
	widget.Props
	Toast    Toast
	MaxLines int
	OnClose  func()
	OnOpen   func()
}

// ToastCard implements component.ToastCard. Short toasts collapse onto a single
// line, and inactive (historical) toasts display their timestamp.
func ToastCard(p ToastCardProps) *element.Element {
	return widget.Render("ToastCard", p.Key, renderToastCard, p)
}

// toastFit tracks layout measurements used to decide single-line and expand states.
type toastFit struct {
	room   int  // Available inner width in columns.
	hidden int  // Number of clipped body lines.
	cut    bool // Whether the title was truncated.
}

func renderToastCard(c *state.Ctx, p ToastCardProps) element.Node {
	th := widget.UseTheme(c)
	t := &p.Toast
	opened, setOpened := state.UseState(c, false)
	fits, setFits := state.UseState(c, toastFit{})
	title, view, body := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil),
		state.UseRef[*element.Host](c, nil)
	card := state.UseRef[*element.Host](c, nil)
	measure := func(element.Layout) {
		l := card.Current.Layout()
		if l.Bounds.Empty() {
			return
		}
		setFits(toastFit{
			room: l.Content.W, cut: title.Current.Layout().Truncated,
			hidden: max(body.Current.Layout().Bounds.H-view.Current.Layout().Bounds.H, 0),
		})
	}

	lines := cmp.Or(p.MaxLines, toastLines)
	all := opened || lines < 0
	parts := toastParts{props: &p, th: th, icon: t.glyph()}
	single := !opened && fits.room > 0 && parts.width() <= fits.room
	folds := !single && (opened || lines >= 0 && (fits.hidden > 0 || fits.cut || t.Detail != ""))

	own := p.Style
	if own.Material > style.Panel {
		own.Tone = cmp.Or(own.Tone, t.tone()) // Tinted/solid cards adopt the toast tone; panels rely on the icon.
	}
	look := widget.CardStyle(th, &own, 3)
	look.Shadow = style.On
	look.Padding, look.Gap = style.XY(widget.Spaced(th, 1, 2, 2), 0), style.Auto
	look.Width, look.MaxWidth, look.FlexShrink = toastWidth, style.Full, style.Off

	props := p.Props
	open := p.OnOpen
	if open == nil && folds {
		open = func() { setOpened(!opened) }
	}
	if open != nil {
		look.MouseShape = style.MouseShapePointer
		props.OnClick = widget.Then(p.OnClick, func(*event.MouseEvent) { open() })
		// Keep active popup toasts out of the Tab order.
		props.Focusable = p.Focusable || !t.Active
	}
	props.Style = widget.Dress(look, p.Style)
	props.Ref = state.JoinRefs(p.Ref, card)
	props.Label = cmp.Or(p.Label, t.Title, t.Body)
	props.State |= style.Expanded.If(opened)
	props.OnLayout = func(l element.Layout) {
		measure(l)
		if p.OnLayout != nil {
			p.OnLayout(l)
		}
	}
	role := "status"
	if t.isIssue() {
		role = "alert"
	}
	props = props.As(role)
	if single {
		return widget.Host("ToastCard", props, widget.OnSurface(th, &props.Style, parts.head(parts.line())))
	}

	// Wrap body text in a clipping viewport that shrinks first and lets measure detect hidden lines.
	ink := parts.quiet()
	if t.Title == "" {
		ink.FG = parts.ink(th.FG)
	}
	message := widget.RichText(widget.Props{
		Ref: body, OnLayout: measure, Style: style.Style{Ink: ink, FlexShrink: style.Off},
	}, text.Span{Text: t.Body})
	window := style.Style{Overflow: style.OverflowHidden, MinHeight: style.Zero, MinWidth: style.Zero}
	if !all {
		window.MaxHeight = style.Cells(lines)
	}
	var head, below element.Node
	if t.Title != "" {
		bold := style.Ink{FG: parts.ink(th.FGHighlight), Attrs: style.Bold}
		st := style.Style{Ink: bold, TextWrap: style.WrapTruncate}
		if all {
			st.TextWrap = style.WrapWord
		}
		head = widget.RichText(widget.Props{Ref: title, OnLayout: measure, Style: st}, text.Span{Text: t.Title})
		if t.Body != "" {
			window.Margin.Left = style.Cells(parts.indent())
			below = widget.Host("Message", widget.Props{Ref: view, OnLayout: measure, Style: window}, message)
		}
	} else {
		head = widget.Host("Message", widget.Props{Ref: view, OnLayout: measure, Style: window}, message)
	}
	return widget.Host("ToastCard", props, widget.OnSurface(th, &props.Style, parts.head(head), below,
		parts.detail(all), parts.hint(widget.UseWords(c), folds, opened, fits.hidden), parts.action()))
}

// toastParts builds the sub-elements of a toast card with surface-appropriate colors.
type toastParts struct {
	props *ToastCardProps
	th    *style.Theme
	icon  string
}

// ink returns c when the card uses default surface colors, or style.NoColor
// when the card has a solid material or explicit FG/BG so inherited contrast
// ink applies instead.
func (p *toastParts) ink(c style.Color) style.Color {
	if s := &p.props.Style; s.Material == style.Solid || s.BG != style.NoColor || s.FG != style.NoColor {
		return style.NoColor
	}
	return c
}

// accent returns the foreground color for the toast's tone.
func (p *toastParts) accent() style.Color {
	surface := p.props.Surface
	surface.Tone = cmp.Or(surface.Tone, p.props.Toast.tone())
	return p.ink(widget.ToneInk(p.th, surface))
}

// quiet returns the muted secondary text ink for body and metadata.
func (p *toastParts) quiet() style.Ink { return style.Ink{FG: p.ink(p.th.FGSecondary)} }

// indent returns the left text column offset aligned past the icon and gap.
func (p *toastParts) indent() int { return text.Width(p.icon) + 1 }

func (p *toastParts) count() string {
	if n := p.props.Toast.Count; n > 1 {
		return "×" + strconv.Itoa(n)
	}
	return ""
}

func (p *toastParts) time() string {
	if t := &p.props.Toast; !t.Time.IsZero() && !t.Active {
		return t.Time.Format("15:04:05")
	}
	return ""
}

// separator joins title and body on a single-line toast.
const separator = " · "

// width returns the column width required to render the toast on a single line,
// or a large sentinel value if the toast cannot fit on one line.
func (p *toastParts) width() int {
	const never = 1 << 30
	t := &p.props.Toast
	if t.Detail != "" || !widget.IsNothing(t.Action) || p.time() != "" || strings.ContainsAny(t.Title+t.Body, "\n") {
		return never
	}
	n := p.indent() + text.Width(t.Title) + text.Width(t.Body)
	if t.Title != "" && t.Body != "" {
		n += text.Width(separator)
	}
	if count := p.count(); count != "" {
		n += 1 + text.Width(count)
	}
	if p.props.OnClose != nil {
		n += 3 // Account for leading gap and close button (its trailing cell overlaps padding).
	}
	return n + 1 // Account for the gap before the flexible spacer.
}

// line renders the title and body joined on a single truncated line.
func (p *toastParts) line() element.Node {
	t := &p.props.Toast
	bold := style.Ink{FG: p.ink(p.th.FGHighlight), Attrs: style.Bold}
	var spans []text.Span
	switch {
	case t.Title == "":
		spans = []text.Span{{Text: t.Body, Ink: style.Ink{FG: p.ink(p.th.FG)}}}
	case t.Body == "":
		spans = []text.Span{{Text: t.Title, Ink: bold}}
	default:
		quiet := p.quiet()
		spans = []text.Span{{Text: t.Title, Ink: bold}, {Text: separator, Ink: quiet}, {Text: t.Body, Ink: quiet}}
	}
	return widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapTruncate}}, spans...)
}

// head renders the top row containing the icon, primary content, repeat count,
// timestamp, and close button.
func (p *toastParts) head(first element.Node) element.Node {
	var count, time, shut element.Node
	quiet := p.quiet()
	if label := p.count(); label != "" {
		count = widget.Fixed(label, quiet)
	}
	if label := p.time(); label != "" {
		time = widget.Fixed(label, quiet)
	}
	if p.props.OnClose != nil {
		// Keep close buttons on transient active toasts non-focusable so they do not
		// become the sole focus target on pages with no other focusable elements.
		shut = widget.CloseButton(p.props.ID, p.props.OnClose, p.props.Toast.Active)
	}
	st := style.Style{FlexDirection: style.Row, Gap: 1, AlignItems: style.Start, FlexShrink: style.Off}
	if p.props.Toast.Title == "" { // Header holds the body viewport, so allow shrinking.
		st.MinHeight, st.FlexShrink = style.Zero, style.On
	}
	icon := widget.Fixed(p.icon, style.Ink{FG: p.accent(), Attrs: style.Bold})
	return widget.Host("Header", widget.Props{Style: st}, icon, first, count, widget.Spacer(), time, shut)
}

// detail renders the expanded detail block when shown is true and Detail is non-empty.
func (p *toastParts) detail(shown bool) element.Node {
	t := &p.props.Toast
	if !shown || t.Detail == "" {
		return nil
	}
	return widget.Host("Detail", widget.Props{Style: style.Style{
		Ink: style.Ink{BG: p.th.BGInset, FG: p.th.FGSecondary}, Padding: style.XY(1, 0),
		Margin: style.Edges{Top: 1, Left: style.Cells(p.indent())}, Overflow: style.OverflowHidden,
	}}, widget.Text(t.Detail, style.Style{FlexShrink: style.Off}))
}

// hint renders the expand/collapse indicator when the card has hidden lines or details.
func (p *toastParts) hint(words widget.Words, folds, opened bool, hidden int) element.Node {
	if !folds {
		return nil
	}
	label := words.Details + " " + widget.IconChevronRight.Glyph()
	switch {
	case opened:
		label = words.ShowLess + " ▴"
	case hidden > 0 && p.props.Toast.Detail != "":
		label = words.MoreLines(hidden) + separator + label
	case hidden > 0:
		label = words.MoreLines(hidden) + " " + widget.IconChevronRight.Glyph()
	}
	return widget.Text(label, style.Style{
		Ink:      style.Ink{FG: p.accent()},
		TextWrap: style.WrapTruncate, FlexShrink: style.Off, Margin: style.Edges{Left: style.Cells(p.indent())},
	})
}

// action renders the custom action row, stopping click propagation so it does
// not toggle expansion.
func (p *toastParts) action() element.Node {
	if widget.IsNothing(p.props.Toast.Action) {
		return nil
	}
	props := widget.Props{Style: style.Style{
		FlexDirection: style.Row, FlexShrink: style.Off, Margin: style.Edges{Top: 1, Left: style.Cells(p.indent())},
	}}
	props.OnClick = func(ev *event.MouseEvent) { ev.StopPropagation() }
	return widget.Host("Action", props, p.props.Toast.Action)
}
