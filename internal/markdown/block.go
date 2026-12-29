package markdown

import (
	"math"
	"strings"
)

const (
	tabWidth       = 4
	codeIndent     = 4       // Indentation columns required for an indented code block.
	maxDepth       = 64      // Maximum nesting depth for quotes and lists.
	maxColumns     = 128     // Maximum columns in a table.
	maxPaddedCells = 1 << 17 // Maximum total implicit empty cells padded across all tables in a document.
	maxListNumber  = 9       // Maximum digits in an ordered list marker.
	never          = math.MaxInt
)

// node represents a block during parsing.
type node struct {
	kind     Kind
	start    int  // Byte offset of the first line in source.
	sealed   int  // See [segment].
	line     int  // First line number (1-based).
	end      int  // Last non-blank line number.
	empty    bool // True if the block contained only link definitions.
	tail     bool // True if streaming input ends inside this block's text.
	children []*node
	defs     []definition

	lines      []string // Content lines for a paragraph, heading, code, or HTML block.
	lastStart  int      // Source byte offset of the last entry in lines.
	level      int
	fence      byte // Opening fence character ('`' or '~'), or 0 for indented code.
	fenceLen   int
	indent     int // Leading indentation of an opening fence.
	info       string
	html       htmlKind
	ordered    bool
	number     int
	delimiter  byte
	loose      bool
	itemIndent int // Content indentation column for a list item.
	align      []Align
	rows       [][]string // Table cells, with the header row at index 0.
	openCell   int        // Column index of the trailing streaming cell in the last row, or -1.
}

// isLeafOfLines reports whether n collects verbatim lines without parsing nested blocks.
func (n *node) isLeafOfLines() bool { return n.kind == CodeBlock || n.kind == HTMLBlock }

// blockParser parses lines into blocks using the CommonMark line-by-line strategy:
// match open blocks, open any new nested blocks, and append remaining text to the tip.
type blockParser struct {
	streaming bool
	open      []*node // Stack of open blocks from the root document down to the innermost block.
	padded    int     // Total implicit empty cells padded across short table rows.

	line       string
	lineNumber int
	lineStart  int  // Byte offset of line in the source.
	last       bool // True if line has no trailing newline (final line of input).
	offset     int  // Current byte offset in line.
	column     int  // Current visual column in line.
	inTab      bool // True if offset points at a partially consumed tab.
	next       int  // Byte offset of the next non-space, non-tab byte at or after offset.
	indent     int  // Visual columns between offset and next.
	blank      bool // True if only spaces and tabs remain from offset to end of line.
}

// parseBlocks parses source into a slice of top-level block nodes.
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

// lineEnd returns the source byte offset immediately after the current line's newline, or never on the final line.
func (p *blockParser) lineEnd() int {
	if p.last {
		return never
	}
	return p.lineStart + len(p.line) + 1
}

// findNext locates the next non-space, non-tab byte and updates next, indent, and blank.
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

// skipToNext advances offset and column to the position computed by findNext.
func (p *blockParser) skipToNext() {
	p.offset, p.column, p.inTab = p.next, p.column+p.indent, false
	p.indent = 0
}

// skipColumns advances by up to count visual columns over tabs and single-column ASCII characters.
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

// rest returns the unconsumed suffix of the current line, expanding any partially consumed tab into spaces.
func (p *blockParser) rest() string {
	if p.inTab {
		return strings.Repeat(" ", tabWidth-p.column%tabWidth) + p.line[p.offset+1:]
	}
	return p.line[p.offset:]
}

func isSpaceOrTab(b byte) bool { return b == ' ' || b == '\t' }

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
		p.addText(tip) // Lazy continuation of an open paragraph.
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

// continues reports whether the current line continues open block n and whether it fully consumes the line.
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
		// Other block starters take precedence over table rows; row parsing runs after start().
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

// add closes incompatible open blocks, attaches n to the innermost container, and pushes n onto p.open.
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

// closeTo closes all open blocks deeper than depth, from innermost to outermost.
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

// dropEmpty removes empty children (such as link-definition-only paragraphs) and updates n.end.
// The root document node is never closed, so it retains empty nodes for their link definitions.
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

// isLoose reports whether any two list items, or any two blocks within an item, are separated by a blank line.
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

// takeDefinitions extracts leading link reference definitions from paragraph n and attaches them to the current top-level block.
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

// finishTail adjusts the innermost open block at the end of streaming input.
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
