package markdown

import (
	"strings"
)

// start opens the block that the rest of the line starts with, if it does so in container, which is the open block at
// index depth-1. It reports whether there is nothing left of the line for what is in the block.
func (p *blockParser) start(container *node, depth int) (n *node, isLeaf bool) {
	if p.blank {
		return nil, false
	}
	if p.indent >= codeIndent {
		if p.tip().kind == Paragraph {
			return nil, false
		}
		p.closeTo(depth - 1)
		p.skipColumns(codeIndent)
		return p.add(&node{kind: CodeBlock}), false
	}

	rest := p.line[p.next:]
	inParagraph := container.kind == Paragraph
	open := func(n *node) *node {
		p.closeTo(depth - 1)
		return p.add(n)
	}
	switch rest[0] {
	case '>':
		if depth <= maxDepth {
			n = open(&node{kind: Quote})
			p.skipQuoteMarker()
			return n, false
		}
	case '#':
		if level, text, ok := parseHeading(rest); ok {
			n = open(&node{kind: Heading, level: level, tail: p.streaming && p.last})
			n.lines = []string{text}
			return n, true
		}
	case '`', '~':
		if char, length, info, ok := parseFence(rest); ok {
			return open(&node{kind: CodeBlock, fence: char, fenceLen: length, indent: p.indent, info: info}), true
		}
	case '<':
		if kind := parseHTMLStart(rest, inParagraph || p.tip().kind == Paragraph); kind != notHTML {
			return open(&node{kind: HTMLBlock, html: kind}), false
		}
	}

	if inParagraph {
		if level := parseUnderline(rest); level > 0 {
			p.takeDefinitions(container)
			if len(container.lines) > 0 {
				p.closeTo(depth - 1)
				container.kind, container.level, container.end = Heading, level, p.lineNumber
				return container, true
			}
		}
	}
	if isRule(rest) {
		return open(&node{kind: Rule}), true
	}
	if inParagraph {
		if n := p.startTable(container, depth); n != nil {
			return n, true
		}
	}
	if depth <= maxDepth {
		if marker, ok := parseMarker(rest, container.kind == Paragraph); ok {
			return p.startItem(container, depth, marker), false
		}
	}
	if container.kind == Table {
		return p.addRow(container, rest), true
	}
	return nil, false
}

// undecided reports whether the line may still become something other than it looks like, so that it is better left out
// until more of it is there: a dash can start an item, a rule or the frame of a table, but not underline a heading yet.
func (p *blockParser) undecided(container *node) bool {
	if !p.streaming || !p.last || p.blank || p.indent >= codeIndent {
		return false
	}
	rest := p.line[p.next:]
	text := strings.TrimRight(rest, " \t")
	continuesText := p.tip().kind == Paragraph
	if text[0] != '-' && isRule(text) {
		return true // It is as likely to start bold italics.
	}
	switch text[0] {
	case '-', '*', '+':
		if container.kind == List && !container.ordered && container.delimiter == text[0] {
			return false
		}
		if len(text) == 1 {
			return continuesText || len(rest) == 1
		}
		if strings.Trim(text, "-") != "" {
			return false
		}
		return len(text) == 2 || container.kind == Paragraph && strings.Contains(container.lines[len(container.lines)-1], "|")
	case '#':
		return len(text) <= 6 && strings.Trim(text, "#") == ""
	case '`', '~':
		return len(text) < 3 && strings.Trim(text, text[:1]) == ""
	}
	if !continuesText || text[0] < '0' || text[0] > '9' {
		return false
	}
	digits := strings.TrimLeft(text, "0123456789")
	if container.kind == List && container.ordered && digits == string(container.delimiter) {
		return false
	}
	return len(text)-len(digits) <= maxListNumber && (digits == "" || digits == "." || digits == ")")
}

// parseHeading returns the level and the text of a heading that starts with number signs.
func parseHeading(s string) (level int, text string, ok bool) {
	for level < len(s) && s[level] == '#' {
		level++
	}
	if level > 6 || level < len(s) && !isSpaceOrTab(s[level]) {
		return 0, "", false
	}
	text = strings.Trim(s[level:], " \t")
	if open := strings.TrimRight(text, "#"); open == "" || isSpaceOrTab(open[len(open)-1]) {
		text = strings.TrimRight(open, " \t")
	}
	return level, text, true
}

// parseUnderline returns the level of the heading that s underlines, or 0.
func parseUnderline(s string) int {
	line := strings.TrimRight(s, " \t")
	switch {
	case strings.Trim(line, "=") == "":
		return 1
	case strings.Trim(line, "-") == "":
		return 2
	}
	return 0
}

func isRule(s string) bool {
	if s[0] != '*' && s[0] != '-' && s[0] != '_' {
		return false
	}
	count := 0
	for i := range len(s) {
		if s[i] == s[0] {
			count++
		} else if !isSpaceOrTab(s[i]) {
			return false
		}
	}
	return count >= 3
}

// runLength returns how many times s has its first byte at the start.
func runLength(s string) int {
	n := 1
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return n
}

func parseFence(s string) (char byte, length int, info string, ok bool) {
	length = runLength(s)
	if length < 3 {
		return 0, 0, "", false
	}
	info = strings.Trim(s[length:], " \t")
	if s[0] == '`' && strings.IndexByte(info, '`') >= 0 {
		return 0, 0, "", false
	}
	return s[0], length, unescape(info), true
}

func isClosingFence(s string, n *node) bool {
	if s == "" || s[0] != n.fence {
		return false
	}
	length := runLength(s)
	return length >= n.fenceLen && strings.Trim(s[length:], " \t") == ""
}

// isPartOfFence reports whether line can become the closing fence of n.
func isPartOfFence(line string, n *node) bool {
	s := strings.TrimLeft(line, " ")
	return s != "" && len(line)-len(s) < codeIndent && s[0] == n.fence && runLength(s) == len(s) && len(s) < n.fenceLen
}

// marker is what an item of a list starts with.
type marker struct {
	size      int
	ordered   bool
	number    int
	delimiter byte
}

// parseMarker returns the marker that s starts with. One that would end a paragraph has to be the first of a list and
// have text after it.
func parseMarker(s string, inParagraph bool) (m marker, ok bool) {
	switch {
	case s[0] == '-' || s[0] == '*' || s[0] == '+':
		m = marker{size: 1, delimiter: s[0]}
	case s[0] >= '0' && s[0] <= '9':
		i := 0
		for i < len(s) && i < maxListNumber && s[i] >= '0' && s[i] <= '9' {
			m.number = m.number*10 + int(s[i]-'0')
			i++
		}
		if i == len(s) || s[i] != '.' && s[i] != ')' || inParagraph && m.number != 1 {
			return marker{}, false
		}
		m.size, m.ordered, m.delimiter = i+1, true, s[i]
	default:
		return marker{}, false
	}
	after := s[m.size:]
	if after != "" && !isSpaceOrTab(after[0]) || inParagraph && strings.Trim(after, " \t") == "" {
		return marker{}, false
	}
	return m, true
}

// startItem opens an item, in the list that container is if it is of the same type, or in a new one.
func (p *blockParser) startItem(container *node, depth int, m marker) *node {
	p.closeTo(depth - 1)
	markerIndent := p.indent
	if container.kind != List || container.ordered != m.ordered || container.delimiter != m.delimiter {
		p.add(&node{kind: List, ordered: m.ordered, number: m.number, delimiter: m.delimiter})
	}
	item := p.add(&node{kind: Item})

	p.skipToNext()
	p.skipColumns(m.size)
	p.findNext()
	space := p.indent
	if p.blank || space > codeIndent {
		space = 1 // Nothing follows, or code that is indented itself.
	}
	p.skipColumns(space)
	item.itemIndent = markerIndent + m.size + space
	return item
}
