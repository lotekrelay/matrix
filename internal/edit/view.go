package edit

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// view holds viewport geometry, scroll offsets, and the inputs that affect scroll tracking.
type view struct {
	size      Size
	layout    *layout
	caretAt   int
	top, left int  // First visible row and column.
	origin    int  // First visible row before the most recent edit.
	scrolled  bool // User scrolled manually, allowing the caret to move off-screen.
	resting   bool // Unfocused/idle mode; viewport stays put rather than tracking the caret.
}

func (e *Editor) reader() reader {
	return reader{content: e.content, mask: e.rules.Mask}
}

func (e *Editor) wraps() bool { return e.size.Wrap && e.size.Width > 0 && !e.single }

// height returns the visible row count, defaulting to all rows when Size.Height <= 0.
func (e *Editor) height() int {
	if e.size.Height <= 0 {
		return len(e.layout.rows)
	}
	return e.size.Height
}

// show updates the row layout and reconciles viewport scrolling when view inputs change.
func (e *Editor) show() {
	s := shape{single: e.single, mask: e.rules.Mask}
	if e.wraps() {
		s.width = max(1, e.size.Width-1)
	}
	e.layout = layoutOf(&e.content, s, e.layout)
	e.caretAt = e.caret
	if e.view != e.viewed {
		e.follow()
		e.viewed = e.view
	}
}

// follow adjusts top and left to keep the caret visible, or clamps them within bounds
// when scrolling is held by manual scroll or resting mode.
func (e *Editor) follow() {
	rows, height := e.layout.rows, e.height()
	y := e.layout.find(e.caret)
	held := e.scrolled || e.resting
	if held {
		e.top = min(max(e.top, 0), max(0, len(rows)-height))
	} else {
		// Scroll relative to pre-edit origin so auto-growing fields do not jump before resizing.
		e.top = reveal(e.origin, y, height, len(rows))
	}
	if e.wraps() || e.size.Width <= 0 {
		e.left = 0
		return
	}
	r := e.reader()
	x := r.column(rows[y], e.caret)
	widest := 0
	if !held {
		widest = x
	}
	for _, in := range rows[e.top:min(len(rows), e.top+height)] {
		widest = max(widest, r.width(in))
	}
	// Reserve one extra column for the caret positioned past the end of the widest visible row.
	if held {
		e.left = min(max(e.left, 0), max(0, widest+1-e.size.Width))
		return
	}
	if e.left > x+2 { // Center context to the left after a large backward jump.
		e.left = x - e.size.Width/2
	}
	e.left = reveal(e.left, x, e.size.Width, widest+1)
}

// reveal returns the viewport start offset closest to start (in [0, total-size]) that keeps at visible.
func reveal(start, at, size, total int) int {
	return max(0, min(total-size, max(at-size+1, min(start, at))))
}

// Rest toggles resting (unfocused) mode. While resting is true, the viewport resets to the
// start of the text and stops following the caret, though manual scrolling still works.
// Leaving resting mode brings the caret back into view.
func (e *Editor) Rest(resting bool) {
	if resting == e.resting {
		return
	}
	e.resting = resting
	if resting {
		e.top, e.left = 0, 0
	}
	e.show()
}

// Scroll shifts the viewport vertically by rows (positive scrolls down) without moving the caret,
// reporting whether the scroll offset changed. The next edit or caret move scrolls the caret back into view.
func (e *Editor) Scroll(rows int) bool {
	top := min(max(e.top+rows, 0), max(0, len(e.layout.rows)-e.height()))
	if top == e.top {
		return false
	}
	e.top, e.scrolled = top, true
	e.show()
	return true
}

// Rows returns the total number of laid-out visual rows.
func (e *Editor) Rows() int { return len(e.layout.rows) }

// Lines returns the total number of logical lines.
func (e *Editor) Lines() int { return e.layout.rows[len(e.layout.rows)-1].line + 1 }

// Top returns the 0-based index of the first visible row.
func (e *Editor) Top() int { return e.top }

// CaretCell returns the viewport-relative cell coordinates (x, y) of the caret.
// It returns ok == false if the caret is currently scrolled outside the viewport.
func (e *Editor) CaretCell() (x, y int, ok bool) {
	i := e.layout.find(e.caret)
	r := e.reader()
	x, y = r.column(e.layout.rows[i], e.caret)-e.left, i-e.top
	if e.wraps() {
		x = min(x, e.size.Width-1) // Clamp when a single wide cluster exceeds the viewport width.
	}
	ok = y >= 0 && y < e.height() && (e.size.Width <= 0 || x >= 0 && x < e.size.Width)
	return x, y, ok
}

// Look configures styles, hints, and syntax highlights for [Editor.Draw].
type Look struct {
	Text        style.Ink                                   // Base ink for text.
	Selected    style.Ink                                   // Ink overlaid on the active selection.
	Hint        style.Ink                                   // Ink for placeholder and completion text.
	Placeholder string                                      // Text displayed when the editor value is empty.
	Completion  string                                      // Ghost suffix appended after the text, typically from [Editor.Completion].
	Highlights  func(line int, content string) []text.Range // Optional per-line syntax highlight callback.
}

// Row holds the rendered spans and metadata for one visible row.
type Row struct {
	Index   int         // 0-based index among all visual rows.
	Line    int         // 0-based logical line index.
	First   bool        // Reports whether this row starts its logical line (for line-number display).
	Active  bool        // Reports whether the caret lies on this logical line.
	Visual  bool        // Reports whether Spans are already in visual bidi order and must not be reordered.
	Spans   []text.Span // Styled text spans in visual left-to-right order, clipped to the viewport width.
	content row
}

// Draw renders the currently visible rows using look.
func (e *Editor) Draw(look Look) []Row {
	all := e.layout.rows
	active := all[e.layout.find(e.caret)].line
	rows := make([]Row, 0, min(len(all)-e.top, e.height()))
	r := e.reader()
	var highlights []text.Range
	read := -1 // Logical line index cached in highlights.
	for i := e.top; i < len(all) && len(rows) < e.height(); i++ {
		in := all[i]
		out := Row{Index: i, Line: in.line, First: e.layout.first(i), Active: in.line == active, content: in}
		if e.value == "" {
			out.Spans = e.placeholder(look)
		} else {
			if look.Highlights != nil && in.line != read {
				read = in.line
				from := e.lineStart(in.start)
				highlights = shifted(look.Highlights(read, e.value[from:e.lineEnd(in.start)]), from)
			}
			out.Spans = e.drawRow(&r, in, look, highlights)
			out.Visual = r.levels != nil
		}
		rows = append(rows, out)
	}
	if n := len(rows) - 1; n >= 0 && look.Completion != "" && e.value != "" && rows[n].content.end == len(e.value) {
		e.complete(&r, &rows[n], look)
	}
	return rows
}

func (e *Editor) placeholder(look Look) []text.Span {
	s := text.ExpandTabs(oneLine(look.Placeholder), uni.TabWidth)
	if e.size.Width > 0 {
		s = text.Truncate(s, e.size.Width, "…")
	}
	if s == "" {
		return nil
	}
	return []text.Span{{Text: s, Ink: look.Hint}}
}

// complete appends the completion ghost text to last, clipped to the remaining viewport width.
func (e *Editor) complete(r *reader, last *Row, look Look) {
	used := r.width(last.content) - e.left
	hint := reader{content: newContent(look.Completion, true)}
	all := row{end: len(look.Completion), last: true}
	width := hint.width(all)
	if e.size.Width > 0 {
		width = e.size.Width - used
	}
	last.Spans = append(last.Spans, hint.draw(all, 0, width, look.Hint, nil)...)
	last.Visual = last.Visual || hint.levels != nil
}

// drawRow renders the visible portion of row with the active selection overlaid on highlights.
func (e *Editor) drawRow(r *reader, in row, look Look, highlights []text.Range) []text.Span {
	width := e.size.Width
	if width <= 0 {
		width = r.width(in)
	}
	from, to := e.selected()
	if from < to && from <= in.end && to >= in.start {
		if to > in.end && in.last && e.left == 0 && e.rules.Mask == 0 && r.width(in) == 0 {
			// Render a single highlighted space to show selection of an empty line's line break.
			return text.Mark(" ", look.Text, text.Range{End: 1, Ink: look.Selected})
		}
		highlights = append(slices.Clip(highlights), text.Range{Start: from, End: to, Ink: look.Selected})
	}
	return r.draw(in, e.left, width, look.Text, highlights)
}

// draw renders up to width columns of row starting at column left in base ink with ranges overlaid.
func (r *reader) draw(in row, left, width int, base style.Ink, ranges []text.Range) []text.Span {
	var cells []cell
	from, to := in.end, in.start
	for g := range r.cells(in, left) {
		if g.x >= left+width {
			break
		}
		visible := min(g.x+g.width, left+width) - max(g.x, left)
		if visible < 0 || visible == 0 && g.width > 0 {
			continue
		}
		if visible < g.width {
			g.text = strings.Repeat(" ", visible) // Replace clipped wide clusters with spaces.
		}
		cells = append(cells, g)
		from, to = min(from, g.start), max(to, g.end)
	}
	if len(cells) == 0 {
		return nil
	}

	// Expand styled runs into a per-byte ink lookup table for the visible byte range.
	marked := text.Mark(r.value[from:to], base, shifted(ranges, -from)...)
	inks := make([]style.Ink, 0, to-from)
	for _, m := range marked {
		for range len(m.Text) {
			inks = append(inks, m.Ink)
		}
	}
	var spans []text.Span
	var sb strings.Builder
	for i, g := range cells {
		ink := inks[g.start-from]
		sb.WriteString(g.text)
		if i+1 < len(cells) && inks[cells[i+1].start-from] == ink {
			continue
		}
		if sb.Len() > 0 {
			spans = append(spans, text.Span{Text: sb.String(), Ink: ink})
			sb.Reset()
		}
	}
	return spans
}

// shifted returns a copy of ranges with each Start and End adjusted by the given byte offset.
func shifted(ranges []text.Range, by int) []text.Range {
	out := make([]text.Range, len(ranges))
	for i, r := range ranges {
		out[i] = text.Range{Start: r.Start + by, End: r.End + by, Ink: r.Ink}
	}
	return out
}
