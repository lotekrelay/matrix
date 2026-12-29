package markdown

import (
	"strings"
)

// startTable converts the last line of paragraph into a table header if the current line is a matching delimiter row.
func (p *blockParser) startTable(paragraph *node, depth int) *node {
	align, ok := parseAlign(p.line[p.next:])
	if !ok || len(paragraph.lines) == 0 {
		return nil
	}
	header, _ := splitRow(paragraph.lines[len(paragraph.lines)-1])
	if len(header) != len(align) {
		return nil
	}
	p.closeTo(depth - 1)
	table := p.replaceLastLine(paragraph, header, align)
	table.end = p.lineNumber
	if table == paragraph {
		table.sealed = p.lineEnd()
	}
	return table
}

// startUnfinishedTable speculatively starts a table at the end of a streaming paragraph
// when the trailing line starts with '|' or has a '|' header followed by a partial delimiter row.
func (p *blockParser) startUnfinishedTable(paragraph *node) {
	lines := paragraph.lines
	i := len(lines) - 1
	var align []Align
	if p.last && i > 0 && strings.Trim(lines[i], "|-: \t") == "" && (lines[i-1][0] == '|' ||
		strings.IndexByte(lines[i-1], '|') > 0 && strings.IndexByte(lines[i], '-') >= 0) {
		i--
		cells, _ := splitRow(lines[i+1])
		for _, cell := range cells {
			align = append(align, parseColumn(cell))
		}
		paragraph.lines = lines[:i+1]
	}
	if lines[i][0] != '|' && i == len(lines)-1 {
		return
	}
	header, closed := splitRow(lines[i])
	if len(header) > maxColumns || len(align) > len(header) {
		paragraph.lines = lines
		return
	}
	isOpen := p.last && i == len(lines)-1 && !closed
	align = append(align, make([]Align, len(header)-len(align))...)
	table := p.replaceLastLine(paragraph, header, align)
	table.sealed = never
	if isOpen {
		table.openCell = len(header) - 1
	}
}

// replaceLastLine replaces the last line of open paragraph with a table node using header and align.
func (p *blockParser) replaceLastLine(paragraph *node, header []string, align []Align) *node {
	start := paragraph.lastStart
	line := paragraph.end
	paragraph.lines = paragraph.lines[:len(paragraph.lines)-1]
	paragraph.tail = false
	table := paragraph
	if len(paragraph.lines) > 0 {
		paragraph.end--
		table = p.add(&node{})
		table.start, table.line = start, line
		table.sealed = never // The header line was a paragraph continuation and may parse differently at offset 0.
	}
	table.kind, table.align, table.rows, table.openCell = Table, align, [][]string{header}, -1
	return table
}

// addRow parses line and appends it to table, returning nil if document-wide cell padding exceeds maxPaddedCells.
func (p *blockParser) addRow(table *node, line string) *node {
	cells, closed := splitRow(line)
	missing := len(table.align) - len(cells)
	if missing > 0 {
		if p.padded += missing; p.padded > maxPaddedCells {
			return nil
		}
	}
	table.openCell = -1
	if p.streaming && p.last && !closed && missing >= 0 {
		table.openCell = len(cells) - 1
	}
	table.rows = append(table.rows, cells[:min(len(cells), len(table.align))])
	table.end = p.lineNumber
	return table
}

// parseAlign parses a GFM table delimiter row into per-column alignments.
func parseAlign(line string) ([]Align, bool) {
	if strings.Trim(line, "|-: \t") != "" || strings.IndexByte(line, '-') < 0 {
		return nil, false
	}
	cells, _ := splitRow(line)
	if len(cells) > maxColumns {
		return nil, false
	}
	align := make([]Align, len(cells))
	for i, cell := range cells {
		dashes := strings.TrimSuffix(strings.TrimPrefix(cell, ":"), ":")
		if dashes == "" || strings.Trim(dashes, "-") != "" {
			return nil, false
		}
		align[i] = parseColumn(cell)
	}
	return align, true
}

func parseColumn(cell string) Align {
	left, right := strings.HasPrefix(cell, ":"), len(cell) > 1 && strings.HasSuffix(cell, ":")
	switch {
	case left && right:
		return AlignCenter
	case left:
		return AlignLeft
	case right:
		return AlignRight
	}
	return AlignNone
}

// splitRow splits a table row into trimmed cells and reports whether it ends with a closing pipe.
// Escaped pipes and pipes inside code spans do not split cells.
func splitRow(line string) (cells []string, closed bool) {
	s := strings.Trim(line, " \t")
	s = strings.TrimPrefix(s, "|")
	var cell strings.Builder
	ticks := tickIndex{text: s}
	start := 0 // Start offset of uncopied slice in s.
	flush := func(end int) {
		cell.WriteString(s[start:end])
		cells = append(cells, strings.Trim(cell.String(), " \t"))
		cell.Reset()
	}
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			if i+1 < len(s) && s[i+1] == '|' {
				cell.WriteString(s[start:i])
				start = i + 1
			}
			i += 2
		case '`':
			length := runLength(s[i:])
			i += length
			if end := ticks.find(i, length); end >= 0 {
				// Unescape \| inside code spans per GFM table rules.
				cell.WriteString(s[start:i])
				cell.WriteString(strings.ReplaceAll(s[i:end], `\|`, "|"))
				start = end
				i = end + length
			}
		case '|':
			flush(i)
			i++
			start = i
		default:
			i++
		}
	}
	if strings.Trim(s[start:], " \t") == "" && cell.Len() == 0 && len(cells) > 0 {
		return cells, true
	}
	flush(len(s))
	return cells, false
}
