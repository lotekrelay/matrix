package span

import (
	"strings"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Width returns the number of cells that s takes up. Escape sequences in it take up none.
func Width(s string) int {
	if w, ok := uni.NarrowWidth(s); ok {
		return w
	}
	return uni.Width(ansi.Strip(s))
}

// ExpandTabs returns s with each tab replaced by spaces up to the next multiple of width cells.
func ExpandTabs(s string, width int) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s) + 8)
	for col := 0; ; {
		i := strings.IndexAny(s, "\t\n")
		if i < 0 {
			sb.WriteString(s)
			return sb.String()
		}
		sb.WriteString(s[:i])
		if s[i] == '\n' {
			sb.WriteByte('\n')
			col = 0
		} else {
			col += Width(s[:i])
			n := uni.TabStop(col, width)
			sb.WriteString(strings.Repeat(" ", n))
			col += n
		}
		s = s[i+1:]
	}
}

// Parse returns the text of s in the ink that its escape sequences ask for, including links.
func Parse[S Of](s string) []S {
	var out joiner[S]
	for run, ink := range ansi.Runs(s, style.Ink{}) {
		out.add(run, ink)
	}
	return out.end()
}

// Wrap returns s in lines of at most width cells, each with the escape sequences for its inks.
func Wrap(s string, width int, mode style.TextWrap) []string {
	if width <= 0 {
		return nil
	}
	shown := s
	var cut func(from, to int) string
	if ansi.HasEscape(s) {
		spans := Parse[span](s)
		shown = join(spans)
		cut = cutter(spans)
	} else {
		cut = func(from, to int) string { return s[from:to] }
	}

	lines := make([]string, 0, 1+strings.Count(shown, "\n"))
	for start := 0; ; {
		end := len(shown)
		if n := strings.IndexByte(shown[start:], '\n'); n >= 0 {
			end = start + n
		}
		switch line := shown[start:end]; {
		case mode == style.WrapNone, uni.Width(line) <= width:
			lines = append(lines, cut(start, end))
		case mode == style.WrapTruncate:
			lines = append(lines, Truncate(cut(start, end), width, "…"))
		default:
			w := uni.NewWrapper(start, width, mode == style.WrapChar)
			for rest, state := line, -1; rest != ""; {
				var cluster string
				var cells int
				at := end - len(rest)
				cluster, rest, cells, state = uni.NextCluster(rest, state)
				w.Put(at, cells, cluster)
			}
			w.Finish(end)
			for _, part := range w.Lines {
				lines = append(lines, cut(part.From, part.To))
			}
		}
		if end == len(shown) {
			return lines
		}
		start = end + 1
	}
}

func join[S Of](spans []S) string {
	if len(spans) == 1 {
		return span(spans[0]).Text
	}
	var sb strings.Builder
	for i := range spans {
		sb.WriteString(span(spans[i]).Text)
	}
	return sb.String()
}

// cutter returns a function that cuts parts out of the text of spans, by its bytes, with the escape sequences for their
// inks. Every part has to begin after the one before it.
func cutter(spans []span) func(from, to int) string {
	at := 0 // Where the first of the spans begins.
	return func(from, to int) string {
		for len(spans) > 0 && at+len(spans[0].Text) <= from {
			at += len(spans[0].Text)
			spans = spans[1:]
		}
		var buf []byte
		var ink style.Ink
		start := at
		for _, s := range spans {
			if start >= to {
				break
			}
			text := s.Text[max(from-start, 0):min(to-start, len(s.Text))]
			start += len(s.Text)
			if text != "" {
				buf = append(ansi.AppendInk(buf, ink, s.Ink), text...)
				ink = s.Ink
			}
		}
		return string(ansi.AppendInk(buf, ink, style.Ink{}))
	}
}

// Truncate returns s cut to at most width cells, ending in ellipsis if anything is missing.
func Truncate(s string, width int, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	if Width(s) <= width {
		return s
	}
	room := width - Width(ellipsis)
	if room < 0 {
		ellipsis, room = "", width
	}
	if !ansi.HasEscape(s) && !ansi.HasEscape(ellipsis) {
		head, _ := uni.Cut(s, room)
		return head + ellipsis
	}

	var buf []byte
	var ink style.Ink
	for run, next := range ansi.Runs(s, style.Ink{}) {
		head, taken := uni.Cut(run, room)
		if head != "" {
			buf = append(ansi.AppendInk(buf, ink, next), head...)
			ink, room = next, room-taken
		}
		if len(head) < len(run) {
			// The ellipsis stands for text on both sides of the cut, so it has the ink that they have in common.
			buf, ink = appendEllipsis(buf, ellipsis, ink, common(ink, next))
			break
		}
	}
	return string(ansi.AppendInk(buf, ink, style.Ink{}))
}

func appendEllipsis(buf []byte, ellipsis string, from, ink style.Ink) ([]byte, style.Ink) {
	for run, next := range ansi.Runs(ellipsis, ink) {
		buf = append(ansi.AppendInk(buf, from, next), run...)
		from = next
	}
	return buf, from
}

// common returns ink without what other has nothing of.
func common(ink, other style.Ink) style.Ink {
	if other.FG == style.NoColor {
		ink.FG = style.NoColor
	}
	if other.BG == style.NoColor {
		ink.BG = style.NoColor
	}
	if other.Underline == style.UnderlineAuto {
		ink.Underline = style.UnderlineAuto
	}
	if other.UnderlineColor == style.NoColor {
		ink.UnderlineColor = style.NoColor
	}
	if other.Link != ink.Link {
		ink.Link = ""
	}
	ink.Attrs &= other.Attrs
	return ink
}
