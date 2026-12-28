package markdown

import (
	"math"
	"strings"
)

const (
	tabWidth       = 4
	codeIndent     = 4       // Columns of indentation that make a line code.
	maxDepth       = 64      // Most quotes and lists around each other.
	maxColumns     = 128     // Most columns of a table.
	maxPaddedCells = 1 << 17 // Most cells of a document that its tables only imply.
	maxListNumber  = 9       // Most digits of the number of an item.
	never          = math.MaxInt
)

// node is a block while it is being read.
type node struct {
	kind     Kind
	start    int  // Offset of its first line in the source.
	sealed   int  // See [segment].
	line     int  // Its first line.
	end      int  // Its last line that is not blank.
	empty    bool // There is nothing to show, because it was only link definitions.
	tail     bool // The document ends in its text, which is still being written.
	children []*node
	defs     []definition

	lines      []string // Lines of a paragraph or code.
	lastStart  int      // Offset of the last one of lines.
	level      int
	fence      byte // Zero for indented code.
	fenceLen   int
	indent     int // Indentation of a fence.
	info       string
	html       htmlKind
	ordered    bool
	number     int
	delimiter  byte
	loose      bool
	itemIndent int // Columns that the content of an item is indented by.
	align      []Align
	rows       [][]string // Cells of a table, with those of the heading first.
	openCell   int        // Index of the cell in the last row that the document ends in, or -1.
}

// isLeafOfLines reports whether n takes every line that belongs to it as it is.
func (n *node) isLeafOfLines() bool { return n.kind == CodeBlock || n.kind == HTMLBlock }

// blockParser reads lines into blocks, as the strategy in the appendix of the CommonMark specification does: a line
// first continues the blocks that are open, then opens new ones, and what is left of it is text.
type blockParser struct {
	streaming bool
	open      []*node // The blocks that can still go on, each in the one before it. The first one is the document.
	padded    int     // Cells that were added to rows that are too short.

	line       string
	lineNumber int
	lineStart  int  // Offset of the line in the source.
	last       bool // The line has no line break, and more of it may come.
	offset     int  // How far the line has been read,
	column     int  // as a column.
	inTab      bool // The offset is at a tab of which some columns have been read.
	next       int  // Offset of the first character from offset on that is not a space or tab.
	indent     int  // Columns between offset and next.
	blank      bool // There is no such character.
}

// parseBlocks reads the blocks in source at the top level.
func parseBlocks(source string, streaming bool) []*node {
	document := &node{kind: Quote}
	p := blockParser{streaming: streaming, open: []*node{document}}
	for start := 0; start < len(source); {
		line, end := source[start:], len(source)
		if i := strings.IndexByte(line, '\n'); i >= 0 {
			line, end = line[:i], start+i+1
		} else {
			p.last = true
		}
		p.line, p.lineStart = line, start
		p.lineNumber++
		p.offset, p.column, p.inTab = 0, 0, false
		p.readLine()
		start = end
	}
	if streaming {
		p.finishTail()
	}
	p.closeTo(0)
	return document.children
}

func (p *blockParser) tip() *node { return p.open[len(p.open)-1] }

// lineEnd returns the offset after the line and its line break, or never if it has none.
func (p *blockParser) lineEnd() int {
	if p.last {
		return never
	}
	return p.lineStart + len(p.line) + 1
}

// findNext looks for the next character that is not a space or tab.
func (p *blockParser) findNext() {
	i, column := p.offset, p.column
	for i < len(p.line) {
		if p.line[i] == ' ' {
			column++
		} else if p.line[i] == '\t' {
			column += tabWidth - column%tabWidth
		} else {
			break
		}
		i++
	}
	p.next, p.indent, p.blank = i, column-p.column, i == len(p.line)
}

// skipToNext moves on to the next character that is not a space or tab.
func (p *blockParser) skipToNext() {
	p.offset, p.column, p.inTab = p.next, p.column+p.indent, false
	p.indent = 0
}

// skipColumns moves on by at most count columns of characters that are a tab or one column wide.
func (p *blockParser) skipColumns(count int) {
	for count > 0 && p.offset < len(p.line) {
		width := 1
		if p.line[p.offset] == '\t' {
			width = tabWidth - p.column%tabWidth
		}
		p.inTab = width > count
		p.column += min(width, count)
		if !p.inTab {
			p.offset++
		}
		count -= width
	}
}

// rest returns the line from offset on, with the columns of a tab that were not read as spaces.
func (p *blockParser) rest() string {
	if p.inTab {
		return strings.Repeat(" ", tabWidth-p.column%tabWidth) + p.line[p.offset+1:]
	}
	return p.line[p.offset:]
}

func isSpaceOrTab(b byte) bool { return b == ' ' || b == '\t' }

// spaceAt reports whether the line has a space or tab at offset i.
func (p *blockParser) spaceAt(i int) bool { return i < len(p.line) && isSpaceOrTab(p.line[i]) }

func (p *blockParser) readLine() {
	matched := 1
	for matched < len(p.open) {
		p.findNext()
		goesOn, done := p.continues(p.open[matched])
		if done {
			return
		}
		if !goesOn {
			break
		}
		matched++
	}
	container := p.open[matched-1]
	p.findNext()

	opened := false
	for !container.isLeafOfLines() {
		if p.undecided(container) {
			return
		}
		n, isLeaf := p.start(container, matched)
		if n == nil {
			break
		}
		opened = true
		container = n
		matched = len(p.open)
		p.findNext()
		if isLeaf {
			return
		}
	}

	tip := p.tip()
	if !opened && matched < len(p.open) && !p.blank && tip.kind == Paragraph {
		p.addText(tip) // The paragraph goes on without the markers of the blocks around it.
		return
	}
	p.closeTo(matched - 1)
	switch {
	case container.isLeafOfLines():
		container.lines = append(container.lines, p.rest())
		if !p.blank || container.fence != 0 {
			container.end = p.lineNumber
		}
		if container.kind == HTMLBlock && container.html.endsIn(p.line[p.offset:]) {
			p.closeTo(matched - 2)
		}
	case p.blank:
	case container.kind == Paragraph:
		p.addText(container)
	default:
		p.addText(p.add(&node{kind: Paragraph}))
	}
}

func (p *blockParser) addText(n *node) {
	n.lines = append(n.lines, p.line[p.next:])
	n.lastStart = p.lineStart
	n.end = p.lineNumber
}

// continues reports whether the line goes on with n, and whether that was all there is to it.
func (p *blockParser) continues(n *node) (goesOn, done bool) {
	switch n.kind {
	case Quote:
		if p.indent >= codeIndent || p.blank || p.line[p.next] != '>' {
			return false, false
		}
		p.skipQuoteMarker()
		n.end = p.lineNumber
		return true, false
	case List:
		return true, false
	case Item:
		switch {
		case p.blank:
			if len(n.children) == 0 {
				return false, false // An item can start with at most one blank line.
			}
			p.skipToNext()
		case p.indent >= n.itemIndent:
			p.skipColumns(n.itemIndent)
		default:
			return false, false
		}
		return true, false
	case CodeBlock:
		if n.fence == 0 {
			if p.indent >= codeIndent {
				p.skipColumns(codeIndent)
				return true, false
			}
			if p.blank {
				p.skipToNext()
				return true, false
			}
			return false, false
		}
		if p.indent < codeIndent && isClosingFence(p.line[p.next:], n) {
			n.end = p.lineNumber
			p.closeTo(len(p.open) - 2)
			return true, true
		}
		p.skipColumns(min(n.indent, p.indent))
		return true, false
	case HTMLBlock:
		return !p.blank || !n.html.endsAtBlank(), false
	case Paragraph:
		return !p.blank, false
	case Table:
		// The other blocks go first, so whether the line is a row is decided once none of them has started.
		return !p.blank, false
	}
	return false, false
}

func (p *blockParser) skipQuoteMarker() {
	p.skipToNext()
	p.skipColumns(1)
	if p.spaceAt(p.offset) {
		p.skipColumns(1)
	}
}

// add appends n to the innermost block that is open and can hold it, and opens it.
func (p *blockParser) add(n *node) *node {
	for {
		tip := p.tip()
		if tip.kind == Quote || tip.kind == Item || tip.kind == List && n.kind == Item {
			break
		}
		p.closeTo(len(p.open) - 2)
	}
	parent := p.tip()
	n.start, n.line, n.end = p.lineStart, p.lineNumber, p.lineNumber
	n.sealed = p.lineEnd()
	parent.children = append(parent.children, n)
	p.open = append(p.open, n)
	return n
}

// closeTo closes the open blocks after the one at index depth, from the inside out.
func (p *blockParser) closeTo(depth int) {
	for i := len(p.open) - 1; i > depth; i-- {
		p.close(p.open[i])
		p.open = p.open[:i]
	}
}

func (p *blockParser) close(n *node) {
	switch n.kind {
	case Paragraph:
		p.takeDefinitions(n)
		n.empty = len(n.lines) == 0
	case CodeBlock, HTMLBlock:
		if n.fence == 0 {
			for len(n.lines) > 0 && strings.Trim(n.lines[len(n.lines)-1], " \t") == "" {
				n.lines = n.lines[:len(n.lines)-1]
			}
		}
	case Item:
		n.dropEmpty()
	case List:
		n.loose = n.isLoose()
		n.end = n.children[len(n.children)-1].end
	case Quote:
		n.dropEmpty()
	}
}

// dropEmpty removes the children that turned out to have nothing to show, and notes where the last one ends. The
// document keeps them for their link definitions, since it is never closed.
func (n *node) dropEmpty() {
	kept := n.children[:0]
	for _, child := range n.children {
		if !child.empty {
			kept = append(kept, child)
		}
	}
	n.children = kept
	if len(kept) > 0 {
		n.end = max(n.end, kept[len(kept)-1].end)
	}
}

// isLoose reports whether there is a blank line between two items of a list, or between two blocks in one of them.
func (n *node) isLoose() bool {
	hasGap := func(nodes []*node) bool {
		for i := 1; i < len(nodes); i++ {
			if nodes[i-1].end+1 != nodes[i].line {
				return true
			}
		}
		return false
	}
	if hasGap(n.children) {
		return true
	}
	for _, item := range n.children {
		if hasGap(item.children) {
			return true
		}
	}
	return false
}

// takeDefinitions takes the link definitions that a paragraph starts with out of it.
func (p *blockParser) takeDefinitions(n *node) {
	if len(n.lines) == 0 || n.lines[0][0] != '[' {
		return
	}
	text := strings.Join(n.lines, "\n")
	left := text
	owner := p.open[0].children[len(p.open[0].children)-1]
	for left != "" && left[0] == '[' {
		def, size, ok := parseDefinition(left, n.tail)
		if !ok {
			break
		}
		if def.label != "" {
			owner.defs = append(owner.defs, def)
		}
		left = left[size:]
	}
	switch {
	case left == "":
		n.lines = nil
	case len(left) < len(text):
		n.lines = strings.Split(left, "\n")
	}
}

// finishTail readies the block that the document ends in, which is still being written.
func (p *blockParser) finishTail() {
	switch n := p.tip(); n.kind {
	case Paragraph:
		n.tail = true
		p.startUnfinishedTable(n)
	case CodeBlock:
		if n.fence != 0 && p.last && len(n.lines) > 0 && isPartOfFence(n.lines[len(n.lines)-1], n) {
			n.lines = n.lines[:len(n.lines)-1]
		}
	}
}
