package dom

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// textState caches text measurements and wrapped lines for a text node.
type textState struct {
	read       bool // widest and paragraphs are populated.
	widest     int  // Width in cells of the longest unwrapped paragraph.
	paragraphs int

	least      int // Minimum unbreakable width in cells for leastWrap.
	leastWrap  style.TextWrap
	leastKnown bool

	wrapped [2]wrapping // Two-slot cache of wrapped measurements.

	lines   []typeset.Line
	lineKey lineKey
	hasLine bool // lines matches lineKey.
}

// wrapping caches the measured width and line count for one wrap mode and width.
type wrapping struct {
	wrap          style.TextWrap
	width         int
	widest, lines int
}

// lineKey identifies the layout inputs for cached wrapped lines.
type lineKey struct {
	width, rows int
	wrap        style.TextWrap
	direction   style.TextDirection
}

// readText populates n's unwrapped width and paragraph count if not cached.
func (n *Node) readText() *textState {
	t := &n.text
	if !t.read {
		t.read = true
		t.widest, t.paragraphs = typeset.Measure(n.attrs.Text, 0, style.WrapNone)
	}
	return t
}

// wrapsText reports whether wrap breaks lines across multiple rows instead of clipping or overflowing.
func wrapsText(wrap style.TextWrap) bool {
	return wrap != style.WrapNone && wrap != style.WrapTruncate
}

// textSize returns the width in cells and line count of n's text within width columns.
func (n *Node) textSize(width int, wrap style.TextWrap) (widest, lines int) {
	t := n.readText()
	switch {
	case wrap == style.WrapNone || t.widest <= width:
		return t.widest, t.paragraphs
	case wrap == style.WrapTruncate:
		return max(width, 0), t.paragraphs
	}
	for _, w := range t.wrapped {
		if w.width == width && w.wrap == wrap && w.lines > 0 {
			return w.widest, w.lines
		}
	}
	widest, lines = typeset.Measure(n.attrs.Text, width, wrap)
	t.wrapped[1] = t.wrapped[0]
	t.wrapped[0] = wrapping{wrap: wrap, width: width, widest: widest, lines: lines}
	return widest, lines
}

// leastTextWidth returns the minimum columns needed for n's text without breaking unbreakable units under wrap.
func (n *Node) leastTextWidth(wrap style.TextWrap) int {
	t := &n.text
	if !t.leastKnown || t.leastWrap != wrap {
		t.least, t.leastWrap, t.leastKnown = typeset.MinWidth(n.attrs.Text, wrap), wrap, true
	}
	return t.least
}

// updateText compares n's new text spans against prev, updates caches, and returns the required invalidation flags.
func (n *Node) updateText(prev []text.Span) change {
	next := n.attrs.Text
	if slices.Equal(prev, next) {
		return 0
	}
	was := n.text
	n.text = textState{}
	if sameLetters(prev, next) {
		n.text = was
		n.text.hasLine, n.text.lines = false, nil
		return changesPaint
	}
	if was.read {
		now := n.readText()
		fixed := !wrapsText(n.shown.style.TextWrap) || isSolid(prev) && isSolid(next)
		if fixed && now.widest == was.widest && now.paragraphs == was.paragraphs && !n.roomy {
			return changesPaint
		}
	}
	return changesSize | changesPaint
}

// sameLetters reports whether a and b have identical text strings, ignoring span styling.
func sameLetters(a, b []text.Span) bool {
	return slices.EqualFunc(a, b, func(a, b text.Span) bool { return a.Text == b.Text })
}

// isSolid reports whether spans form a single unbroken word of single-cell
// characters, whose wrapped dimensions depend only on total width.
func isSolid(spans []text.Span) bool {
	for i := range spans {
		s := spans[i].Text
		if width, ok := uni.NarrowWidth(s); !ok || width != len(s) {
			return false
		}
	}
	least := typeset.MinWidth(spans, style.WrapWord)
	return least > 0 && least == typeset.MaxWidth(spans)
}

// TextAlign returns the inherited text alignment for n ([style.Start], [style.Center], or [style.End]).
func (n *Node) TextAlign() style.Align { return n.inherits.align }

// TextDirection returns the inherited base text direction for n.
func (n *Node) TextDirection() style.TextDirection { return n.inherits.direction }

// Lines returns the laid-out lines of a text node starting from the top of the
// content box (offset by scroll when painted). Scrollable and overflowing nodes
// return all lines; other nodes truncate to the content box height. Results are
// cached until the text or layout parameters change, and lines outside the box
// are clipped unless [Node.Overflows] is true.
func (n *Node) Lines() []typeset.Line {
	t := &n.text
	if n.attrs.Kind != Text || !n.laid || n.content.Empty() {
		return nil
	}
	s := n.shown.style
	key := lineKey{width: n.content.W, rows: n.content.H, wrap: s.TextWrap, direction: n.inherits.direction}
	if n.shown.box.scrolls || !n.run.Empty() {
		key.rows = 0
	}
	if t.hasLine {
		// Reuse cached lines when a row-limit change still fits the full text.
		if t.lineKey == key {
			return t.lines
		}
		same := t.lineKey
		same.rows = key.rows
		if same == key && len(t.lines) == n.lineCount() && (key.rows == 0 || len(t.lines) <= key.rows) {
			t.lineKey = key
			return t.lines
		}
	}
	t.lines, _ = typeset.Wrap(n.attrs.Text, typeset.Options{
		Width: key.width, Wrap: key.wrap, Direction: key.direction, MaxLines: key.rows,
	})
	t.lineKey, t.hasLine = key, true
	return t.lines
}

// lineCount returns the number of lines at the content box width.
func (n *Node) lineCount() int {
	_, lines := n.textSize(n.content.W, n.shown.style.TextWrap)
	return lines
}

// placeText updates n's scrollable flow size, overflowing text run, and truncation flag.
func (n *Node) placeText() {
	width, lines := n.textSize(n.content.W, n.shown.style.TextWrap)
	widest := n.text.widest
	cutAcross := !wrapsText(n.shown.style.TextWrap) && widest > n.content.W
	cutDown := lines > n.content.H
	if n.shown.box.scrolls {
		n.flow = style.Size{W: max(width, n.content.W), H: max(lines, n.content.H)}
		cutAcross = cutAcross && n.shown.style.TextWrap == style.WrapTruncate
		cutDown = false
	}
	n.run = style.Size{}
	if n.slot.runs && !n.shown.box.clips && n.shown.style.TextWrap == style.WrapNone && !n.content.Empty() &&
		(cutAcross || cutDown) {
		n.run = style.Size{W: widest, H: lines}
		cutAcross, cutDown = false, false
	}
	n.truncated = widest > 0 && (cutAcross || cutDown || n.content.Empty())
}

// running returns the bounding rect of overflowing text, or an empty rect if
// text does not overflow. Overflowing lines start at the left edge of content,
// so they extend only right and down.
func (n *Node) running() style.Rect { return style.Rect{Point: n.content.Point, Size: n.run} }

// TextOffset returns the byte offset in n's text corresponding to screen cell p,
// clamping out-of-bounds points to the start or end of the nearest line.
// It returns 0 if n displays no text.
func (n *Node) TextOffset(p style.Point) int {
	lines := n.Lines()
	if len(lines) == 0 {
		return 0
	}
	l := &lines[min(max(p.Y-n.content.Y+n.scroll.Y, 0), len(lines)-1)]
	return l.Offset(p.X - n.content.X + n.scroll.X - l.Indent(n.content.W, n.inherits.align))
}

// TextCell returns the screen cell and cell width for the glyph at byte offset
// in n's text, which may fall outside the content box. It returns ok=false if n
// displays no text.
func (n *Node) TextCell(offset int) (p style.Point, width int, ok bool) {
	lines := n.Lines()
	if len(lines) == 0 {
		return style.Point{}, 0, false
	}
	at := 0
	for at+1 < len(lines) && offset >= lines[at+1].Start {
		at++
	}
	l := &lines[at]
	col, width := l.Column(offset)
	return style.Point{
		X: n.content.X - n.scroll.X + l.Indent(n.content.W, n.inherits.align) + col,
		Y: n.content.Y - n.scroll.Y + at,
	}, width, true
}
