package span

import (
	"strings"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Width returns the terminal cell width of s, ignoring ANSI escape sequences.
func Width(s string) int {
	if w, ok := uni.NarrowWidth(s); ok {
		return w
	}
	return uni.Width(ansi.Strip(s))
}

// ExpandTabs replaces each tab in s with spaces up to the next multiple of width cells.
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

// Parse decodes ANSI escape sequences and OSC 8 hyperlinks in s into styled spans.
func Parse[S Of](s string) []S {
	var out joiner[S]
	for run, ink := range ansi.Runs(s, style.Ink{}) {
		out.add(run, ink)
	}
	return out.end()
}

// Wrap breaks s into lines of at most width cells, preserving ANSI styling and
// links across line breaks.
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

// cutter returns a stateful slicer that extracts byte ranges [from, to) from
// spans and wraps each slice in its ANSI escape sequences. Calls must pass
// non-decreasing from offsets.
func cutter(spans []span) func(from, to int) string {
	at := 0 // Starting byte offset of spans[0].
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

// Truncate shortens s to at most width cells, appending ellipsis when text is
// removed.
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
			// Style the ellipsis with the attributes shared across the cut boundary.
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

// common returns ink with fields cleared where other leaves them unset (or has
// a different Link), and with Attrs intersected with other.Attrs.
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
