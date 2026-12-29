// Package span implements styled text operations over runs of uniform [style.Ink].
// Functions are generic over [Of] and [RangeOf] because the public text package
// re-exports these operations and cannot be imported from internal packages.
package span

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Of constrains span types structurally compatible with text.Span.
type Of interface {
	~struct {
		Text string
		style.Ink
	}
}

// RangeOf constrains byte-range style overlays structurally compatible with text.Range.
type RangeOf interface {
	~struct {
		Start int
		End   int
		style.Ink
	}
}

// span and part are concrete aliases used to access fields of generic [Of] and
// [RangeOf] values.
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

// joiner coalesces adjacent text pieces that share the same [style.Ink] into
// spans, allocating a combined string only when multiple pieces merge.
type joiner[S Of] struct {
	spans []S
	last  span            // Pending span (or its initial slice when sb is active).
	sb    strings.Builder // Accumulated text when merging multiple pieces into last.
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

// overlay merges non-zero fields of top onto ink, matching [style.Merge].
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

// Mark splits s into styled spans starting from base ink and applying ranges
// in order. Range boundaries that fall inside a grapheme cluster expand to
// cover the entire cluster.
func Mark[S Of, R RangeOf](s string, base style.Ink, ranges []R) []S {
	if s == "" {
		return nil
	}
	// Collect non-empty ranges expanded to grapheme cluster boundaries.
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

	// Slice runs directly from s by byte offset to avoid copying text.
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
