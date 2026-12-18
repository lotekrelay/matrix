package matrix

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/rivo/uniseg"
)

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

func (d *wrapDelta) truncate(size, keep int) *wrapDelta {
	if d == nil || keep >= size {
		return d
	}
	if keep <= 0 {
		return nil
	}
	return joinDelta(d.left.truncate(size/2, keep), d.right.truncate(size/2, keep-size/2))
}

type streamIndex struct {
	lines        []string
	width, size  int
	ansi, styled bool
	delta        *wrapDelta
	// Only the current viewport and its overscan retain formatted spans.
	parts       map[int][]streamVisualRow
	cursor, top streamAnchor
	pos         rowPosition
}

// start returns the visual row offset of logical line, counting 1 base row per line.
func (m *streamIndex) start(line int) int {
	row := line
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
	if row <= 0 || len(m.lines) == 0 {
		return 0, 0
	}
	d := m.delta
	for size := m.size; d != nil; size /= 2 {
		if size == 1 {
			return min(len(m.lines)-1, line), row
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
	return min(len(m.lines)-1, line+row), 0
}

func (m *streamIndex) visual(row int) streamVisualRow {
	line, sub := m.locate(row)
	if parts := m.parts[line]; sub < len(parts) {
		return parts[sub]
	}
	return streamVisualRow{lineIdx: line, text: m.lines[line]}
}

func streamPrefix(a, b []string) bool {
	return len(a) > 0 && len(b) > 0 && &a[0] == &b[0]
}

func (m *streamIndex) prepare(old *streamIndex, first, end int) {
	if m.width == 0 {
		return
	}
	for i := max(first, 0); i < min(end, len(m.lines)); i++ {
		raw := m.lines[i]
		if m.parts[i] != nil || (!m.styled && len(raw) <= m.width && isPurePrintableASCII(raw)) {
			continue
		}
		parts := old.parts[i]
		if old.width != m.width || old.ansi != m.ansi || old.styled != m.styled || parts == nil || old.lines[i] != raw {
			parts = m.wrap(i, raw)
		}
		if m.parts == nil {
			m.parts = make(map[int][]streamVisualRow)
		}
		m.parts[i] = parts
		m.delta = m.delta.set(m.size, i, len(parts)-1)
	}
}

func (m *streamIndex) wrap(i int, raw string) []streamVisualRow {
	var parts []streamVisualRow
	plain := raw
	if m.styled {
		spans := []Span{{Text: raw}}
		if m.ansi {
			spans = ParseANSI(raw)
			plain = joinSpanText(spans)
		}
		rows := wrapStyledSpansOpts(spans, Style{}, m.width, WrapWord, true)
		parts = make([]streamVisualRow, max(1, len(rows)))
		for j, row := range rows {
			parts[j].spans = row.spans
			parts[j].text = joinSpanText(row.spans)
		}
	} else {
		lines := WrapText(ExpandTabs(raw, textTabWidth), m.width, WrapWord)
		parts = make([]streamVisualRow, max(1, len(lines)))
		for j, line := range lines {
			parts[j].text = line
		}
	}
	// Wrapping can discard whitespace at breaks. Map surviving strings back
	// to original graphemes, including tabs that expanded across columns.
	expanded := ExpandTabs(plain, textTabWidth)
	gr := uniseg.NewGraphemes(plain)
	offset, grapheme, bytes, col := 0, 0, 0, 0
	for j := range parts {
		part := &parts[j]
		part.lineIdx, part.subRow = i, j
		if gap := strings.Index(expanded[offset:], part.text); gap >= 0 {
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
		offset = min(len(expanded), offset+len(part.text))
	}
	return parts
}

type streamAnchor struct {
	line, grapheme int
}

func (m *streamIndex) anchor(row int) streamAnchor {
	line, sub := m.locate(row)
	a := streamAnchor{line: line}
	parts := m.parts[line]
	if sub > 0 && parts == nil && m.width > 0 && line >= 0 && line < len(m.lines) {
		parts = m.wrap(line, m.lines[line])
	}
	if sub < len(parts) {
		a.grapheme = parts[sub].grapheme
	}
	return a
}

func (m *streamIndex) row(a streamAnchor) int {
	parts := m.parts[a.line]
	sub := sort.Search(len(parts), func(i int) bool { return parts[i].grapheme > a.grapheme }) - 1
	return m.start(a.line) + max(0, sub)
}

func prepareStream(p StreamProps, prev *streamIndex, pos rowPosition, width, page int, styled bool) (*streamIndex, rowPosition) {
	n := len(p.Lines)
	m := &streamIndex{lines: p.Lines, width: width, size: 1, styled: styled, ansi: p.ANSI}
	if !p.SoftWrap {
		m.width = 0
	}
	if m.width > 0 && prev.width == m.width && prev.styled == styled && prev.ansi == m.ansi && streamPrefix(p.Lines, prev.lines) {
		m.size = prev.size
		m.delta = prev.delta.truncate(m.size, n)
	}
	for m.size < n {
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
	top.line = max(0, min(n-1, top.line))
	cursor.line = max(0, min(n-1, cursor.line))
	// Bound first paint and resize work independently of history length.
	// Exact overscan on both sides supports PageUp/Down and wrapped clicks.
	if pos.following {
		m.prepare(prev, n-2*page, n)
	} else {
		m.prepare(prev, top.line-page, top.line+2*page)
		m.prepare(prev, cursor.line-page, cursor.line+2*page)
		pos.selected, pos.top = m.row(cursor), m.row(top)
	}
	m.cursor, m.top = cursor, top
	return m, pos
}

func (m *streamIndex) commit(pos rowPosition) {
	m.pos = pos
	if m.row(m.cursor) != pos.selected || pos.following {
		m.cursor = m.anchor(pos.selected)
	}
	if m.row(m.top) != pos.top || pos.following {
		m.top = m.anchor(pos.top)
	}
}

// streamMatches retains already-scanned matches across appends and offloads
// large initial scans off the UI goroutine when an active loop clock exists.
type streamMatches struct {
	lines []string
	ansi  bool
	query string
	matchIndex
}

func (s streamMatches) scan(ctx context.Context, lines []string) (streamMatches, error) {
	if len(lines) < len(s.lines) {
		s.truncate(len(lines))
	} else {
		s.blocks = slices.Grow(s.blocks, len(lines)/64-len(s.blocks))
	}
	for i := len(s.lines); i < len(lines); i++ {
		if i%256 == 0 && ctx.Err() != nil {
			return streamMatches{}, ctx.Err()
		}
		text := lines[i]
		if s.ansi {
			text = joinSpanText(ParseANSI(text))
		}
		if containsStreamMatch(text, s.query) {
			s.tail |= uint64(1) << (i % 64)
		}
		if i%64 == 63 {
			s.push(s.tail)
		}
	}
	s.lines = lines
	return s, nil
}

func containsStreamMatch(text, query string) bool {
	if query == "" {
		return false
	}
	if !isASCIIString(query) || !isASCIIString(text) {
		return len(findSearchRanges(text, query, Style{}, 1)) > 0
	}
	for i := 0; i+len(query) <= len(text); i++ {
		if lowerASCIIByte(text[i]) == lowerASCIIByte(query[0]) && strings.EqualFold(text[i:i+len(query)], query) {
			return true
		}
	}
	return false
}

func useStreamSearch(c *Ctx, lines []string, query string, ansi bool) (matchIndex, bool) {
	const batch = 4096
	committed := UseRef(c, streamMatches{})
	current := committed.Current
	if current.query != query || current.ansi != ansi || !streamPrefix(lines, current.lines) {
		current = streamMatches{query: query, ansi: ansi}
	}
	async := c.clock() != nil
	pending := async && query != "" && len(lines)-len(current.lines) > batch
	var load func(context.Context) (streamMatches, error)
	var first *string
	var scanned int
	if pending {
		scanned = len(current.lines)
		first = &lines[0]
		seed := current
		load = func(ctx context.Context) (streamMatches, error) {
			base := seed
			base.blocks = slices.Clip(base.blocks)
			return base.scan(ctx, lines)
		}
	}
	work := UseAsync(c, load, first, query, ansi, scanned)
	if pending && work.Data.query == query && work.Data.ansi == ansi && streamPrefix(work.Data.lines, lines) && len(work.Data.lines) > len(current.lines) {
		current = work.Data
		pending = async && len(lines)-len(current.lines) > batch
	}
	if !pending && query != "" {
		current, _ = current.scan(context.Background(), lines)
	}
	UseLayoutEffect(c, func() Cleanup { committed.Current = current; return nil })
	if pending {
		return matchIndex{}, true
	}
	return current.matchIndex, false
}
