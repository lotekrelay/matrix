package dom

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// textState is what is known about the text of a node.
type textState struct {
	read       bool // The next two are known.
	widest     int  // Cells of the longest paragraph.
	paragraphs int

	least      int // Cells of the widest part that wrapping keeps whole, for leastWrap.
	leastWrap  style.TextWrap
	leastKnown bool

	wrapped [2]wrapping // The last results of wrapping.

	lines   []typeset.Line
	lineKey lineKey
	hasLine bool // The lines are those of lineKey.
}

// wrapping is what wrapping the text at a width comes to.
type wrapping struct {
	wrap          style.TextWrap
	width         int
	widest, lines int
}

// lineKey is what the lines of a text depend on beside the text.
type lineKey struct {
	width, rows int
	wrap        style.TextWrap
	direction   style.TextDirection
}

// readText measures the text without any wrapping.
func (n *Node) readText() *textState {
	t := &n.text
	if !t.read {
		t.read = true
		t.widest, t.paragraphs = typeset.Measure(n.attrs.Text, 0, style.WrapNone)
	}
	return t
}

// wrapsText reports whether lines in the mode wrap break rather than being cut off.
func wrapsText(wrap style.TextWrap) bool {
	return wrap != style.WrapNone && wrap != style.WrapTruncate
}

// textSize returns the cells that the text of n takes up if it has width columns.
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

// leastTextWidth returns the fewest columns that the text of n can have without breaking what wrapping keeps whole.
func (n *Node) leastTextWidth(wrap style.TextWrap) int {
	t := &n.text
	if !t.leastKnown || t.leastWrap != wrap {
		t.least, t.leastWrap, t.leastKnown = typeset.MinWidth(n.attrs.Text, wrap), wrap, true
	}
	return t.least
}

// updateText takes in the text of a later render and returns what it changes.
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

// sameLetters reports whether a and b differ at most in their ink.
func sameLetters(a, b []text.Span) bool {
	return slices.EqualFunc(a, b, func(a, b text.Span) bool { return a.Text == b.Text })
}

// isSolid reports whether spans are a single word of narrow characters. Two of the same width take up the same space
// however they are wrapped.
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

// TextAlign returns where the lines of text in n are: [style.Start], [style.Center] or [style.End].
func (n *Node) TextAlign() style.Align { return n.inherits.align }

// TextDirection returns the base direction of the text in n.
func (n *Node) TextDirection() style.TextDirection { return n.inherits.direction }

// Lines returns the lines of a text as they are laid out in the content box, one for each row from the top on, less the
// rows that it is scrolled by. If it scrolls or overflows they are all there is, and otherwise those that fit. They are
// kept until the text or the box changes. What is outside of the box is cut off, unless the text [Node.Overflows].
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
		// More or fewer rows make no difference to a text that has room in either.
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

// lineCount returns how many lines the text has at the width of the content box.
func (n *Node) lineCount() int {
	_, lines := n.textSize(n.content.W, n.shown.style.TextWrap)
	return lines
}

// placeText settles what is known about the text in the content box: how far it goes, and whether it is cut short.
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

// running returns the box around the lines of a text that goes on outside of its content box, and otherwise an empty
// one. Lines that do not fit begin at the left side, so it is only to the right and below that they go on.
func (n *Node) running() style.Rect { return style.Rect{Point: n.content.Point, Size: n.run} }

// TextOffset returns the offset in the text, by its bytes, of what the cell p of the screen shows. Beside the lines it
// is that of the closest one, at the start or the end of it. It is 0 for a node that shows no text.
func (n *Node) TextOffset(p style.Point) int {
	lines := n.Lines()
	if len(lines) == 0 {
		return 0
	}
	l := &lines[min(max(p.Y-n.content.Y+n.scroll.Y, 0), len(lines)-1)]
	return l.Offset(p.X - n.content.X + n.scroll.X - l.Indent(n.content.W, n.inherits.align))
}

// TextCell returns the cell of the screen that shows what is at offset in the text, and how many cells wide it is. That
// may be outside of the content box. It is false for a node that shows no text.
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
