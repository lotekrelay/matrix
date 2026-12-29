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
	toastWidth = 42 // Columns that a toast has if nothing is said about it.
	toastLines = 4  // Lines of its text that show before it is opened.
)

// ToastCardProps are the props of a component.ToastCard.
type ToastCardProps struct {
	widget.Props
	Toast    Toast
	MaxLines int
	OnClose  func()
	OnOpen   func()
}

// ToastCard is component.ToastCard. One that is short takes a single line.
//
// The time shows on a toast that is no longer on the screen, where it is not just now.
func ToastCard(p ToastCardProps) *element.Element {
	return widget.Render("ToastCard", p.Key, renderToastCard, p)
}

// toastFit is how a toast fits into its card.
type toastFit struct {
	room   int  // Columns inside of the card.
	hidden int  // Lines of its text that do not show.
	cut    bool // Its title is cut short.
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
		own.Tone = cmp.Or(own.Tone, t.tone()) // On a panel the icon is enough to tell it.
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
		// A toast that has just come up is not to get into the way of the Tab key.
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

	// The text is in a view as high as it is to be, which gives way before anything else does.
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

// toastParts makes the parts of a card, each with the inks that its text has on it.
type toastParts struct {
	props *ToastCardProps
	th    *style.Theme
	icon  string
}

// ink returns c for text on the card, or none if the card has a color that c is not made for. Text takes the one that
// reads on it then.
func (p *toastParts) ink(c style.Color) style.Color {
	if s := &p.props.Style; s.Material == style.Solid || s.BG != style.NoColor || s.FG != style.NoColor {
		return style.NoColor
	}
	return c
}

// accent returns the color of the tone of the toast, for text on the card.
func (p *toastParts) accent() style.Color {
	surface := p.props.Surface
	surface.Tone = cmp.Or(surface.Tone, p.props.Toast.tone())
	return p.ink(widget.ToneInk(p.th, surface))
}

// quiet returns the ink of what is not the title.
func (p *toastParts) quiet() style.Ink { return style.Ink{FG: p.ink(p.th.FGSecondary)} }

// indent returns the column that the text of the toast starts in.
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

// separator is between the title and the text in a single line.
const separator = " · "

// width returns how many columns it takes to show all of the toast in a single line. If it cannot be done there are
// never enough.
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
		n += 3 // It has a gap ahead of it, and its last column is in the padding.
	}
	return n + 1 // There is a gap ahead of the space that is left over, too.
}

// line returns all of the toast in a single line.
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

// head returns the first row of the card, which has first after the icon.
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
		// While the toast is on the screen for a time only, its button would be the first thing to have the focus on a
		// page where nothing else can.
		shut = widget.CloseButton(p.props.ID, p.props.OnClose, p.props.Toast.Active)
	}
	st := style.Style{FlexDirection: style.Row, Gap: 1, AlignItems: style.Start, FlexShrink: style.Off}
	if p.props.Toast.Title == "" { // The text is in here, which gives way.
		st.MinHeight, st.FlexShrink = style.Zero, style.On
	}
	icon := widget.Fixed(p.icon, style.Ink{FG: p.accent(), Attrs: style.Bold})
	return widget.Host("Header", widget.Props{Style: st}, icon, first, count, widget.Spacer(), time, shut)
}

// detail returns the further text of an open toast, or nil.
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

// hint returns the line that says what a click on the card shows or hides, or nil.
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

// action returns the row for what can be done about the toast, or nil.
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
