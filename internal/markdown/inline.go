package markdown

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// builder converts parsed block nodes into immutable [Block] trees and parses their inline content.
type builder struct {
	links map[string]*Link
	uses  map[string]*Link // Normalized labels looked up during inline parsing and their resolved links.
}

// block converts node n into a [Block], or returns nil if n produces no visible content.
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

// takeTask strips a leading GFM task list checkbox from paragraph and returns its [Task] state.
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

// Inline style indices into piece.opens and piece.closes.
const (
	emphasis = iota
	strong
	strikethrough
	styleCount
)

// piece is a tokenized inline fragment whose styles and links are resolved after scanning completes.
type piece struct {
	kind   InlineKind
	text   string
	closes [styleCount]int32 // Style nesting counts closed before this piece.
	opens  [styleCount]int32 // Style nesting counts opened after this piece.
	link   *Link             // Link opened after this piece, or target for an [Image] piece.
	end    int               // Index of the closing piece for link or image, or 0 if none.
}

// delimiter tracks a run of emphasis or strikethrough markers (*, _, ~) in the delimiter stack.
type delimiter struct {
	char      byte
	piece     int
	length    int // Original run length.
	left      int // Remaining unmatched marker count.
	canOpen   bool
	canClose  bool
	afterWord bool
	prev      int // Previous active delimiter index in the doubly linked list, or -1.
	next      int // Next active delimiter index in the doubly linked list, or -1.
}

// bracket tracks an unclosed '[' or '![' delimiter on the bracket stack.
type bracket struct {
	piece      int
	start      int // Source byte offset immediately after the opening bracket.
	delimiter  int // Top delimiter index when this bracket opened, or -1.
	image      bool
	inactive   bool // True if an inner link already closed, preventing nested links.
	hasBracket bool // True if a nested bracket appeared inside this one.
}

type inlineParser struct {
	*builder
	src        string
	unfinished bool // True when parsing streaming input that may have more text coming.
	pos        int
	pieces     []piece
	delimiters []delimiter
	last       int  // Tail index of the active delimiter list, or -1.
	trailing   int  // 1-based piece index of a trailing delimiter run in unfinished text, or 0.
	startsWord bool // True if whitespace precedes the trailing delimiter run.
	brackets   []bracket
	ticks      tickIndex
	missing    [htmlAnyTag + 1]bool // HTML construct kinds already known to lack a closing delimiter in src.
}

// content parses inline Markdown (styles, code spans, links, and images) from src.
// When unfinished is true, unclosed constructs at the end of src are closed speculatively.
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

// readText consumes a plain text span, starting with size already-verified plain bytes.
func (p *inlineParser) readText(size int) {
	i := p.pos + size
	for i < len(p.src) && !p.isSpecial(i) {
		i++
	}
	p.add(Text, p.src[p.pos:i])
	p.pos = i
}

// isSpecial reports whether p.src[i] can begin a non-plain inline construct.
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

// scanHTML returns the byte length of an inline HTML construct at the start of s, or 0.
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

// closeLink converts the pieces after open into a link or image pointing to link.
func (p *inlineParser) closeLink(open bracket, link *Link) {
	end := p.add(Text, "")
	first := &p.pieces[open.piece]
	first.text, first.link, first.end = "", link, end
	if open.image {
		first.kind = Image
	}
}

// readTarget parses an inline or reference link target immediately after a closing ']', returning nil if none matches.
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

// looksLikeLink reports whether an incomplete bracket in streaming mode looks like a link
// rather than a footnote, citation number, or array index.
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

// finishBrackets speculatively closes the outermost active streaming bracket that looks like a link or image.
func (p *inlineParser) finishBrackets() {
	for _, open := range p.brackets {
		if !open.inactive && p.looksLikeLink(open) {
			p.closeLink(open, &Link{})
			return
		}
	}
}

// readDelimiter scans a run of emphasis or strikethrough markers (*, _, ~) and records its flanking rules.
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

	// Compute CommonMark left/right-flanking rules, relaxing punctuation checks adjacent to
	// East Asian scripts that do not separate words with spaces.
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

// isEastAsian reports whether r belongs to a CJK script or CJK/fullwidth punctuation block.
func isEastAsian(r rune) bool {
	return r >= 0x1100 && (r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef ||
		unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo))
}

// pairDelimiters matches closing and opening emphasis/strikethrough delimiters above bottom,
// leaving only potential openers in the active list.
func (p *inlineParser) pairDelimiters(bottom int) {
	if p.last <= bottom {
		return
	}
	i := p.last
	for p.delimiters[i].prev > bottom {
		i = p.delimiters[i].prev
	}
	// Track the furthest failed search position per closer key to keep matching linear.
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
		opener.next, closer.prev = i, open // Drop unmatched delimiters inside the paired span.
		used := min(opener.left, closer.left, 2)
		p.applyStyle(opener, closer.piece, used)
		p.shorten(open, used)
		p.shorten(i, used)
		if closer.left == 0 {
			i = closer.next
		}
	}
}

// pairsWith reports whether opener d can match closer under CommonMark and GFM rules.
func (d *delimiter) pairsWith(closer *delimiter) bool {
	if d.char != closer.char || !d.canOpen {
		return false
	}
	if d.char == '~' {
		return d.length == closer.length
	}
	// CommonMark multiple-of-3 rule: prevent interior runs (like the '*' in "**a*b**") from matching outer runs.
	return !closer.canOpen && !d.canClose || closer.length%3 == 0 || (d.length+closer.length)%3 != 0
}

const floorCount = 3 * 2 * 3

// floorKey maps the closer properties inspected by [delimiter.pairsWith] to a floor table index.
func (d *delimiter) floorKey() int {
	key := strings.IndexByte("*_~", d.char) * 2
	if d.canOpen {
		key++
	}
	return key*3 + d.length%3
}

// applyStyle marks the pieces between d and end with the style corresponding to d.char and used markers.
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

// shorten consumes used markers from delimiter i and unlinks it when none remain.
func (p *inlineParser) shorten(i, used int) {
	d := &p.delimiters[i]
	d.left -= used
	p.pieces[d.piece].text = p.pieces[d.piece].text[:d.left]
	if d.left == 0 {
		p.remove(i)
	}
}

// remove unlinks delimiter i from the active delimiter list.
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

// removeAfter truncates the active delimiter list after index bottom.
func (p *inlineParser) removeAfter(bottom int) {
	p.last = bottom
	if bottom >= 0 {
		p.delimiters[bottom].next = -1
	}
}

// finishDelimiters speculatively closes open styles at the end of streaming text.
// A trailing delimiter run either starts closing the innermost matching opener or begins a new style.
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
			continue // Avoid styling literal markers like "~5" or "3*4".
		}
		p.applyStyle(d, end, d.left)
		p.pieces[d.piece].text = ""
	}
}
