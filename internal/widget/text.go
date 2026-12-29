package widget

import (
	"slices"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Text returns a text element displaying content with styles merged in order.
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

// RichText returns a text element displaying spans as a single paragraph.
// The caller must not mutate spans after the call.
func RichText(p Props, spans ...text.Span) *element.Element {
	h := newHost(dom.Text, "Text", &p)
	h.attrs.Text = clean(spans)
	return element.New(nil, h)
}

// clean strips terminal escape sequences from spans, cloning only if any span changes.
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

// Line returns a single-line text element that truncates with an ellipsis when constrained.
func Line(content string, ink style.Ink) *element.Element {
	return Text(content, style.Style{Ink: ink, TextWrap: style.WrapTruncate})
}

// Fixed returns a non-wrapping, non-shrinking text element.
func Fixed(content string, ink style.Ink) *element.Element {
	return Text(content, style.Style{Ink: ink, TextWrap: style.WrapNone, FlexShrink: style.Off})
}

// Drawing returns a host element that renders picture. Cells drawn without explicit
// colors inherit from p.Style, allowing conditional style changes without redrawing.
// Use [UseRevision] to produce picture.Revision.
func Drawing(tag string, p Props, picture dom.Picture) *element.Element {
	h := newHost(dom.Drawing, tag, &p)
	h.attrs.Drawing = &picture
	return element.New(nil, h)
}

// UseRevision returns a monotonically increasing counter that increments whenever deps change.
func UseRevision(c *state.Ctx, deps state.Deps) uint64 {
	last := state.UseMemo(c, func() *uint64 { return new(uint64) }, state.OnMount)
	return state.UseMemo(c, func() uint64 { *last++; return *last }, deps)
}
