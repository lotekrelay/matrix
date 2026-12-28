// Package span works on text in runs of one ink. Package text exports it, and cannot be imported from below, so what
// takes or returns spans here is generic over the type that text has for them.
package span

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Of is a type that is a span: text.Span.
type Of interface {
	~struct {
		Text string
		style.Ink
	}
}

// RangeOf is a type that is a part of a text by its bytes, and the ink for it: text.Range.
type RangeOf interface {
	~struct {
		Start int
		End   int
		style.Ink
	}
}

// span and part are what an Of and a RangeOf convert to, to get at the fields.
type (
	span = struct {
		Text string
		style.Ink
	}
	part = struct {
		Start int
		End   int
		style.Ink
	}
)

// joiner joins texts of the same ink in a row into spans. It copies text only if there is something to join.
type joiner[S Of] struct {
	spans []S
	last  span            // The open span, or the start of it
	sb    strings.Builder // if the rest is here.
}

func (j *joiner[S]) add(text string, ink style.Ink) {
	switch {
	case text == "":
	case j.last.Text == "":
		j.last = span{Text: text, Ink: ink}
	case j.last.Ink == ink:
		if j.sb.Len() == 0 {
			j.sb.WriteString(j.last.Text)
		}
		j.sb.WriteString(text)
	default:
		j.end()
		j.last = span{Text: text, Ink: ink}
	}
}

func (j *joiner[S]) end() []S {
	if j.sb.Len() > 0 {
		j.last.Text = j.sb.String()
		j.sb.Reset()
	}
	if j.last.Text != "" {
		j.spans = append(j.spans, S(j.last))
		j.last = span{}
	}
	return j.spans
}

// overlay returns top laid over ink, as [style.Merge] does it.
func overlay(ink, top style.Ink) style.Ink {
	if top.FG != style.NoColor {
		ink.FG = top.FG
	}
	if top.BG != style.NoColor {
		ink.BG = top.BG
	}
	if top.Attrs&style.Regular != 0 {
		ink.Attrs = 0
	}
	ink.Attrs |= top.Attrs
	if top.Underline != style.UnderlineAuto {
		ink.Underline = top.Underline
	}
	if top.UnderlineColor != style.NoColor {
		ink.UnderlineColor = top.UnderlineColor
	}
	if top.Link != "" {
		ink.Link = top.Link
	}
	return ink
}

// Mark returns s in base ink, with ranges laid over it in order. A range that ends inside of a grapheme covers all of
// it.
func Mark[S Of, R RangeOf](s string, base style.Ink, ranges []R) []S {
	if s == "" {
		return nil
	}
	// The ranges that cover anything, widened to whole clusters.
	valid := make([]part, 0, len(ranges))
	disjoint, last := true, 0
	for _, given := range ranges {
		r := part(given)
		r.Start, r.End = max(r.Start, 0), min(r.End, len(s))
		if r.Start >= r.End {
			continue
		}
		r.Start, _ = uni.ClusterAt(s, r.Start)
		_, r.End = uni.ClusterAt(s, r.End-1)
		disjoint = disjoint && r.Start >= last
		last = r.End
		valid = append(valid, r)
	}

	// Runs of one ink are gathered by their bytes, so that no text is copied.
	var spans []S
	start, end, open := 0, 0, base
	add := func(to int, ink style.Ink) {
		if to <= end {
			return
		}
		if ink != open {
			if start < end {
				spans = append(spans, S{Text: s[start:end], Ink: open})
			}
			start, open = end, ink
		}
		end = to
	}
	if disjoint {
		for _, r := range valid {
			add(r.Start, base)
			add(r.End, overlay(base, r.Ink))
		}
	} else {
		edges := make([]int, 0, 2*len(valid))
		for _, r := range valid {
			edges = append(edges, r.Start, r.End)
		}
		slices.Sort(edges)
		for _, edge := range slices.Compact(edges) {
			ink := base
			for _, r := range valid {
				if r.Start <= end && r.End >= edge {
					ink = overlay(ink, r.Ink)
				}
			}
			add(edge, ink)
		}
	}
	add(len(s), base)
	return append(spans, S{Text: s[start:end], Ink: open})
}
