package span

import (
	"slices"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Direction returns the direction of the first character of s that has one, or [style.DirLTR].
func Direction(s string) style.TextDirection { return directionOf(uni.BaseLevel(s)) }

func directionOf(level uint8) style.TextDirection {
	if level == uni.LevelRTL {
		return style.DirRTL
	}
	return style.DirLTR
}

// Reorder returns bidirectional text in the order that it is shown in, and the direction that it has. It orders each
// paragraph on its own. With [style.DirAuto] each has its own direction, and the first one's is returned.
func Reorder[S Of](spans []S, dir style.TextDirection) ([]S, style.TextDirection) {
	if dir != style.DirRTL && !slices.ContainsFunc(spans, func(s S) bool { return uni.HasRTL(span(s).Text) }) {
		return spans, style.DirLTR
	}
	type cluster struct {
		text  string
		first rune
		at    int // Where it begins in its paragraph,
		span  int // and the span that it begins in.
	}
	text := join(spans)
	var out joiner[S]
	var clusters []cluster
	resolved := style.DirInherit
	start := 0 // Where the open paragraph begins in text.
	show := func(end int) {
		if start == end {
			return
		}
		level := uni.LevelLTR
		if dir == style.DirRTL || dir == style.DirAuto && uni.BaseLevel(text[start:end]) == uni.LevelRTL {
			level = uni.LevelRTL
		}
		if resolved == style.DirInherit {
			resolved = directionOf(level)
		}
		levels := uni.Levels(text[start:end], level)
		order := uni.VisualOrder(len(clusters), level, func(i int) (rune, uint8) {
			return clusters[i].first, levels[clusters[i].at]
		})
		for _, i := range order {
			c := &clusters[i]
			shown := c.text
			if levels[c.at]&1 != 0 {
				shown = uni.Mirror(shown)
			}
			out.add(shown, span(spans[c.span]).Ink)
		}
		clusters = clusters[:0]
	}

	in, from := 0, 0 // The span that the next cluster begins in, and where that one begins.
	for at, state := 0, -1; at < len(text); {
		var c cluster
		c.text, _, _, state = uni.NextCluster(text[at:], state)
		c.first, _ = utf8.DecodeRuneInString(c.text)
		for ; at >= from+len(span(spans[in]).Text); in++ {
			from += len(span(spans[in]).Text)
		}
		c.at, c.span = at-start, in
		at += len(c.text)
		if !uni.IsParagraphSeparator(c.first) {
			clusters = append(clusters, c)
			continue
		}
		show(at - len(c.text))
		out.add(c.text, span(spans[in]).Ink)
		start = at
	}
	show(len(text))
	if resolved == style.DirInherit {
		resolved = style.DirLTR
		if dir == style.DirRTL {
			resolved = style.DirRTL
		}
	}
	return out.end(), resolved
}
