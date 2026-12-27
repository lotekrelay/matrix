package matrix

import (
	"iter"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// textPos is a place in a text: before cluster col of line row, or behind its last one.
type textPos struct {
	row, col int
}

func textPosLess(a, b textPos) bool {
	return a.row < b.row || (a.row == b.row && a.col < b.col)
}

// textVersion is a text to go back to, with the caret it had.
type textVersion struct {
	val   string
	caret textPos
}

const textUndoLimit = 128

// pushVersion returns a copy of s with v on top, without the oldest version if there are too many.
func pushVersion(s []textVersion, v textVersion) []textVersion {
	return append(s[max(0, len(s)+1-textUndoLimit):len(s):len(s)], v)
}

// textLimits is what an editor may do with its text.
type textLimits struct {
	maxChars, maxLines int  // The most clusters, line breaks included, and lines; any number if <= 0.
	single             bool // The text is one line whatever is in it.
	masked             bool // The text is not shown, and counts as one word so as not to tell what is in it.
	fixed              bool // The text cannot be edited.
}

// textEdit is the text of an editor with its caret, selection and history. What it points to is
// never changed in place, so a copy of it stays as it is.
type textEdit struct {
	textLimits
	val           string
	lines         [][]string // The grapheme clusters of val.
	caret, anchor textPos    // What is between the two is selected.
	goal          OptInt     // The column that moves from row to row aim for.
	placed        bool       // The caret was placed, if only where it was.
	undo, redo    []textVersion
}

func (e *textEdit) setText(val string) {
	rows := []string{val}
	if !e.single {
		rows = strings.Split(unixBreaks(val), "\n")
	}
	e.val, e.lines = val, make([][]string, len(rows))
	for i, row := range rows {
		e.lines[i] = splitGraphemes(row)
	}
}

// place moves the caret to p, or as near as the text allows. The selection ends there if extend is
// true and is dropped otherwise.
func (e *textEdit) place(p textPos, extend bool) {
	p.row = clamp(p.row, 0, len(e.lines)-1)
	p.col = clamp(p.col, 0, len(e.lines[p.row]))
	e.caret, e.goal, e.placed = p, OptInt{}, true
	if !extend {
		e.anchor = p
	}
}

func (e *textEdit) selection() (from, to textPos) {
	if textPosLess(e.caret, e.anchor) {
		return e.caret, e.anchor
	}
	return e.anchor, e.caret
}

// offset returns the byte offset of p in the text.
func (e *textEdit) offset(p textPos) int {
	off := 0
	for _, line := range e.lines[:p.row] {
		off += graphemeByteOffset(line, len(line))
		off += lineBreak(e.val[off:])
	}
	return off + graphemeByteOffset(e.lines[p.row], p.col)
}

// pos returns the place at byte offset off. Inside a cluster that is behind the cluster, as an edit
// can merge with the clusters around it.
func (e *textEdit) pos(off int) textPos {
	for row, at := 0, 0; ; row++ {
		line := e.lines[row]
		end := at + graphemeByteOffset(line, len(line))
		next := end + lineBreak(e.val[end:])
		if off < next || row == len(e.lines)-1 {
			col := 0
			for ; col < len(line) && at < off; col++ {
				at += len(line[col])
			}
			return textPos{row, col}
		}
		at = next
	}
}

func (e *textEdit) end() textPos {
	last := len(e.lines) - 1
	return textPos{last, len(e.lines[last])}
}

// step returns the place one cluster or line break from the caret, back if dir is -1 and on if it is 1.
func (e *textEdit) step(dir int) textPos {
	p := e.caret
	switch {
	case p != e.edge(dir):
		p.col += dir
	case dir < 0 && p.row > 0:
		p = textPos{p.row - 1, len(e.lines[p.row-1])}
	case dir > 0 && p.row < len(e.lines)-1:
		p = textPos{p.row + 1, 0}
	}
	return p
}

// word returns the next word boundary from the caret in direction dir, in the next line if this one ends there.
func (e *textEdit) word(dir int) textPos {
	if e.masked {
		return e.edge(dir)
	}
	p := e.caret
	if p == e.edge(dir) {
		p = e.step(dir)
	}
	if dir < 0 {
		p.col = prevWordBoundary(e.lines[p.row], p.col)
	} else {
		p.col = nextWordBoundary(e.lines[p.row], p.col)
	}
	return p
}

// edge returns the start or the end of the caret's line.
func (e *textEdit) edge(dir int) textPos {
	if dir < 0 {
		return textPos{e.caret.row, 0}
	}
	return textPos{e.caret.row, len(e.lines[e.caret.row])}
}

// replace puts text, or as much of it as the limits allow, in place of the bytes [from, to) and the
// caret behind it. If whole is true, text that does not fit changes nothing.
func (e *textEdit) replace(from, to int, text string, whole bool) {
	if e.fixed {
		return
	}
	head, tail := e.val[:from], e.val[to:]
	if !e.single {
		head, text, tail = unixBreaks(head), unixBreaks(text), unixBreaks(tail)
	}
	ins := text
	if e.maxLines > 0 {
		rows := strings.Split(ins, "\n")
		room := max(1, e.maxLines-strings.Count(head, "\n")-strings.Count(tail, "\n"))
		ins = strings.Join(rows[:min(len(rows), room)], "\n")
	}
	if e.maxChars > 0 {
		cl := splitGraphemes(ins)
		room := e.maxChars - len(splitGraphemes(head)) - len(splitGraphemes(tail))
		ins = strings.Join(cl[:clamp(room, 0, len(cl))], "")
	}
	if whole && ins != text {
		return
	}
	if ins != e.val[from:to] {
		e.undo, e.redo = pushVersion(e.undo, textVersion{e.val, e.caret}), nil
		e.setText(head + ins + tail)
		to = len(head) + len(ins)
	}
	e.place(e.pos(to), false)
}

// insert is [textEdit.replace] for the selection.
func (e *textEdit) insert(text string, whole bool) {
	from, to := e.selection()
	e.replace(e.offset(from), e.offset(to), text, whole)
}

// erase deletes the selection, or if there is none what is between the caret and to. At the edge of
// a line that is only the line break.
func (e *textEdit) erase(to textPos) {
	if e.fixed {
		return
	}
	if e.anchor == e.caret {
		if to.row < e.caret.row {
			to = e.step(-1)
		} else if to.row > e.caret.row {
			to = e.step(1)
		}
		e.anchor = to
	}
	e.insert("", false)
}

// travel goes back to the version on top of from and leaves the text it had on to.
func (e *textEdit) travel(from, to *[]textVersion) {
	last := len(*from) - 1
	if last < 0 || e.fixed {
		return
	}
	v := (*from)[last]
	*from, *to = (*from)[:last], pushVersion(*to, textVersion{e.val, e.caret})
	e.setText(v.val)
	e.place(v.caret, false)
}

// key is the key table of all editors. It returns false for a key that means nothing to them. layout
// returns the rows the text is shown in, of which page are in view.
func (e *textEdit) key(ev KeyEvent, layout func(*textEdit) []textRow, page int) bool {
	text := ev.typed()
	switch {
	case text != "":
		e.insert(text, true)
	case ev.Matches("ctrl+z"):
		e.travel(&e.undo, &e.redo)
	case ev.Matches("ctrl+shift+z"), ev.Matches("ctrl+y"):
		e.travel(&e.redo, &e.undo)
	case ev.Matches("backspace"), ev.Matches("shift+backspace"):
		e.erase(e.step(-1))
	case ev.Matches("delete"), ev.Matches("shift+delete"), ev.Matches("ctrl+d"):
		e.erase(e.step(1))
	case ev.Matches("ctrl+w"), ev.Matches("ctrl+backspace"), ev.Matches("alt+backspace"):
		e.erase(e.word(-1))
	case ev.Matches("alt+d"), ev.Matches("ctrl+delete"):
		e.erase(e.word(1))
	case ev.Matches("ctrl+u"):
		e.erase(e.edge(-1))
	case ev.Matches("ctrl+k"):
		to := e.edge(1)
		if to == e.caret {
			to = e.step(1)
		}
		e.erase(to)
	case ev.Matches("alt+a"):
		e.place(textPos{}, false)
		e.place(e.end(), true)
	default:
		extend := ev.Mod.Has(ModShift)
		if ev.Key != KeyRune {
			ev.Mod &^= ModShift
		}
		if rows, ok := rowMotion(ev, page); ok && !e.single {
			e.climb(layout(e), rows, extend)
			return true
		}
		to, ok := e.motion(ev, extend)
		if ok {
			e.place(to, extend)
		}
		return ok
	}
	return true
}

// motion returns where a key that moves the caret within the text takes it.
func (e *textEdit) motion(ev KeyEvent, extend bool) (to textPos, ok bool) {
	from, till := e.selection()
	collapse := from != till && !extend
	switch {
	case ev.Matches("left"), ev.Matches("ctrl+b"):
		if collapse {
			return from, true
		}
		return e.step(-1), true
	case ev.Matches("right"), ev.Matches("ctrl+f"):
		if collapse {
			return till, true
		}
		return e.step(1), true
	case ev.Matches("ctrl+left"), ev.Matches("alt+b"):
		return e.word(-1), true
	case ev.Matches("ctrl+right"), ev.Matches("alt+f"):
		return e.word(1), true
	case ev.Matches("home"), ev.Matches("ctrl+a"):
		return e.edge(-1), true
	case ev.Matches("end"), ev.Matches("ctrl+e"):
		return e.edge(1), true
	case ev.Matches("ctrl+home"):
		return textPos{}, true
	case ev.Matches("ctrl+end"):
		return e.end(), true
	}
	return textPos{}, false
}

// rowMotion returns by how many rows a key moves the caret.
func rowMotion(ev KeyEvent, page int) (rows int, ok bool) {
	switch {
	case ev.Mod != ModNone:
	case ev.Key == KeyUp:
		return -1, true
	case ev.Key == KeyDown:
		return 1, true
	case ev.Key == KeyPageUp:
		return -pageStep(page), true
	case ev.Key == KeyPageDown:
		return pageStep(page), true
	}
	return 0, false
}

// climb moves the caret by delta rows, or as many as there are, and keeps to the column it had before
// the first of such moves.
func (e *textEdit) climb(rows []textRow, delta int, extend bool) {
	y := rowOf(rows, e.caret)
	goal, to := e.goal, e.caret
	if !goal.Set {
		goal = Int(rows[y].caretX(e.lines[to.row], to.col))
	}
	if next := clamp(y+delta, 0, len(rows)-1); next != y {
		t := &rows[next]
		to = textPos{t.row, t.colAt(e.lines[t.row], goal.Val)}
	}
	e.place(to, extend)
	e.goal = goal
}

// textRow is the part of a line of text that an editor shows in one row.
type textRow struct {
	row, start, end int
	last            bool      // The line ends in this row.
	bidi            []textTok // The clusters with their embedding levels, if some are right-to-left.
}

// textRows lays lines out in rows of up to width columns, or in one row each if width is 0.
func textRows(lines [][]string, width int) []textRow {
	rows := make([]textRow, 0, len(lines))
	for r, line := range lines {
		var toks []textTok
		if slices.ContainsFunc(line, containsRTL) {
			toks = make([]textTok, len(line))
			for i, g := range line {
				toks[i].text = shownCluster(g, 1)
				toks[i].r, _ = utf8.DecodeRuneInString(toks[i].text)
			}
			resolveBidi(toks, DirLTR)
		}
		for t := (textRow{row: r}); !t.last; t.start = t.end {
			t.end = len(line)
			if width > 0 {
				t.end = wrapEnd(line, t.start, width)
			}
			t.last = t.end == len(line)
			if toks != nil {
				t.bidi = toks[t.start:t.end]
				resetTrailing(t.bidi, DirLTR.level())
			}
			rows = append(rows, t)
		}
	}
	return rows
}

// wrapEnd returns where a row that begins with cluster start of line ends. If the next row would begin
// in the middle of a word, that is behind the last space after an earlier word.
func wrapEnd(line []string, start, width int) int {
	w, spaceEnd, seenWord := 0, start, false
	for i := start; i < len(line); i++ {
		cw := clusterCellWidth(line[i], w)
		space := classifyWordCluster(line[i]) == wordSpace
		if i > start && w+cw > width {
			if !space && spaceEnd > start {
				return spaceEnd
			}
			return i
		}
		w += cw
		if !space {
			seenWord = true
		} else if seenWord {
			spaceEnd = i + 1
		}
	}
	return len(line)
}

// rowOf returns the index of the row that shows the caret at p.
func rowOf(rows []textRow, p textPos) int {
	return slices.IndexFunc(rows, func(t textRow) bool { return t.row == p.row && (t.last || p.col < t.end) })
}

// textCell is a grapheme cluster as an editor shows it.
type textCell struct {
	text string
	i    int // Its index in the line.
	x, w int // Its columns in the row.
	rtl  bool
}

// edge returns the column of the cell's leading edge, or of its trailing one.
func (g *textCell) edge(trailing bool) int {
	if trailing != g.rtl {
		return g.x + g.w
	}
	return g.x
}

// cells returns the clusters of the row from left to right.
func (t *textRow) cells(line []string) iter.Seq[textCell] {
	return func(yield func(textCell) bool) {
		x := 0
		if t.bidi == nil {
			for i := t.start; i < t.end; i++ {
				w := clusterCellWidth(line[i], x)
				if !yield(textCell{text: shownCluster(line[i], w), i: i, x: x, w: w}) {
					return
				}
				x += w
			}
			return
		}
		toks, widths := slices.Clone(t.bidi), make([]int, len(t.bidi))
		for i := range toks {
			g := line[t.start+i]
			widths[i] = clusterCellWidth(g, x)
			x += widths[i]
			toks[i].text, toks[i].w = shownCluster(g, widths[i]), i // orderBidi leaves w alone.
		}
		orderBidi(toks, DirLTR)
		x = 0
		for i := range toks {
			tok := &toks[i]
			w := widths[tok.w]
			if !yield(textCell{text: tok.text, i: t.start + tok.w, x: x, w: w, rtl: tok.level&1 != 0}) {
				return
			}
			x += w
		}
	}
}

func (t *textRow) width(line []string) (w int) {
	for g := range t.cells(line) {
		w = g.x + g.w
	}
	return w
}

// caretX returns the column of a caret before cluster col: the leading edge of the cluster, or the
// trailing edge of the last one at the end of the row.
func (t *textRow) caretX(line []string, col int) (x int) {
	for g := range t.cells(line) {
		if g.i == col {
			return g.edge(false)
		}
		if g.i == col-1 {
			x = g.edge(true)
		}
	}
	return x
}

// colAt returns the caret place at the left edge of the cell in column x, or at the end of the row
// that x is beyond.
func (t *textRow) colAt(line []string, x int) int {
	col := t.start
	for g := range t.cells(line) {
		left, right := g.i, g.i+1
		if g.rtl {
			left, right = right, left
			// Where the direction changes, the place behind the cluster shows elsewhere.
			if left < t.end && t.bidi[left-t.start].level&1 == 0 {
				left = right
			}
		}
		col = left
		if x < g.x+g.w {
			break
		}
		col = right
	}
	if !t.last && col >= t.end {
		col = t.end - 1 // The place at t.end is in the next row.
	}
	return col
}

// spans returns what the width columns from left on show of the row, in the order it is drawn. ranges
// style the bytes of line.
func (t *textRow) spans(line []string, left, width int, base Style, ranges []StyleRange) []Span {
	var toks []textTok
	from, to := t.end, t.start
	for g := range t.cells(line) {
		if g.x >= left+width {
			break
		}
		n := min(g.x+g.w, left+width) - max(g.x, left)
		if n < 0 || n == 0 && g.w > 0 {
			continue
		}
		if n < g.w {
			g.text = strings.Repeat(" ", n)
		}
		toks = append(toks, textTok{text: g.text, w: g.i})
		from, to = min(from, g.i), max(to, g.i+1)
	}
	if len(toks) == 0 {
		return nil
	}
	shifted, first := make([]StyleRange, len(ranges)), graphemeByteOffset(line, from)
	for i, r := range ranges {
		shifted[i] = StyleRange{Start: r.Start - first, End: r.End - first, Style: r.Style}
	}
	styled := StyleRanges(strings.Join(line[from:to], ""), base, shifted...)
	styles := make([]*Style, to-from)
	at, sp, end := 0, 0, len(styled[0].Text)
	for i := range styles {
		for at >= end {
			sp++
			end += len(styled[sp].Text)
		}
		styles[i] = &styled[sp].Style
		at += len(line[from+i])
	}
	for i := range toks {
		toks[i].st = styles[toks[i].w-from]
	}
	return tokSpans(toks)
}

// element returns a text node that shows spans, among them those of the row, in the order they have.
func (t *textRow) element(st Style, spans []Span) *Element {
	e := RichText(Props{Style: st}, spans...)
	if p := e.props.(*hostTextPayload); t.bidi != nil {
		p.levels = make([]uint8, len(p.text))
	}
	return e
}

// editorState is what an editor keeps from one render to the next.
type editorState struct {
	live      textEdit  // What handlers read and edit.
	shown     textEdit  // What was rendered last.
	pending   *textEdit // An edit whose value has not come back from the parent.
	top, left int       // The first row and column in view.
	origin    int       // The first row in view when the text or the caret last changed.
	manual    bool      // The wheel moved the view, which need not show the caret.
}

// settle brings the state in line with val, the value to render. The parent may have taken an edit,
// not taken it yet or changed it. Any other value is new text, with the caret at its end and an
// undo that brings the old one back.
func (s *editorState) settle(val string, limits textLimits) {
	edited := s.live.val != s.shown.val
	switch {
	case val == s.live.val:
	case val == s.shown.val:
		rejected := s.live
		s.live, s.pending = s.shown, &rejected
		s.live.anchor = s.live.caret
	case s.pending != nil && val == s.pending.val:
		s.live = *s.pending
	case edited:
		s.live.setText(val)
		s.live.place(s.live.caret, false)
	default:
		s.live.undo, s.live.redo = pushVersion(s.live.undo, textVersion{s.live.val, s.live.caret}), nil
		s.live.setText(val)
		s.live.place(s.live.end(), false)
	}
	if val != s.shown.val {
		s.pending, s.origin = nil, s.top
	}
	s.live.textLimits = limits
	s.shown = s.live
}

// editorOpts configures [useEditor].
type editorOpts struct {
	id                  string
	autoFocus, disabled bool
	value               *string
	initial             string
	onChange            func(string)
	limits              textLimits
	mask                string             // What each cluster of a masked text shows as.
	wrap, numbered      bool               // Whether long lines wrap, and lines have a number.
	rowsWanted          func(rows int) int // The number of rows in view until it is measured.
}

// editor is an [Input] or a [TextArea] in one render: the text and the view of it.
type editor struct {
	editorOpts
	control
	text           textEdit
	rows           []textRow
	gutter         int // Columns taken by line numbers.
	width, height  int // Columns and rows of text in view.
	top, left      int // The first of them.
	caretX, caretY int // The caret's cell in the view.
	caretVisible   bool
	clipboard      ClipboardHandle
	ref            func(*HostNode) Cleanup
	area           Rect
	model          *editorModel
	report         func(string)
	refresh        func(func(uint64) uint64)
}

// editorModel is the state of a mounted editor. The mutex is for handles used on other goroutines.
type editorModel struct {
	mu sync.Mutex
	editorState
	dragging bool
}

func (m *editorModel) snapshot() editorState {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.editorState
}

func useEditor(c *Ctx, o editorOpts) *editor {
	ed := &editor{editorOpts: o, clipboard: UseClipboard(c)}
	ed.control = useControl(c, fieldControl, o.id, o.autoFocus, o.disabled)
	ed.ref, ed.area = UseMeasure(c)
	val, report := useControlValue(c, o.value, o.initial, o.onChange)
	_, ed.refresh = UseUpdater(c, uint64(0))
	ed.report = report
	ed.model = useOnce(c, func() *editorModel {
		m := &editorModel{}
		m.live.textLimits = o.limits
		m.live.setText(val)
		m.live.place(m.live.end(), false)
		m.shown = m.live
		return m
	})
	s := ed.model.snapshot()
	s.settle(val, o.limits)
	ed.text = s.live
	ed.rows = UseMemo(c, func() []textRow { return ed.layout(&s.live) },
		&s.live.lines[0], o.wrap, o.numbered, o.limits.masked, ed.area.W)
	ed.show(&s)
	s.top, s.left = ed.top, ed.left
	UseLayoutEffect(c, func() Cleanup {
		ed.model.mu.Lock()
		defer ed.model.mu.Unlock()
		ed.model.editorState = s
		return nil
	})
	return ed
}

// columns returns the width of the gutter beside a text of n lines, and that of the text.
func (ed *editor) columns(n int) (gutter, width int) {
	if w := len(strconv.Itoa(n)) + 2; ed.numbered && w < ed.area.W {
		gutter = w
	}
	return gutter, max(1, ed.area.W-gutter)
}

// layout returns the rows that show e. A wrapped row leaves a column free, where the caret goes
// behind the text of a full one.
func (ed *editor) layout(e *textEdit) []textRow {
	if ed.rows != nil && &e.lines[0] == &ed.text.lines[0] {
		return ed.rows
	}
	wrap := 0
	if ed.wrap && ed.area.W > 0 {
		_, width := ed.columns(len(e.lines))
		wrap = max(1, width-1)
	}
	return textRows(ed.display(e), wrap)
}

// display returns the lines of e as clusters to show.
func (ed *editor) display(e *textEdit) [][]string {
	if !ed.limits.masked {
		return e.lines
	}
	lines := make([][]string, len(e.lines))
	for i := range lines {
		lines[i] = slices.Repeat([]string{ed.mask}, len(e.lines[i]))
	}
	return lines
}

// show sets the view of the text of s. It stays where it was as long as it shows the caret and is not
// beyond the text. An editor that grows with its text gets its height after that is shown, so the view
// moves from where it was before the text changed.
func (ed *editor) show(s *editorState) {
	e, lines := &s.live, ed.display(&s.live)
	ed.rows = ed.layout(e)
	ed.text = *e
	ed.gutter, ed.width = ed.columns(len(lines))
	ed.height = ed.area.H
	if ed.height <= 0 {
		ed.height = ed.rowsWanted(len(ed.rows))
	}
	y := rowOf(ed.rows, e.caret)
	x := ed.rows[y].caretX(lines[e.caret.row], e.caret.col)
	ed.left = s.left
	widest := 0
	if s.manual {
		ed.top = clamp(s.top, 0, max(0, len(ed.rows)-ed.height))
	} else {
		ed.top = windowReveal(s.origin, y, ed.height, len(ed.rows))
		widest = x
	}
	for i := ed.top; i < min(len(ed.rows), ed.top+ed.height); i++ {
		t := &ed.rows[i]
		widest = max(widest, t.width(lines[t.row]))
	}
	switch {
	case ed.area.W <= 0:
	case s.manual:
		ed.left = clamp(ed.left, 0, max(0, widest+1-ed.width))
	default:
		if ed.left > x+2 { // A jump back shows some of what is before the caret.
			ed.left = x - ed.width/2
		}
		ed.left = windowReveal(ed.left, x, ed.width, widest+1)
	}
	ed.caretX, ed.caretY = x-ed.left, y-ed.top
	ed.caretVisible = ed.caretY >= 0 && ed.caretY < ed.height && (!s.manual || ed.caretX >= 0 && ed.caretX < ed.width)
}

// caret returns the caret as it is in view.
func (ed *editor) caret() TextCaret {
	p := ed.text.caret
	tc := TextCaret{Row: p.row, Col: p.col, ByteOffset: ed.text.offset(p)}
	if ed.caretVisible && !ed.area.Empty() {
		tc.ScreenRect = Rect{X: ed.area.X + min(ed.gutter+ed.caretX, ed.area.W-1), Y: ed.area.Y + ed.caretY, W: 1, H: 1}
	}
	return tc
}

// liveCaret returns the caret as the next render will show it.
func (ed *editor) liveCaret() TextCaret {
	s, next := ed.model.snapshot(), *ed
	next.show(&s)
	return next.caret()
}

// act runs fn on the live text, shows what it did and reports a value it changed.
func (ed *editor) act(fn func(*textEdit)) {
	if ed.disabled {
		return
	}
	m := ed.model
	m.mu.Lock()
	before := m.live.val
	m.live.placed = false
	fn(&m.live)
	after, placed := m.live.val, m.live.placed
	if placed {
		m.origin, m.manual = m.top, false
	}
	m.mu.Unlock()
	if placed {
		ed.refresh(incrementCounter)
	}
	if after != before {
		ed.report(after)
	}
}

// copySelection copies the selected text, cuts it if cut is true, and returns whether there is any. A
// masked text is not given away.
func (ed *editor) copySelection(cut bool) bool {
	e := ed.model.snapshot().live
	from, to := e.selection()
	if from == to || e.masked {
		return from != to
	}
	text := e.val[e.offset(from):e.offset(to)]
	if !e.single {
		text = unixBreaks(text)
	}
	// Text that did not reach the clipboard stays, as cutting it would lose it.
	if err := ed.clipboard.Copy(text); err == nil && cut {
		ed.act(func(e *textEdit) { e.insert("", false) })
	}
	return true
}

// keyDown returns the key handler of the editor. user goes first and can keep a key from the editor;
// then own, which returns whether it took the key, goes before the keys all editors have.
func (ed *editor) keyDown(user func(*KeyEvent), own func(*KeyEvent) bool) func(*KeyEvent) {
	return func(ev *KeyEvent) {
		if ed.disabled {
			return
		}
		if user != nil {
			user(ev)
			if ev.DefaultPrevented() || ev.PropagationStopped() {
				return
			}
		}
		taken := own(ev)
		if cut := ev.Matches("ctrl+x") || ev.Matches("shift+delete"); !taken && (cut || ev.Matches("ctrl+c")) {
			taken = ed.copySelection(cut)
		}
		if !taken {
			ed.act(func(e *textEdit) { taken = e.key(*ev, ed.layout, ed.height) })
		}
		if taken {
			ev.consume()
		}
	}
}

// paste returns the paste handler of the editor. user goes first and can keep the text from it.
func (ed *editor) paste(user func(*PasteEvent)) func(*PasteEvent) {
	return func(ev *PasteEvent) {
		if ed.disabled || ed.limits.fixed {
			return
		}
		if user != nil {
			user(ev)
			if ev.DefaultPrevented() || ev.PropagationStopped() {
				return
			}
		}
		ev.StopPropagation()
		if clean := sanitizePaste(ev.Text, ed.limits.single); clean != "" {
			ed.act(func(e *textEdit) { e.insert(clean, false) })
		}
	}
}

// at returns the place in the text that column x and row y of the view show. Both can be outside of
// it. A text that shows nothing gives no other place than the caret's.
func (ed *editor) at(x, y int) textPos {
	if ed.limits.masked && ed.mask == "" {
		return ed.text.caret
	}
	t := &ed.rows[clamp(ed.top+y, 0, len(ed.rows)-1)]
	return textPos{t.row, t.colAt(ed.display(&ed.text)[t.row], ed.left+x)}
}

// scroll moves the view by delta rows, away from the caret if need be, and reports whether it moved.
func (ed *editor) scroll(delta int) bool {
	m := ed.model
	m.mu.Lock()
	defer m.mu.Unlock()
	top := clamp(m.top+delta, 0, max(0, len(ed.rows)-ed.height))
	if top == m.top {
		return false
	}
	m.manual, m.top = true, top
	ed.refresh(incrementCounter)
	return true
}

// viewport returns the properties of the box around the rows in view: the caret, and what the pointer
// does there.
func (ed *editor) viewport(th *Theme, st Style) Props {
	props := Props{Ref: ed.ref, Style: st}
	if ed.caretVisible && ed.ring {
		props.Cursor = Cursor{
			Active: true,
			X:      min(ed.gutter+ed.caretX, max(0, ed.area.W-1)),
			Y:      ed.caretY,
			Shape:  CursorBar,
			Blink:  true,
			Color:  th.Primary,
		}
	}
	props.OnMouseDown = func(ev *MouseEvent) {
		if ev.Button != MouseLeft || ed.disabled {
			return
		}
		ev.StopPropagation()
		ed.focus.Focus()
		ed.model.dragging = true
		ed.act(func(e *textEdit) {
			e.place(ed.at(max(0, ev.LocalX-ed.gutter), ev.LocalY), ev.Mod.Has(ModShift))
		})
	}
	props.OnMouseMove = func(ev *MouseEvent) {
		if ev.Action != MouseDrag || !ed.model.dragging {
			return
		}
		ev.StopPropagation()
		ed.act(func(e *textEdit) { e.place(ed.at(ev.LocalX-ed.gutter, ev.LocalY), true) })
	}
	props.OnMouseUp = func(ev *MouseEvent) {
		if ev.releasesLeft() {
			ed.model.dragging = false
		}
	}
	return props
}

// rowSpans returns what is in view of row t in base, with ranges of its line and the selection in their styles.
func (ed *editor) rowSpans(t *textRow, base, selected Style, ranges []StyleRange) []Span {
	line := ed.display(&ed.text)[t.row]
	from, to := ed.text.selection()
	if t.row >= from.row && t.row <= to.row {
		if t.row < to.row && t.width(line) == 0 {
			return []Span{S(" ", selected)} // The selected line break of a line that shows nothing.
		}
		lo, hi := 0, len(line)
		if t.row == from.row {
			lo = from.col
		}
		if t.row == to.row {
			hi = to.col
		}
		ranges = append(ranges[:len(ranges):len(ranges)],
			StyleRange{Start: graphemeByteOffset(line, lo), End: graphemeByteOffset(line, hi), Style: selected})
	}
	return t.spans(line, ed.left, ed.width, base, ranges)
}

func splitGraphemes(s string) []string {
	if s == "" {
		return nil
	}
	if w, ok := narrowWidth(s); ok && w == len(s) {
		out := make([]string, w)
		for i := range out {
			out[i] = s[i : i+1]
		}
		return out
	}
	out := make([]string, 0, min(len(s), 4096))
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		out = append(out, g.Str())
	}
	return out
}

// graphemeByteOffset returns the UTF-8 byte offset of the nth grapheme cluster in clusters.
func graphemeByteOffset(clusters []string, n int) int {
	off := 0
	for _, g := range clusters[:n] {
		off += len(g)
	}
	return off
}

// clusterCellWidth returns the columns that [shownCluster] takes for a cluster in column col. That is
// none for one without a width, such as a zero-width space.
func clusterCellWidth(cluster string, col int) int {
	if cluster == "\t" {
		return textTabWidth - col%textTabWidth
	}
	if r, _ := utf8.DecodeRuneInString(cluster); unicode.IsControl(r) {
		return 1
	}
	return StringWidth(cluster)
}

// shownCluster returns what an editor shows for cluster in w columns: blanks for white space and a
// stand-in for other control characters.
func shownCluster(cluster string, w int) string {
	switch r, _ := utf8.DecodeRuneInString(cluster); {
	case r == '\t' || r == '\r' || r == '\n':
		return strings.Repeat(" ", w)
	case unicode.IsControl(r):
		return string(utf8.RuneError)
	}
	return cluster
}

// lineBreak returns the length of the line break that s begins with, or 0 if s is empty.
func lineBreak(s string) int {
	if strings.HasPrefix(s, "\r\n") {
		return 2
	}
	return min(len(s), 1)
}

// unixBreaks turns all line breaks in s into \n.
func unixBreaks(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}

// sanitizePaste turns tabs into spaces and drops other controls. If single is true it makes the text one
// line: line breaks at its start and end go, and each of the others becomes a space.
func sanitizePaste(s string, single bool) string {
	s = unixBreaks(s)
	if single {
		s = strings.Trim(s, "\n")
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' && !single:
			return r
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}
