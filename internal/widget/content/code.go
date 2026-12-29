package content

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// CodeBlockProps configures a [CodeBlock].
type CodeBlockProps struct {
	widget.Props
	widget.Lines
	Code     string
	Language string
	Header   element.Node
}

// CodeBlock renders syntax-highlighted source code with an optional header, gutter, and line numbers.
func CodeBlock(p CodeBlockProps) *element.Element {
	return widget.Render("CodeBlock", p.Key, renderCodeBlock, p).Memo()
}

func renderCodeBlock(c *state.Ctx, p CodeBlockProps) element.Node {
	th := widget.UseTheme(c)
	host := state.UseRef[*element.Host](c, nil)
	lines := state.UseMemo(c, func() [][]text.Span {
		code := strings.TrimSuffix(strings.TrimSuffix(p.Code, "\n"), "\r")
		return text.Highlight(code, p.Language, *th)
	}, state.On(p.Code, p.Language, *th))
	if p.Highlights != nil {
		marked := make([][]text.Span, len(lines))
		for i, line := range lines {
			marked[i] = markLine(th, line, p.Highlights(i, plain(line)))
		}
		lines = marked
	}

	header := p.Header
	if label := cmp.Or(p.Label, strings.TrimSpace(p.Language)); widget.IsNothing(header) && label != "" {
		header = widget.Text(label, style.Style{
			Ink: widget.Quiet(th), TextWrap: style.WrapTruncate, Ornament: style.On,
		})
	}
	if !widget.IsNothing(header) {
		header = widget.Host("Header", widget.Props{Style: style.Style{FlexShrink: style.Off}}, header)
	}
	body := p.whole
	if p.Gutter != nil || p.LineNumbers && breaks(p.TextWrap) {
		body = p.lineByLine
	}
	props := p.Dress(paperStyle(th, p.Surface)).As("code")
	if props.Overflow == style.OverflowScroll {
		// Forward scroll keys when focused so a scrollable code block navigates like other scroll views.
		props.Ref = state.JoinRefs[*element.Host](props.Ref, host)
		props.OnKeyDown = widget.Then(props.OnKeyDown, func(ev *event.KeyEvent) {
			widget.ScrollKey(host.Current, ev, 0)
		})
	}
	return widget.Host("CodeBlock", props, header, body(th, lines))
}

func (p *CodeBlockProps) textStyle() style.Style {
	st := style.Style{TextWrap: cmp.Or(p.TextWrap, style.WrapNone), FlexGrow: 1, MinWidth: style.Zero}
	if p.Overflow == style.OverflowScroll && !breaks(p.TextWrap) {
		st.FlexShrink, st.MinWidth = style.Off, style.Auto // Preserve natural width for horizontal scrolling.
	}
	return st
}

// held pins st to the left edge during horizontal scrolling.
func (p *CodeBlockProps) held(th *style.Theme, st style.Style) style.Style {
	if p.Overflow == style.OverflowScroll {
		st.Position, st.Left, st.ZIndex, st.BG = style.PositionSticky, style.Zero, 1, paperColor(th, &p.Style)
	}
	return st
}

// whole renders the code as a single rich-text element beside an optional line-number column.
// Keeping the entire block in one element minimizes DOM nodes and keeps selection contiguous.
func (p *CodeBlockProps) whole(th *style.Theme, lines [][]text.Span) element.Node {
	var numbers element.Node
	if p.LineNumbers {
		var sb strings.Builder
		for i := range lines {
			if i > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString(strconv.Itoa(i + 1))
		}
		numbers = widget.Host("LineNumbers", widget.Props{Style: p.held(th, rail(th))},
			widget.Text(sb.String(), style.Style{
				Ink: numberInk(th), TextAlign: style.End, TextWrap: style.WrapNone,
			}))
	}
	return widget.Host("Lines", widget.Props{Style: style.Style{FlexDirection: style.Row, FlexShrink: style.Off}},
		numbers, widget.RichText(widget.Props{Style: p.textStyle()}, joinLines(lines)...))
}

// lineByLine renders the code as a grid with one row per line so wrapped lines align with gutters and line numbers.
func (p *CodeBlockProps) lineByLine(th *style.Theme, lines [][]text.Span) element.Node {
	grid := style.Style{Display: style.DisplayGrid, FlexShrink: style.Off}
	if p.Gutter != nil {
		grid.GridTemplateColumns = append(grid.GridTemplateColumns, style.Auto)
	}
	if p.LineNumbers {
		grid.GridTemplateColumns = append(grid.GridTemplateColumns, style.Auto)
	}
	last := style.Fr(1)
	if p.Overflow == style.OverflowScroll && !breaks(p.TextWrap) {
		last = style.Auto
	}
	grid.GridTemplateColumns = append(grid.GridTemplateColumns, last)
	columns, wide := len(grid.GridTemplateColumns), digits(len(lines))

	cells := make([]element.Node, 0, columns*len(lines))
	for i, line := range lines {
		if p.Gutter != nil {
			cells = append(cells, widget.Host("Gutter", widget.Props{Style: style.Style{
				Ornament: style.On, Margin: style.Edges{Right: 1},
			}}, p.Gutter(i)))
		}
		if p.LineNumbers {
			cells = append(cells, widget.Host("LineNumber", widget.Props{Style: rail(th)},
				widget.Fixed(fmt.Sprintf("%*d", wide, i+1), numberInk(th))))
		}
		cells = append(cells, widget.RichText(widget.Props{Style: p.textStyle()}, line...))
	}
	return widget.Host("Lines", widget.Props{Style: grid}, cells...)
}
