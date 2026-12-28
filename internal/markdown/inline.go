package markdown

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// builder makes blocks of nodes.
type builder struct {
	links map[string]*Link
	uses  map[string]*Link // The labels that were looked up, and what was found for them.
}

// block returns the block for n, or nil if there is nothing to show.
func (b *builder) block(n *node) *Block {
	if n.empty {
		return nil
	}
	blk := &Block{Kind: n.kind}
	switch n.kind {
	case Paragraph:
		blk.Text = b.content(strings.TrimRight(strings.Join(n.lines, "\n"), " \t"), n.tail)
		if len(blk.Text) == 0 {
			return nil
		}
	case Heading:
		blk.Level = n.level
		blk.Text = b.content(strings.TrimRight(strings.Join(n.lines, "\n"), " \t"), n.tail)
	case CodeBlock, HTMLBlock:
		blk.Code = strings.Join(n.lines, "\n")
		blk.Info = n.info
		if words := strings.Fields(n.info); len(words) > 0 {
			blk.Language = words[0]
		}
	case List:
		blk.Ordered, blk.Start, blk.Delimiter, blk.Loose = n.ordered, n.number, n.delimiter, n.loose
	case Item:
		if len(n.children) > 0 && n.children[0].kind == Paragraph {
			blk.Task = takeTask(n.children[0])
		}
	case Table:
		blk.Align = n.align
		blk.Rows = make([][]Content, 0, len(n.rows)-1)
		for i, row := range n.rows {
			cells := make([]Content, len(n.align))
			for c, text := range row {
				cells[c] = b.content(text, i == len(n.rows)-1 && c == n.openCell)
			}
			if i == 0 {
				blk.Header = cells
			} else {
				blk.Rows = append(blk.Rows, cells)
			}
		}
	}
	for _, child := range n.children {
		if c := b.block(child); c != nil {
			blk.Children = append(blk.Children, c)
		}
	}
	return blk
}

// takeTask takes the checkbox that the first paragraph of an item starts with out of it.
func takeTask(paragraph *node) Task {
	first := paragraph.lines[0]
	if paragraph.tail && len(paragraph.lines) == 1 && (first == "[" || first == "[ " || first == "[x" || first == "[X") {
		paragraph.lines[0] = ""
		if first == "[" {
			return NoTask
		}
		first += "]"
	}
	if len(first) < 3 || first[0] != '[' || first[2] != ']' || len(first) > 3 && !isSpaceOrTab(first[3]) {
		return NoTask
	}
	task := Done
	switch first[1] {
	case ' ', '\t':
		task = Todo
	case 'x', 'X':
	default:
		return NoTask
	}
	if rest := strings.TrimLeft(paragraph.lines[0][min(3, len(paragraph.lines[0])):], " \t"); rest != "" {
		paragraph.lines[0] = rest
	} else {
		paragraph.lines = paragraph.lines[1:]
	}
	return task
}

func (b *builder) lookup(label string) *Link {
	if label = normalizeLabel(label); label == "" {
		return nil
	}
	link := b.links[label]
	if b.uses == nil {
		b.uses = make(map[string]*Link)
	}
	b.uses[label] = link
	return link
}

// The styles that text can have, as an index.
const (
	emphasis = iota
	strong
	strikethrough
	styleCount
)

// piece is a part of the text whose style is known once all of the text has been read.
type piece struct {
	kind   InlineKind
	text   string
	closes [styleCount]int32 // Styles that end before the piece,
	opens  [styleCount]int32 // and that start after it.
	link   *Link             // The link that starts after the piece, or the image that it is,
	end    int               // and the piece that ends it. It is 0 if there is none.
}

// delimiter is a run of characters that can start or end a style.
type delimiter struct {
	char      byte
	piece     int
	length    int // How long it was,
	left      int // and how much of it stands for nothing yet.
	canOpen   bool
	canClose  bool
	afterWord bool
	prev      int // The delimiter before it that is still in the list, or -1.
	next      int // The one after it, or -1.
}

// bracket is an opening bracket that has not been closed.
type bracket struct {
	piece      int
	start      int // Offset of what is in it.
	delimiter  int // The last delimiter before it, or -1.
	image      bool
	inactive   bool // It is around a link, so it cannot be one.
	hasBracket bool // There is a bracket in it.
}

type inlineParser struct {
	*builder
	src        string
	unfinished bool // More text is going to follow.
	pos        int
	pieces     []piece
	delimiters []delimiter
	last       int  // The last delimiter in the list, or -1.
	trailing   int  // Index after the piece that is a delimiter at the end of unfinished text, or 0,
	startsWord bool // and whether there is space before it.
	brackets   []bracket
	ticks      tickIndex
	missing    [htmlAnyTag + 1]bool // HTML that has no end from here on.
}

// content reads text with styles, links and images. If it is unfinished, what is open at its end is closed.
func (b *builder) content(src string, unfinished bool) Content {
	if src == "" {
		return nil
	}
	p := inlineParser{builder: b, src: src, unfinished: unfinished, last: -1, ticks: tickIndex{text: src}}
	for p.pos < len(src) {
		p.read()
	}
	if unfinished {
		p.finishBrackets()
	}
	p.pairDelimiters(-1)
	if unfinished {
		p.finishDelimiters()
	}
	return p.collect()
}

func (p *inlineParser) add(kind InlineKind, text string) int {
	p.pieces = append(p.pieces, piece{kind: kind, text: text})
	return len(p.pieces) - 1
}

// read reads the next piece.
func (p *inlineParser) read() {
	s := p.src[p.pos:]
	switch s[0] {
	case '\\':
		p.readEscape(s)
	case '`':
		p.readCode(s)
	case '*', '_', '~':
		p.readDelimiter(s)
	case '[':
		p.openBracket(1, false)
	case '!':
		if strings.HasPrefix(s, "![") {
			p.openBracket(2, true)
		} else {
			p.readText(1)
		}
	case ']':
		p.closeBracket()
	case '<':
		p.readAngle(s)
	case '&':
		if text, size := parseReference(s); size > 0 {
			p.add(Text, text)
			p.pos += size
		} else {
			p.readText(1)
		}
	case '\n':
		p.readBreak()
	default:
		if !p.readBareLink() {
			p.readText(1)
		}
	}
}

// readText reads plain text, of which the first size bytes are known to be that.
func (p *inlineParser) readText(size int) {
	i := p.pos + size
	for i < len(p.src) && !p.isSpecial(i) {
		i++
	}
	p.add(Text, p.src[p.pos:i])
	p.pos = i
}

// isSpecial reports whether something other than plain text can start at i.
func (p *inlineParser) isSpecial(i int) bool {
	switch p.src[i] {
	case '\\', '`', '*', '_', '~', '[', ']', '!', '<', '&', '\n':
		return true
	case 'h', 'H', 'w', 'W', 'f', 'F':
		return !isLetter(p.src[i-1]) && !isDigit(p.src[i-1])
	}
	return false
}

func (p *inlineParser) readEscape(s string) {
	switch {
	case len(s) == 1:
		if !p.unfinished {
			p.add(Text, s)
		}
		p.pos++
	case s[1] == '\n':
		p.add(HardBreak, "\n")
		p.pos = skipSpace(p.src, p.pos+1)
	case isPunctuation(s[1]):
		p.add(Text, s[1:2])
		p.pos += 2
	default:
		p.readText(1)
	}
}

func (p *inlineParser) readBreak() {
	kind, text := SoftBreak, " "
	if n := len(p.pieces); n > 0 && p.pieces[n-1].kind == Text {
		before := &p.pieces[n-1]
		if strings.HasSuffix(before.text, "  ") && strings.HasSuffix(p.src[:p.pos], "  ") {
			kind, text = HardBreak, "\n"
		}
		if strings.HasSuffix(p.src[:p.pos], " ") || strings.HasSuffix(p.src[:p.pos], "\t") {
			before.text = strings.TrimRight(before.text, " \t")
		}
	}
	p.add(kind, text)
	p.pos = skipSpace(p.src, p.pos)
}

func (p *inlineParser) readCode(s string) {
	length := runLength(s)
	start := p.pos + length
	end := p.ticks.find(start, length)
	text := ""
	switch {
	case end >= 0:
		text = p.src[start:end]
		p.pos = end + length
	case p.unfinished && length < 3:
		text = p.src[start:]
		if length == 2 {
			text = strings.TrimSuffix(text, "`")
		}
		p.pos = len(p.src)
	default:
		p.add(Text, s[:length])
		p.pos = start
		return
	}
	text = strings.ReplaceAll(text, "\n", " ")
	if len(text) > 1 && text[0] == ' ' && text[len(text)-1] == ' ' && strings.Trim(text, " ") != "" {
		text = text[1 : len(text)-1]
	}
	p.add(CodeSpan, text)
}

func (p *inlineParser) readAngle(s string) {
	if text, address, size := scanAngleLink(s); size > 0 {
		p.addLink(text, address)
		p.pos += size
		return
	}
	if size := p.scanHTML(s); size > 0 {
		p.add(HTMLTag, s[:size])
		p.pos += size
		return
	}
	isStarted := func(scheme string) bool { return strings.HasPrefix(s[1:], scheme) }
	if p.unfinished && slices.ContainsFunc(bareSchemes[:], isStarted) && !strings.ContainsAny(s[1:], " \t\n<>") {
		p.addLink(s[1:], "")
		p.pos = len(p.src)
		return
	}
	p.readText(1)
}

func (p *inlineParser) addLink(text, address string) {
	i := p.add(Text, "")
	p.add(Text, text)
	p.pieces[i].link = newLink(address, "")
	p.pieces[i].end = p.add(Text, "")
}

// scanHTML returns the length of the tag, comment or other markup that s starts with, or 0.
func (p *inlineParser) scanHTML(s string) int {
	upTo := func(kind htmlKind, from int, end string) int {
		if p.missing[kind] {
			return 0
		}
		i := strings.Index(s[from:], end)
		if i < 0 {
			p.missing[kind] = true
			return 0
		}
		return from + i + len(end)
	}
	switch {
	case strings.HasPrefix(s, "<!-->"):
		return len("<!-->")
	case strings.HasPrefix(s, "<!--->"):
		return len("<!--->")
	case strings.HasPrefix(s, "<!--"):
		return upTo(htmlComment, len("<!--"), "-->")
	case strings.HasPrefix(s, "<?"):
		return upTo(htmlInstruction, len("<?"), "?>")
	case strings.HasPrefix(s, "<![CDATA["):
		return upTo(htmlCDATA, len("<![CDATA["), "]]>")
	case len(s) > 2 && s[1] == '!' && isLetter(s[2]):
		return upTo(htmlDeclaration, len("<!"), ">")
	}
	return scanTag(s)
}

func (p *inlineParser) readBareLink() bool {
	switch p.src[p.pos] {
	case 'h', 'H', 'w', 'W', 'f', 'F':
	default:
		return false
	}
	address, end := scanBareLink(p.src, p.pos, len(p.brackets) > 0)
	if end == 0 {
		return false
	}
	p.addLink(p.src[p.pos:end], address)
	p.pos = end
	return true
}

func (p *inlineParser) openBracket(size int, image bool) {
	if n := len(p.brackets); n > 0 {
		p.brackets[n-1].hasBracket = true
	}
	i := p.add(Text, p.src[p.pos:p.pos+size])
	p.pos += size
	p.brackets = append(p.brackets, bracket{piece: i, start: p.pos, delimiter: p.last, image: image})
}

func (p *inlineParser) closeBracket() {
	end := p.pos
	p.pos++
	if len(p.brackets) == 0 {
		p.add(Text, "]")
		return
	}
	open := p.brackets[len(p.brackets)-1]
	p.brackets = p.brackets[:len(p.brackets)-1]
	if open.inactive {
		p.add(Text, "]")
		return
	}
	link := p.readTarget(open, p.src[open.start:end])
	if link == nil {
		p.add(Text, "]")
		return
	}
	p.closeLink(open, link)
	p.pairDelimiters(open.delimiter)
	p.removeAfter(open.delimiter)
	if open.image {
		return
	}
	for i := len(p.brackets) - 1; i >= 0 && !p.brackets[i].inactive; i-- {
		if !p.brackets[i].image {
			p.brackets[i].inactive = true
		}
	}
}

// closeLink makes a link or image of all that follows the bracket.
func (p *inlineParser) closeLink(open bracket, link *Link) {
	end := p.add(Text, "")
	first := &p.pieces[open.piece]
	first.text, first.link, first.end = "", link, end
	if open.image {
		first.kind = Image
	}
}

// readTarget reads where the link leads whose text has just ended. It returns nil if it is not a link.
func (p *inlineParser) readTarget(open bracket, text string) *Link {
	after := p.src[p.pos:]
	canFollow := p.unfinished && p.looksLikeLink(open)
	if after == "" && canFollow {
		if link := p.lookup(text); link != nil && !open.hasBracket {
			return link
		}
		return &Link{}
	}
	if strings.HasPrefix(after, "(") {
		link, end, ok := scanTarget(p.src, p.pos)
		if ok {
			p.pos = end
			return link
		}
		if p.unfinished && end == len(p.src) {
			p.pos = end
			return &Link{}
		}
	}
	size := scanLabel(after)
	label := text
	switch {
	case size > 2:
		label = after[1 : size-1]
	case open.hasBracket:
		return nil
	}
	if link := p.lookup(label); link != nil {
		p.pos += size
		return link
	}
	if canFollow && after[0] == '[' && size == 0 && !strings.ContainsAny(after[1:], "[]") {
		p.pos = len(p.src)
		return &Link{}
	}
	return nil
}

// looksLikeLink reports whether a bracket whose link is not there yet is likely to be one, and not a footnote, the
// number of a source or an index.
func (p *inlineParser) looksLikeLink(open bracket) bool {
	if open.image {
		return true
	}
	if at := open.start - 1; at > 0 && (isLetter(p.src[at-1]) || isDigit(p.src[at-1]) || p.src[at-1] == ']') {
		return false
	}
	text := p.src[open.start:]
	return text == "" || !isSpace(text[0]) && text[0] != '^' && text[0] != ']' && !isDigit(text[0])
}

// finishBrackets makes a link or image of the first bracket that is likely to become one.
func (p *inlineParser) finishBrackets() {
	for _, open := range p.brackets {
		if !open.inactive && p.looksLikeLink(open) {
			p.closeLink(open, &Link{})
			return
		}
	}
}

// readDelimiter reads a run of the characters that styles start and end with.
func (p *inlineParser) readDelimiter(s string) {
	length := runLength(s)
	before, _ := utf8.DecodeLastRuneInString(p.src[:p.pos])
	after, _ := utf8.DecodeRuneInString(s[length:])
	if p.pos == 0 {
		before = '\n'
	}
	if length == len(s) {
		after = '\n'
	}
	i := p.add(Text, s[:length])
	p.pos += length
	if s[0] == '~' && length > 2 {
		return
	}

	// A run opens what follows it if it stands directly before a word, and closes what is before it if it stands
	// directly after one. Languages without spaces between words have punctuation directly next to one, so there it
	// says nothing.
	beforeSpace, afterSpace := unicode.IsSpace(before), unicode.IsSpace(after)
	if p.unfinished && length == len(s) {
		p.trailing, p.startsWord = i+1, beforeSpace
		return
	}
	beforePunct, afterPunct := isPunctuationRune(before), isPunctuationRune(after)
	opens := !afterSpace && (!afterPunct || beforeSpace || beforePunct || isEastAsian(before))
	closes := !beforeSpace && (!beforePunct || afterSpace || afterPunct || isEastAsian(after))
	d := delimiter{
		char: s[0], piece: i, length: length, left: length, canOpen: opens, canClose: closes,
		afterWord: !beforeSpace && !beforePunct, prev: p.last, next: -1,
	}
	if s[0] == '_' {
		d.canOpen = opens && (!closes || beforePunct)
		d.canClose = closes && (!opens || afterPunct)
	}
	if p.last >= 0 {
		p.delimiters[p.last].next = len(p.delimiters)
	}
	p.last = len(p.delimiters)
	p.delimiters = append(p.delimiters, d)
}

func isPunctuationRune(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// isEastAsian reports whether r is of a script that is written without spaces, or with punctuation that takes their
// place.
func isEastAsian(r rune) bool {
	return r >= 0x1100 && (r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef ||
		unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo))
}

// pairDelimiters matches the delimiters after the one at bottom that end a style with those that start it. Only those
// that can still start one are left in the list.
func (p *inlineParser) pairDelimiters(bottom int) {
	if p.last <= bottom {
		return
	}
	i := p.last
	for p.delimiters[i].prev > bottom {
		i = p.delimiters[i].prev
	}
	// Where the search for the start of a style can stop, since what is before that has been searched in vain.
	var floor [floorCount]int
	for k := range floor {
		floor[k] = bottom
	}
	for i >= 0 {
		closer := &p.delimiters[i]
		if !closer.canClose {
			i = closer.next
			continue
		}
		key := closer.floorKey()
		open := closer.prev
		for open > floor[key] && !p.delimiters[open].pairsWith(closer) {
			open = p.delimiters[open].prev
		}
		if open <= floor[key] {
			floor[key] = closer.prev
			next := closer.next
			if !closer.canOpen {
				p.remove(i)
			}
			i = next
			continue
		}
		opener := &p.delimiters[open]
		opener.next, closer.prev = i, open // What is between them pairs with nothing.
		used := min(opener.left, closer.left, 2)
		p.applyStyle(opener, closer.piece, used)
		p.shorten(open, used)
		p.shorten(i, used)
		if closer.left == 0 {
			i = closer.next
		}
	}
}

// pairsWith reports whether d can start the style that closer ends.
func (d *delimiter) pairsWith(closer *delimiter) bool {
	if d.char != closer.char || !d.canOpen {
		return false
	}
	if d.char == '~' {
		return d.length == closer.length
	}
	// Otherwise the middle of **a*b** would end the first half.
	return !closer.canOpen && !d.canClose || closer.length%3 == 0 || (d.length+closer.length)%3 != 0
}

const floorCount = 3 * 2 * 3

// floorKey returns the index of what [delimiter.pairsWith] depends on for a closer.
func (d *delimiter) floorKey() int {
	key := strings.IndexByte("*_~", d.char) * 2
	if d.canOpen {
		key++
	}
	return key*3 + d.length%3
}

// applyStyle styles what is between d and the piece at end, by the number of characters that both used.
func (p *inlineParser) applyStyle(d *delimiter, end, used int) {
	apply := func(style int) {
		p.pieces[d.piece].opens[style]++
		p.pieces[end].closes[style]++
	}
	if d.char == '~' {
		apply(strikethrough)
		return
	}
	if used != 2 {
		apply(emphasis)
	}
	if used >= 2 {
		apply(strong)
	}
}

// shorten takes used characters off the delimiter at i, and removes it from the list if there are none left.
func (p *inlineParser) shorten(i, used int) {
	d := &p.delimiters[i]
	d.left -= used
	p.pieces[d.piece].text = p.pieces[d.piece].text[:d.left]
	if d.left == 0 {
		p.remove(i)
	}
}

// remove takes the delimiter at i out of the list.
func (p *inlineParser) remove(i int) {
	d := p.delimiters[i]
	if d.prev >= 0 {
		p.delimiters[d.prev].next = d.next
	}
	if d.next >= 0 {
		p.delimiters[d.next].prev = d.prev
	} else {
		p.last = d.prev
	}
}

// removeAfter takes all delimiters after the one at bottom out of the list.
func (p *inlineParser) removeAfter(bottom int) {
	p.last = bottom
	if bottom >= 0 {
		p.delimiters[bottom].next = -1
	}
}

// finishDelimiters ends the styles that are open at the end of the text. The delimiter that the text ends in is some or
// all of what ends the innermost one that starts with the same character. If there is none, it is about to start one.
func (p *inlineParser) finishDelimiters() {
	end := p.add(Text, "")
	ended := -1
	if p.trailing > 0 {
		last := &p.pieces[p.trailing-1]
		for i := p.last; i >= 0 && ended < 0; i = p.delimiters[i].prev {
			if p.delimiters[i].char == last.text[0] {
				ended = i
			}
		}
		if ended >= 0 || p.startsWord {
			last.text = ""
		}
	}
	for i := p.last; i >= 0; i = p.delimiters[i].prev {
		d := &p.delimiters[i]
		if d.left > 3 || i != ended && d.left == 1 && (d.char == '~' || d.afterWord) {
			continue // Such as in "~5" or "3*4".
		}
		p.applyStyle(d, end, d.left)
		p.pieces[d.piece].text = ""
	}
}
