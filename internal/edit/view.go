package edit

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// view is the part of the text that is in view, and what that depends on.
type view struct {
	size      Size
	layout    *layout
	caretAt   int  // Where the caret is.
	top, left int  // The first row and column in view.
	origin    int  // The first row in view before the last change.
	scrolled  bool // The user has scrolled, so the caret can be out of view.
	resting   bool // Nobody is editing, so the view does not go with the caret.
}

func (e *Editor) reader() reader {
	return reader{content: e.content, mask: e.rules.Mask}
}

// wraps reports whether lines are wrapped.
func (e *Editor) wraps() bool { return e.size.Wrap && e.size.Width > 0 && !e.single }

// height returns how many rows there is room for.
func (e *Editor) height() int {
	if e.size.Height <= 0 {
		return len(e.layout.rows)
	}
	return e.size.Height
}

// show lays the text out and moves the view to the caret.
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

// follow moves the view to the caret, or keeps it within the text if the user has scrolled.
func (e *Editor) follow() {
	rows, height := e.layout.rows, e.height()
	y := e.layout.find(e.caret)
	held := e.scrolled || e.resting // The view stays where it is, within the text.
	if held {
		e.top = min(max(e.top, 0), max(0, len(rows)-height))
	} else {
		// A field that grows with its text gets the room for a new row only after that is there. So the view moves
		// from where it was before the change.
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
	// One column more is for the caret at the end.
	if held {
		e.left = min(max(e.left, 0), max(0, widest+1-e.size.Width))
		return
	}
	if e.left > x+2 { // A jump back shows some of what is before the caret.
		e.left = x - e.size.Width/2
	}
	e.left = reveal(e.left, x, e.size.Width, widest+1)
}

// reveal returns the start of a view of size out of total that has at in it, as close to start as can be.
func reveal(start, at, size, total int) int {
	return max(0, min(total-size, max(at-size+1, min(start, at))))
}

// Rest has the text show from its start while resting is true, as a field does that nobody is editing: the view does
// not go with the caret then, and a new text shows from its start as well. It can still be scrolled. When it no longer
// rests, the caret comes back into view.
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

// Scroll moves the view down by a number of rows, away from the caret if need be, and reports whether it has moved. The
// next thing that is done to the text brings the caret back into view.
func (e *Editor) Scroll(rows int) bool {
	top := min(max(e.top+rows, 0), max(0, len(e.layout.rows)-e.height()))
	if top == e.top {
		return false
	}
	e.top, e.scrolled = top, true
	e.show()
	return true
}

// Rows returns how many rows the text takes up.
func (e *Editor) Rows() int { return len(e.layout.rows) }

// Lines returns how many lines the text has, for the width of their numbers.
func (e *Editor) Lines() int { return e.layout.rows[len(e.layout.rows)-1].line + 1 }

// Top returns the first row in view.
func (e *Editor) Top() int { return e.top }

// CaretCell returns the cell of the view that the caret is in. It is false if the user has scrolled away from it.
func (e *Editor) CaretCell() (x, y int, ok bool) {
	i := e.layout.find(e.caret)
	r := e.reader()
	x, y = r.column(e.layout.rows[i], e.caret)-e.left, i-e.top
	if e.wraps() {
		x = min(x, e.size.Width-1) // A character can be wider than the row that it is alone in.
	}
	ok = y >= 0 && y < e.height() && (e.size.Width <= 0 || x >= 0 && x < e.size.Width)
	return x, y, ok
}

// Look is how a text is drawn.
type Look struct {
	Text        style.Ink                                   // Ink of the text.
	Selected    style.Ink                                   // Laid over what is selected.
	Hint        style.Ink                                   // Ink of the placeholder and the completion.
	Placeholder string                                      // Shown in place of a value that is empty.
	Completion  string                                      // Shown after the value, from Editor.Completion.
	Highlights  func(line int, content string) []text.Range // Returns the parts of a line to highlight. It can be nil.
}

// Row is a row of the view.
type Row struct {
	Index   int         // Its index among all rows, for a key.
	Line    int         // Index of the line that it shows.
	First   bool        // The line starts here, so this is the row for its number.
	Active  bool        // The caret is in the line.
	Visual  bool        // Spans has right-to-left text in the order that it is shown in, and must not be ordered again.
	Spans   []text.Span // What it shows, from left to right. Nothing in it is wider than the view.
	content row
}

// Draw returns the rows in view.
func (e *Editor) Draw(look Look) []Row {
	all := e.layout.rows
	active := all[e.layout.find(e.caret)].line
	rows := make([]Row, 0, min(len(all)-e.top, e.height()))
	r := e.reader()
	var highlights []text.Range
	read := -1 // The line that they are of.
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

// complete puts the completion after the last row of the text, as far as there is room.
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

// drawRow returns what is in view of a row, with the selection laid over the highlights.
func (e *Editor) drawRow(r *reader, in row, look Look, highlights []text.Range) []text.Span {
	width := e.size.Width
	if width <= 0 {
		width = r.width(in)
	}
	from, to := e.selected()
	if from < to && from <= in.end && to >= in.start {
		if to > in.end && in.last && e.left == 0 && e.rules.Mask == 0 && r.width(in) == 0 {
			// The line break of a line that shows nothing is selected.
			return text.Mark(" ", look.Text, text.Range{End: 1, Ink: look.Selected})
		}
		highlights = append(slices.Clip(highlights), text.Range{Start: from, End: to, Ink: look.Selected})
	}
	return r.draw(in, e.left, width, look.Text, highlights)
}

// draw returns what width columns from left on show of a row, in base ink with ranges of the value laid over it.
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
			g.text = strings.Repeat(" ", visible) // Half of a wide character cannot be shown.
		}
		cells = append(cells, g)
		from, to = min(from, g.start), max(to, g.end)
	}
	if len(cells) == 0 {
		return nil
	}

	// The ink of each byte in view, by the end of the run that it is in.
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

// shifted returns ranges with their places moved by a number of bytes.
func shifted(ranges []text.Range, by int) []text.Range {
	out := make([]text.Range, len(ranges))
	for i, r := range ranges {
		out[i] = text.Range{Start: r.Start + by, End: r.End + by, Ink: r.Ink}
	}
	return out
}
