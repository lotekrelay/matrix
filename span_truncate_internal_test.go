package matrix

import (
	"slices"
	"testing"
)

func TestTruncatedNarrowSpansMatchWrapper(t *testing.T) {
	base := NewStyle().Truncate().Bold().Link("https://example.org/base").FGColor(RGB(10, 30, 50))
	spans := []Span{
		{Text: "ab", Style: NewStyle().Underline().Link("https://example.org/a")},
		{},
		{Text: "Öµ─", Style: NewStyle().Gradient(RGB(50, 25, 0), RGB(100, 50, 25))},
		{Text: "z end", Style: NewStyle().FGColor(RGB(0, 30, 90)).WithUnderlineColor(RGB(40, 50, 60))},
	}
	payload := hostTextPayload{props: Props{Style: base}, spans: spans, text: joinSpanText(spans)}
	width, ok := payload.unwrappedSpanWidth()
	if !ok || width != 10 {
		t.Fatalf("narrow span width = %d (%t)", width, ok)
	}
	th := DefaultDarkTheme()
	for w := 1; w <= width+2; w++ {
		n := &HostNode{style: base, theme: th, spans: spans, spanWidth: width, singleLineSpans: true, contentRect: Rect{W: w, H: 1}}
		got, want := newBuffer(w, 1), newBuffer(w, 1)
		paintText(n, got, DefaultColor)
		lines := wrapStyledSpans(spans, base, w, WrapTruncate)
		if len(lines) != 1 {
			t.Fatalf("unexpected wrap at %d", w)
		}
		want.drawSpansLine(0, 0, w, lines[0].spans, nil, base.FG, NoColor)
		if n.truncated != (width > w) || !slices.Equal(got.Cells, want.Cells) || !slices.Equal(got.links, want.links) {
			t.Fatalf("width %d: got %q, want %q\n%+v\n%+v", w, got.PlainText(), want.PlainText(), got.Cells, want.Cells)
		}
	}
	for _, text := range []string{"alpha\tbeta", "line\ntwo", "東京", "e\u0301", "👩‍💻"} {
		p := hostTextPayload{props: Props{Style: base}, spans: []Span{{Text: text}}, text: text}
		if _, ok := p.unwrappedSpanWidth(); ok {
			t.Fatalf("treated %q as narrow", text)
		}
	}
}
