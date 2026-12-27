package matrix

import (
	"context"
	"maps"
	"slices"
	"sort"
	"strings"
	"unsafe"

	"github.com/rivo/uniseg"
)

// lineSpan is the lines from lo up to hi.
type lineSpan struct{ lo, hi int }

func spanLines(spans []lineSpan) (n int) {
	for _, sp := range spans {
		n += sp.hi - sp.lo
	}
	return n
}

func touchesLines(spans []lineSpan, lo, hi int) bool {
	return slices.ContainsFunc(spans, func(sp lineSpan) bool { return sp.lo < hi && lo < sp.hi })
}

// streamLog is an own copy of the lines of a [Stream], so that a change to them shows even if they are
// changed in place. It is immutable. A log that continues another one shares what it can with it.
type streamLog struct {
	lines []string
	first int // How many lines were dropped ahead of lines, so that lines[i] is number first+i.
	rev   int // Counts the changes.
}

// follow returns the log with lines as its next content, and which of them are in the place of another line.
// Lines that were dropped from the front are recognized by the run of lines that remains.
func (l *streamLog) follow(lines []string) (*streamLog, []lineSpan) {
	trim, changed := 0, changedLines(l.lines, lines)
	if len(changed) > 0 && changed[0].lo < len(l.lines)-1 {
		if at := longestRun(l.lines, lines); at > 0 {
			moved := changedLines(l.lines[at:], lines)
			shared := min(len(l.lines)-at, len(lines))
			same := shared - spanLines(moved)
			if 2*same >= shared && same > min(len(l.lines), len(lines))-spanLines(changed) {
				trim, changed = at, moved
			}
		}
	}
	own := l.lines[trim:]
	keep := min(len(own), len(lines))
	if len(changed) > 0 {
		keep = changed[0].lo
	} else if trim == 0 && len(lines) == len(own) {
		return l, nil
	}
	if keep < len(own) {
		own = own[:keep:keep] // An older log still has what is behind.
	}
	return &streamLog{append(own, lines[keep:]...), l.first + trim, l.rev + 1}, changed
}

// changedLines returns where lines differ from old, as far as there are both.
func changedLines(old, lines []string) (spans []lineSpan) {
	n := min(len(old), len(lines))
	if n == 0 || &old[0] == &lines[0] {
		return nil
	}
	diffPlainSlice(old[:n], lines[:n], unsafe.Sizeof(""), func(i int) {
		switch last := len(spans) - 1; {
		case old[i] == lines[i]:
		case last >= 0 && spans[last].hi == i:
			spans[last].hi++
		default:
			spans = append(spans, lineSpan{i, i + 1})
		}
	})
	return spans
}

// longestRun returns where in old the longest run of lines is that lines begins with.
func longestRun(old, lines []string) (at int) {
	if len(lines) == 0 {
		return 0
	}
	if at = slices.Index(old, lines[0]); at > 0 && len(changedLines(old[at:], lines)) == 0 {
		return at
	}
	at = 0
	// back[n-1] is how many of the first n lines are also the last ones of these, all n aside.
	back := make([]int, len(lines))
	extend := func(n int, line string) int {
		for n > 0 && (n == len(lines) || lines[n] != line) {
			n = back[n-1]
		}
		if lines[n] == line {
			n++
		}
		return n
	}
	for i := 1; i < len(lines); i++ {
		back[i] = extend(back[i-1], lines[i])
	}
	run, longest := 0, 0
	for i, line := range old {
		if run = extend(run, line); run > longest {
			at, longest = i+1-run, run
		}
	}
	return at
}

// wrapDelta stores extra wrapped rows above 1 row per logical line in a
// path-copied binary tree so unmeasured lines cost zero nodes and appends or
// transitions never mutate a committed index.
type wrapDelta struct {
	left, right *wrapDelta
	extra       int
}

func (d *wrapDelta) total() int {
	if d == nil {
		return 0
	}
	return d.extra
}

func joinDelta(l, r *wrapDelta) *wrapDelta {
	if l == nil && r == nil {
		return nil
	}
	return &wrapDelta{l, r, l.total() + r.total()}
}

func (d *wrapDelta) set(size, line, extra int) *wrapDelta {
	if d == nil && extra == 0 {
		return nil
	}
	if size == 1 {
		if d.total() == extra {
			return d
		}
		if extra == 0 {
			return nil
		}
		return &wrapDelta{extra: extra}
	}
	var l, r *wrapDelta
	if d != nil {
		l, r = d.left, d.right
	}
	if line < size/2 {
		l = l.set(size/2, line, extra)
	} else {
		r = r.set(size/2, line-size/2, extra)
	}
	if d != nil && l == d.left && r == d.right {
		return d
	}
	return joinDelta(l, r)
}

// clear forgets the extra rows of the lines from lo up to hi.
func (d *wrapDelta) clear(size, lo, hi int) *wrapDelta {
	if d == nil || lo >= hi || lo >= size || hi <= 0 {
		return d
	}
	if lo <= 0 && hi >= size {
		return nil
	}
	half := size / 2
	return joinDelta(d.left.clear(half, lo, hi), d.right.clear(half, lo-half, hi-half))
}

type streamIndex struct {
	log          *streamLog
	width, size  int
	ansi, styled bool
	// Lines that were dropped from the front keep their place in delta and parts, which skip counts.
	skip  int
	delta *wrapDelta
	// Only the current viewport and its overscan retain formatted spans.
	parts       map[int][]streamVisualRow
	cursor, top streamAnchor
	pos         scrollPos
}

// start returns the visual row offset of logical line, counting 1 base row per line.
func (m *streamIndex) start(line int) int {
	row := line
	line += m.skip
	d := m.delta
	for size := m.size; d != nil && line > 0; size /= 2 {
		if line >= size {
			return row + d.extra
		}
		if line < size/2 {
			d = d.left
		} else {
			line -= size / 2
			row += d.left.total()
			d = d.right
		}
	}
	return row
}

func (m *streamIndex) locate(row int) (line, sub int) {
	if row <= 0 || len(m.log.lines) == 0 {
		return 0, 0
	}
	row, line = row+m.skip, -m.skip
	last := len(m.log.lines) - 1
	d := m.delta
	for size := m.size; d != nil; size /= 2 {
		if size == 1 {
			return min(last, line), row
		}
		left := size/2 + d.left.total()
		if row < left {
			d = d.left
		} else {
			row -= left
			line += size / 2
			d = d.right
		}
	}
	return min(last, line+row), 0
}

func (m *streamIndex) visual(row int) streamVisualRow {
	line, sub := m.locate(row)
	part := streamVisualRow{line: textLine{text: m.log.lines[line]}}
	if parts := m.parts[line+m.skip]; sub < len(parts) {
		part = parts[sub]
	}
	part.lineIdx = line
	return part
}

// prepare measures the lines from first up to end, unless old has them.
func (m *streamIndex) prepare(old map[int][]streamVisualRow, first, end int) {
	if m.width == 0 {
		return
	}
	for i := max(first, 0); i < min(end, len(m.log.lines)); i++ {
		raw, at := m.log.lines[i], i+m.skip
		if m.parts[at] != nil || (!m.styled && len(raw) <= m.width && isPurePrintableASCII(raw)) {
			continue
		}
		parts := old[at]
		if parts == nil {
			parts = m.wrap(raw)
		}
		if m.parts == nil {
			m.parts = make(map[int][]streamVisualRow)
		}
		m.parts[at] = parts
		m.delta = m.delta.set(m.size, at, len(parts)-1)
	}
}

func (m *streamIndex) wrap(raw string) []streamVisualRow {
	spans := []Span{{Text: StripANSI(raw)}}
	if m.ansi {
		spans = ParseANSI(raw)
	}
	plain := joinSpanText(spans)
	var rows []textLine
	if m.styled || containsRTL(plain) {
		rows = wrapSpans(spans, DirLTR, m.width, WrapWord, true)
	} else {
		for _, text := range WrapText(ExpandTabs(plain, textTabWidth), m.width, WrapWord) {
			rows = append(rows, textLine{text: text})
		}
	}
	parts := make([]streamVisualRow, max(1, len(rows)))
	for j := range rows {
		parts[j].line = rows[j]
	}
	// Wrapping can discard whitespace at breaks. Map surviving strings back
	// to original graphemes, including tabs that expanded across columns.
	expanded := ExpandTabs(plain, textTabWidth)
	gr := uniseg.NewGraphemes(plain)
	offset, grapheme, bytes, col := 0, 0, 0, 0
	for j := range parts {
		part := &parts[j]
		part.subRow = j
		shown := part.line.text + joinToks(part.line.toks)
		if gap := strings.Index(expanded[offset:], shown); gap >= 0 {
			if j > 0 && part.line.lead == nil {
				part.line.lead = []textTok{{text: expanded[offset : offset+gap]}}
			}
			offset += gap
		}
		for bytes < offset && gr.Next() {
			text := gr.Str()
			if text == "\t" {
				n := textTabWidth - col%textTabWidth
				col += n
				bytes += n
			} else {
				bytes += len(text)
				col += gr.Width()
				if text == "\n" {
					col = 0
				}
			}
			grapheme++
		}
		part.grapheme = grapheme
		offset = min(len(expanded), offset+len(shown))
	}
	return parts
}

type streamAnchor struct {
	line, grapheme int
}

func (m *streamIndex) anchor(row int) streamAnchor {
	line, sub := m.locate(row)
	a := streamAnchor{line: line}
	parts := m.parts[line+m.skip]
	if sub > 0 && parts == nil && m.width > 0 && line >= 0 && line < len(m.log.lines) {
		parts = m.wrap(m.log.lines[line])
	}
	if sub < len(parts) {
		a.grapheme = parts[sub].grapheme
	}
	return a
}

func (m *streamIndex) row(a streamAnchor) int {
	parts := m.parts[a.line+m.skip]
	sub := sort.Search(len(parts), func(i int) bool { return parts[i].grapheme > a.grapheme }) - 1
	return m.start(a.line) + max(0, sub)
}

// prepareStream indexes log, which has other lines than that of prev at changed, and returns where in it the
// view, last at pos in prev, is: at the same lines. With aim, it is at that line.
func prepareStream(p StreamProps, prev *streamIndex, log *streamLog, changed []lineSpan, pos scrollPos, aim *pendingIndexScroll, width, page int, styled bool) (*streamIndex, scrollPos) {
	n, trim := len(log.lines), log.first-prev.log.first
	m := &streamIndex{log: log, width: width, size: 1, styled: styled, ansi: p.ANSI}
	if !p.SoftWrap {
		m.width = 0
	}
	var old map[int][]streamVisualRow
	if m.width > 0 && prev.width == m.width && prev.styled == styled && prev.ansi == m.ansi {
		m.size, m.skip, old = prev.size, prev.skip+trim, prev.parts
		m.delta = prev.delta.clear(m.size, 0, m.skip).clear(m.size, m.skip+n, m.size)
		for _, sp := range changed {
			m.delta = m.delta.clear(m.size, m.skip+sp.lo, m.skip+sp.hi)
		}
		if len(changed) > 0 {
			old = maps.Clone(old)
			maps.DeleteFunc(old, func(at int, _ []streamVisualRow) bool {
				return touchesLines(changed, at-m.skip, at-m.skip+1)
			})
		}
	}
	for m.size < m.skip+n {
		m.size *= 2
		m.delta = joinDelta(m.delta, nil)
	}
	cursor, top := prev.cursor, prev.top
	if pos.selected != prev.pos.selected {
		cursor = prev.anchor(pos.selected)
	}
	if pos.top != prev.pos.top {
		top = prev.anchor(pos.top)
	}
	for _, a := range []*streamAnchor{&cursor, &top} {
		if a.line -= trim; a.line < 0 {
			*a = streamAnchor{}
		}
		a.line = max(0, min(n-1, a.line))
	}
	if aim != nil && aim.index-trim < n && !pos.following {
		at := max(0, aim.index-trim)
		// Lines beside the one aimed at can wrap into more rows than they counted for.
		m.prepare(old, at-page, at+page)
		row, _, _ := alignTop(m.start(at), m.start(at+1), aim.align, 0, page)
		top = m.anchor(max(0, row))
	}
	// Bound first paint and resize work independently of history length.
	// Exact overscan on both sides supports PageUp/Down and wrapped clicks.
	if pos.following {
		m.prepare(old, n-2*page, n)
	} else {
		m.prepare(old, top.line-page, top.line+2*page)
	}
	if !pos.following || pos.free {
		m.prepare(old, cursor.line-page, cursor.line+2*page)
		pos.selected, pos.top = m.row(cursor), m.row(top)
	}
	m.cursor, m.top = cursor, top
	return m, pos
}

func (m *streamIndex) commit(pos scrollPos) {
	m.pos = pos
	if m.row(m.cursor) != pos.selected || pos.following && !pos.free {
		m.cursor = m.anchor(pos.selected)
	}
	if m.row(m.top) != pos.top || pos.following {
		m.top = m.anchor(pos.top)
	}
}

// streamMatches is which lines of log contain query. It is immutable.
type streamMatches struct {
	log   *streamLog
	ansi  bool
	query string
	matchIndex
}

// carry returns the matches of s among the lines of log that s was made for, and the lines that are still to
// be searched.
func (s *streamMatches) carry(log *streamLog) (words []uint64, todo []lineSpan) {
	n := len(log.lines)
	words = make([]uint64, (n+63)/64)
	known := s.log.lines[min(log.first-s.log.first, len(s.log.lines)):]
	at, shift := (log.first-s.log.first)/64, (log.first-s.log.first)%64
	for i := range words {
		if at+i < len(s.words) {
			words[i] = s.words[at+i] >> shift
		}
		if at+i+1 < len(s.words) {
			words[i] |= s.words[at+i+1] << (64 - shift)
		}
	}
	if n%64 > 0 {
		words[n/64] &= 1<<(n%64) - 1
	}
	todo = changedLines(known, log.lines)
	for _, sp := range todo {
		for i := sp.lo; i < sp.hi; i++ {
			words[i/64] &^= 1 << (i % 64)
		}
	}
	if len(known) < n {
		todo = append(todo, lineSpan{len(known), n})
	}
	return words, todo
}

// search completes what carry returned for log.
func (s *streamMatches) search(ctx context.Context, log *streamLog, words []uint64, todo []lineSpan) (*streamMatches, error) {
	query := foldQuery(s.query)
	for _, sp := range todo {
		for i := sp.lo; i < sp.hi; i++ {
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if start, _ := query.in(streamText(log.lines[i], s.ansi), 0); start >= 0 {
				words[i/64] |= 1 << (i % 64)
			}
		}
	}
	return &streamMatches{log, s.ansi, s.query, indexMatches(words)}, nil
}

// streamText is the text that a line shows.
func streamText(line string, ansi bool) string {
	if ansi {
		return joinSpanText(ParseANSI(line))
	}
	return StripANSI(line)
}

// useStreamSearch returns the lines of log that contain query. Only lines that were not searched before are.
// Many at once are searched off the UI goroutine, unless this is a static render; until then it reports true,
// and the matches are those among the other lines.
func useStreamSearch(c *Ctx, log *streamLog, query string, ansi bool) (matchIndex, bool) {
	const batch = 4096
	_, refresh := UseUpdater(c, uint64(0))
	committed := UseRef(c, &streamMatches{log: &streamLog{}})
	base := committed.Current
	if base.query != query || base.ansi != ansi {
		base = &streamMatches{log: &streamLog{}, query: query, ansi: ansi}
	}
	var words []uint64
	var todo []lineSpan
	pending := false
	carry := func() {
		words, todo = base.carry(log)
		pending = !c.app().static() && spanLines(todo) > batch
	}
	if query != "" && base.log != log {
		carry()
	}
	// The search goes on while lines are added, since base stays the same until it is done.
	var job *streamMatches
	var load func(context.Context) (*streamMatches, error)
	if pending {
		job = base
		load = func(ctx context.Context) (*streamMatches, error) {
			words, todo := job.carry(log)
			return job.search(ctx, log, words, todo)
		}
	}
	if done := UseAsync(c, load, job).Data; pending && done != nil && done.query == query && done.ansi == ansi && done.log.rev > base.log.rev {
		base = done
		carry()
	}
	if query != "" && base.log != log && !pending {
		base, _ = base.search(context.Background(), log, words, todo)
	}
	UseLayoutEffect(c, func() Cleanup {
		committed.Current = base
		if pending && base != job {
			refresh(incrementCounter)
		}
		return nil
	})
	if pending {
		return indexMatches(words), true
	}
	return base.matchIndex, false
}
