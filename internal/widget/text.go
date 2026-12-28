package widget

import (
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Text returns an element that shows content in the given styles, laid over each other.
func Text(content string, styles ...style.Style) *element.Element {
	var p Props
	switch len(styles) {
	case 0:
	case 1:
		p.Style = styles[0]
	default:
		p.Style = style.Merge(styles...)
	}
	h := newHost(dom.Text, "Text", &p)
	if content != "" {
		h.attrs.Text = []text.Span{{Text: text.Strip(content)}}
	}
	return element.New(nil, h)
}

// RichText returns an element that shows spans as one paragraph. The spans are kept, so they must not change.
func RichText(p Props, spans ...text.Span) *element.Element {
	h := newHost(dom.Text, "Text", &p)
	h.attrs.Text = clean(spans)
	return element.New(nil, h)
}

// clean returns spans without escape sequences.
func clean(spans []text.Span) []text.Span {
	owned := false
	for i := range spans {
		stripped := text.Strip(spans[i].Text)
		if stripped == spans[i].Text {
			continue
		}
		if !owned {
			spans, owned = slices.Clone(spans), true
		}
		spans[i].Text = stripped
	}
	return spans
}

// Line returns a line of text that ends in an ellipsis where there is no room for it.
func Line(content string, ink style.Ink) *element.Element {
	return Text(content, style.Style{Ink: ink, TextWrap: style.WrapTruncate})
}

// Fixed returns a line of text that keeps its width whatever room there is.
func Fixed(content string, ink style.Ink) *element.Element {
	return Text(content, style.Style{Ink: ink, TextWrap: style.WrapNone, FlexShrink: style.Off})
}

// Drawing returns an element that shows picture. Cells that it draws without a color take that of the style, so that a
// condition in it can change them without drawing them again. The Revision of the picture is that of [UseRevision].
func Drawing(tag string, p Props, picture dom.Picture) *element.Element {
	h := newHost(dom.Drawing, tag, &p)
	h.attrs.Drawing = &picture
	return element.New(nil, h)
}

// UseRevision returns a number that is another one whenever deps have changed.
func UseRevision(c *state.Ctx, deps state.Deps) uint64 {
	last := state.UseMemo(c, func() *uint64 { return new(uint64) }, state.OnMount)
	return state.UseMemo(c, func() uint64 { *last++; return *last }, deps)
}
