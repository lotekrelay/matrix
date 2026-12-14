package matrix

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkdownProps configures the declarative [Markdown] component.
type MarkdownProps struct {
	Content         string
	BaseURL         string
	ShowLineNumbers bool
	ImageLoader     func(src string) *Framebuffer
	Style           Style
}

var markdownComp = Memo(func(c *Ctx, p MarkdownProps) Node {
	th := UseTheme(c)
	blocks := UseMemo(c, func() []mdBlock {
		return parseMarkdown(p.Content)
	}, p.Content)
	children := UseMemo(c, func() []Node {
		ctx := mdRenderCtx{
			th:              th,
			baseURL:         p.BaseURL,
			showLineNumbers: p.ShowLineNumbers,
			imageLoader:     p.ImageLoader,
		}
		return ctx.renderBlocks(blocks, 0, 0)
	}, blocks, th, p.BaseURL, p.ShowLineNumbers, p.ImageLoader)

	st := NewStyle().WPct(100).Col().GapAll(1).Merge(p.Style)
	return Col(Props{Style: st}, children...)
})

// Markdown renders CommonMark and GitHub Flavored Markdown directly into native
// Matrix [Node] elements (headings, paragraphs with nested inline styles and OSC 8
// links, blockquotes, nested & task lists, dividers, CSS [Grid] tables, syntax-highlighted
// fenced code blocks, and images). It subscribes to [UseTheme] so live Dark/Light
// theme changes update automatically and works identically in static [RenderString].
func Markdown(props MarkdownProps) *Element {
	return markdownComp(props)
}

// --- Block AST & Parser ---

type mdBlockKind uint8

const (
	mdBlockParagraph mdBlockKind = iota
	mdBlockHeading
	mdBlockCode
	mdBlockQuote
	mdBlockList
	mdBlockHR
	mdBlockTable
)

type mdTaskState uint8

const (
	mdTaskNone mdTaskState = iota
	mdTaskUnchecked
	mdTaskChecked
)

type mdListItem struct {
	task     mdTaskState
	children []mdBlock
}

type mdBlock struct {
	kind     mdBlockKind
	level    int          // heading 1..6
	text     string       // paragraph or heading source
	lang     string       // code block language
	code     string       // code block body
	children []mdBlock    // blockquote nested blocks
	ordered  bool         // list
	start    int          // ordered list start number
	loose    bool         // list item spacing
	items    []mdListItem // list items
	headers  []string     // table headers
	aligns   []TextAlign  // table column alignments
	rows     [][]string   // table body rows
}

func parseMarkdown(src string) []mdBlock {
	norm := normalizeNewlines(src)
	if strings.TrimSpace(norm) == "" {
		return nil
	}
	lines := strings.Split(norm, "\n")
	var blocks []mdBlock

	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}

		// Fenced code block (``` or ~~~).
		if f, ok := parseCodeFence(lines[i]); ok {
			i++
			var codeLines []string
			for i < len(lines) {
				if isClosingFence(lines[i], f) {
					i++
					break
				}
				codeLines = append(codeLines, stripLeadingSpaces(lines[i], f.indent))
				i++
			}
			blocks = append(blocks, mdBlock{
				kind: mdBlockCode,
				lang: f.lang,
				code: strings.Join(codeLines, "\n"),
			})
			continue
		}

		// ATX heading (# .. ######).
		if lvl, text, ok := parseATXHeading(lines[i]); ok {
			blocks = append(blocks, mdBlock{kind: mdBlockHeading, level: lvl, text: text})
			i++
			continue
		}

		// Horizontal rule / thematic break (---, ***, ___).
		if isThematicBreak(lines[i]) {
			blocks = append(blocks, mdBlock{kind: mdBlockHR})
			i++
			continue
		}

		// Blockquote (> ...).
		if isBlockquoteLine(lines[i]) {
			var inner []string
			for i < len(lines) {
				if stripped, ok := stripBlockquotePrefix(lines[i]); ok {
					inner = append(inner, stripped)
					i++
					continue
				}
				if strings.TrimSpace(lines[i]) == "" || isBlockStarter(lines, i) {
					break
				}
				if len(inner) > 0 && strings.TrimSpace(inner[len(inner)-1]) != "" {
					inner = append(inner, strings.TrimSpace(lines[i]))
					i++
					continue
				}
				break
			}
			blocks = append(blocks, mdBlock{
				kind:     mdBlockQuote,
				children: parseMarkdown(strings.Join(inner, "\n")),
			})
			continue
		}

		// GFM Table (header + delimiter row).
		if tbl, next, ok := parseGFMTable(lines, i); ok {
			blocks = append(blocks, tbl)
			i = next
			continue
		}

		// Unordered / Ordered / Task List.
		if li, ok := parseListMarker(lines[i]); ok {
			blk, next := parseListBlock(lines, i, li)
			blocks = append(blocks, blk)
			i = next
			continue
		}

		// Indented code block (4+ leading spaces or leading tab).
		if leadingCols(lines[i]) >= 4 {
			var codeLines []string
			for i < len(lines) {
				if strings.TrimSpace(lines[i]) == "" {
					// Keep blank lines only if followed by another indented code line.
					j := i
					for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
						j++
					}
					if j < len(lines) && leadingCols(lines[j]) >= 4 {
						for i < j {
							codeLines = append(codeLines, "")
							i++
						}
						continue
					}
					break
				}
				if leadingCols(lines[i]) < 4 {
					break
				}
				codeLines = append(codeLines, stripLeadingCols(lines[i], 4))
				i++
			}
			blocks = append(blocks, mdBlock{
				kind: mdBlockCode,
				code: strings.Join(codeLines, "\n"),
			})
			continue
		}

		// Paragraph (or Setext heading if underlined by === or ---).
		var paraLines []string
		setextLevel := 0
		for i < len(lines) {
			if strings.TrimSpace(lines[i]) == "" {
				break
			}
			if len(paraLines) > 0 {
				if lvl := parseSetextUnderline(lines[i]); lvl > 0 {
					setextLevel = lvl
					i++
					break
				}
				if isBlockStarter(lines, i) {
					break
				}
			}
			paraLines = append(paraLines, lines[i])
			i++
		}
		joined := joinParagraphLines(paraLines)
		if setextLevel > 0 {
			blocks = append(blocks, mdBlock{kind: mdBlockHeading, level: setextLevel, text: joined})
		} else {
			blocks = append(blocks, mdBlock{kind: mdBlockParagraph, text: joined})
		}
	}

	return blocks
}

type mdFence struct {
	char   byte
	length int
	indent int
	lang   string
}

func parseCodeFence(line string) (mdFence, bool) {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) {
		return mdFence{}, false
	}
	ch := line[indent]
	if ch != '`' && ch != '~' {
		return mdFence{}, false
	}
	j := indent
	for j < len(line) && line[j] == ch {
		j++
	}
	length := j - indent
	if length < 3 {
		return mdFence{}, false
	}
	info := strings.TrimSpace(line[j:])
	if ch == '`' && strings.ContainsRune(info, '`') {
		return mdFence{}, false
	}
	lang := ""
	if fields := strings.Fields(info); len(fields) > 0 {
		lang = fields[0]
	}
	return mdFence{char: ch, length: length, indent: indent, lang: lang}, true
}

func isClosingFence(line string, open mdFence) bool {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) || line[indent] != open.char {
		return false
	}
	j := indent
	for j < len(line) && line[j] == open.char {
		j++
	}
	if j-indent < open.length {
		return false
	}
	return strings.TrimSpace(line[j:]) == ""
}

func parseATXHeading(line string) (int, string, bool) {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) || line[indent] != '#' {
		return 0, "", false
	}
	j := indent
	for j < len(line) && line[j] == '#' {
		j++
	}
	level := j - indent
	if level < 1 || level > 6 {
		return 0, "", false
	}
	if j < len(line) && line[j] != ' ' && line[j] != '\t' {
		return 0, "", false
	}
	text := strings.TrimSpace(line[j:])
	// Strip optional closing # sequence preceded by space/tab.
	if trimmed := strings.TrimRight(text, "#"); len(trimmed) < len(text) {
		if trimmed == "" || trimmed[len(trimmed)-1] == ' ' || trimmed[len(trimmed)-1] == '\t' {
			text = strings.TrimSpace(trimmed)
		}
	}
	return level, text, true
}

func parseSetextUnderline(line string) int {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) {
		return 0
	}
	trimmed := strings.TrimSpace(line[indent:])
	if len(trimmed) == 0 {
		return 0
	}
	ch := trimmed[0]
	if ch != '=' && ch != '-' {
		return 0
	}
	for i := 1; i < len(trimmed); i++ {
		if trimmed[i] != ch {
			return 0
		}
	}
	if ch == '=' {
		return 1
	}
	return 2
}

func isThematicBreak(line string) bool {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) {
		return false
	}
	var marker byte
	count := 0
	for i := indent; i < len(line); i++ {
		ch := line[i]
		if ch == ' ' || ch == '\t' {
			continue
		}
		if ch != '-' && ch != '*' && ch != '_' {
			return false
		}
		if marker == 0 {
			marker = ch
		} else if ch != marker {
			return false
		}
		count++
	}
	return count >= 3
}

func isBlockquoteLine(line string) bool {
	indent := leadingSpaces(line)
	return indent <= 3 && indent < len(line) && line[indent] == '>'
}

func stripBlockquotePrefix(line string) (string, bool) {
	indent := leadingSpaces(line)
	if indent > 3 || indent >= len(line) || line[indent] != '>' {
		return "", false
	}
	rest := strings.TrimPrefix(line[indent+1:], " ")
	return rest, true
}

func isBlockStarter(lines []string, i int) bool {
	line := lines[i]
	if _, ok := parseCodeFence(line); ok {
		return true
	}
	if _, _, ok := parseATXHeading(line); ok {
		return true
	}
	if isThematicBreak(line) {
		return true
	}
	if isBlockquoteLine(line) {
		return true
	}
	if _, ok := parseListMarker(line); ok {
		return true
	}
	if _, _, ok := parseGFMTable(lines, i); ok {
		return true
	}
	return false
}

type listMarkerInfo struct {
	ordered       bool
	delim         byte
	number        int
	markerIndent  int
	contentIndent int
	rest          string
}

func parseListMarker(line string) (listMarkerInfo, bool) {
	cols, idx := leadingColsAndIndex(line)
	if cols > 3 || idx >= len(line) {
		return listMarkerInfo{}, false
	}
	ch := line[idx]
	if ch == '-' || ch == '*' || ch == '+' {
		if idx+1 == len(line) {
			return listMarkerInfo{
				delim:         ch,
				markerIndent:  cols,
				contentIndent: cols + 2,
			}, true
		}
		if line[idx+1] == ' ' || line[idx+1] == '\t' {
			spCols, restIdx := advanceWhitespaceCols(line, idx+1, cols+1)
			contentCol := cols + 1 + spCols
			if restIdx == len(line) {
				contentCol = cols + 2
			}
			return listMarkerInfo{
				delim:         ch,
				markerIndent:  cols,
				contentIndent: contentCol,
				rest:          line[restIdx:],
			}, true
		}
		return listMarkerInfo{}, false
	}

	if isDigit(ch) {
		j := idx
		for j < len(line) && isDigit(line[j]) && j-idx < 9 {
			j++
		}
		if j < len(line) && (line[j] == '.' || line[j] == ')') {
			delim := line[j]
			num, err := strconv.Atoi(line[idx:j])
			if err != nil {
				return listMarkerInfo{}, false
			}
			after := j + 1
			markerLen := after - idx
			if after == len(line) {
				return listMarkerInfo{
					ordered:       true,
					delim:         delim,
					number:        num,
					markerIndent:  cols,
					contentIndent: cols + markerLen + 1,
				}, true
			}
			if line[after] == ' ' || line[after] == '\t' {
				spCols, restIdx := advanceWhitespaceCols(line, after, cols+markerLen)
				contentCol := cols + markerLen + spCols
				if restIdx == len(line) {
					contentCol = cols + markerLen + 1
				}
				return listMarkerInfo{
					ordered:       true,
					delim:         delim,
					number:        num,
					markerIndent:  cols,
					contentIndent: contentCol,
					rest:          line[restIdx:],
				}, true
			}
		}
	}
	return listMarkerInfo{}, false
}

func parseListBlock(lines []string, i int, first listMarkerInfo) (mdBlock, int) {
	blk := mdBlock{
		kind:    mdBlockList,
		ordered: first.ordered,
		start:   first.number,
	}
	if !blk.ordered {
		blk.start = 1
	}

	cur := first
	for {
		itemLines := []string{cur.rest}
		i++
		hadBlankAfter := false

		for i < len(lines) {
			if strings.TrimSpace(lines[i]) == "" {
				// Look ahead past blank lines to see if this item or list continues.
				j := i
				for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
					j++
				}
				if j >= len(lines) {
					i = j
					break
				}
				nextCols := leadingCols(lines[j])
				if nextCols >= cur.contentIndent {
					for i < j {
						itemLines = append(itemLines, "")
						i++
					}
					blk.loose = true
					continue
				}
				if next, ok := parseListMarker(lines[j]); ok && next.ordered == blk.ordered && next.delim == first.delim && next.markerIndent <= first.markerIndent+1 {
					if next.markerIndent > cur.markerIndent {
						for i < j {
							itemLines = append(itemLines, "")
							i++
						}
						blk.loose = true
						continue
					}
					hadBlankAfter = true
					i = j
					break
				}
				if next, ok := parseListMarker(lines[j]); ok && next.markerIndent > cur.markerIndent {
					for i < j {
						itemLines = append(itemLines, "")
						i++
					}
					blk.loose = true
					continue
				}
				i = j
				break
			}

			lineCols := leadingCols(lines[i])
			if lineCols >= cur.contentIndent {
				itemLines = append(itemLines, stripLeadingCols(lines[i], cur.contentIndent))
				i++
				continue
			}

			// Nested sub-list indented strictly deeper than parent marker (e.g. 2 spaces under "1. ").
			if next, ok := parseListMarker(lines[i]); ok {
				if next.markerIndent > cur.markerIndent {
					strip := min(lineCols, cur.contentIndent)
					itemLines = append(itemLines, stripLeadingCols(lines[i], strip))
					i++
					continue
				}
				break
			}

			if isThematicBreak(lines[i]) || isBlockStarter(lines, i) {
				break
			}

			// Lazy paragraph continuation.
			itemLines = append(itemLines, strings.TrimSpace(lines[i]))
			i++
		}

		// Detect GFM task list prefix on first line of item.
		task := mdTaskNone
		if len(itemLines) > 0 {
			switch {
			case strings.HasPrefix(itemLines[0], "[ ] "):
				task = mdTaskUnchecked
				itemLines[0] = itemLines[0][4:]
			case itemLines[0] == "[ ]":
				task = mdTaskUnchecked
				itemLines[0] = ""
			case strings.HasPrefix(itemLines[0], "[x] ") || strings.HasPrefix(itemLines[0], "[X] "):
				task = mdTaskChecked
				itemLines[0] = itemLines[0][4:]
			case itemLines[0] == "[x]" || itemLines[0] == "[X]":
				task = mdTaskChecked
				itemLines[0] = ""
			}
		}

		children := parseMarkdown(strings.Join(itemLines, "\n"))
		blk.items = append(blk.items, mdListItem{task: task, children: children})

		if i >= len(lines) || isThematicBreak(lines[i]) {
			break
		}
		next, ok := parseListMarker(lines[i])
		if !ok || next.ordered != blk.ordered || next.delim != first.delim || next.markerIndent > first.markerIndent+1 {
			break
		}
		if hadBlankAfter {
			blk.loose = true
		}
		cur = next
	}

	return blk, i
}

func parseGFMTable(lines []string, i int) (mdBlock, int, bool) {
	if i+1 >= len(lines) {
		return mdBlock{}, i, false
	}
	if !strings.ContainsRune(lines[i], '|') {
		return mdBlock{}, i, false
	}
	aligns, ok := parseTableDelimiter(lines[i+1])
	if !ok || len(aligns) == 0 {
		return mdBlock{}, i, false
	}
	headers := splitTableRow(lines[i])
	if len(headers) != len(aligns) {
		return mdBlock{}, i, false
	}

	var rows [][]string
	j := i + 2
	for j < len(lines) {
		if strings.TrimSpace(lines[j]) == "" {
			break
		}
		if _, ok := parseCodeFence(lines[j]); ok {
			break
		}
		if _, _, ok := parseATXHeading(lines[j]); ok {
			break
		}
		if isThematicBreak(lines[j]) || isBlockquoteLine(lines[j]) {
			break
		}
		if !strings.ContainsRune(lines[j], '|') {
			break
		}
		cells := splitTableRow(lines[j])
		norm := make([]string, len(aligns))
		for c := range norm {
			if c < len(cells) {
				norm[c] = cells[c]
			}
		}
		rows = append(rows, norm)
		j++
	}

	return mdBlock{
		kind:    mdBlockTable,
		headers: headers,
		aligns:  aligns,
		rows:    rows,
	}, j, true
}

func parseTableDelimiter(line string) ([]TextAlign, bool) {
	if !strings.ContainsRune(line, '-') {
		return nil, false
	}
	cells := splitTableRow(line)
	if len(cells) == 0 {
		return nil, false
	}
	aligns := make([]TextAlign, len(cells))
	for i, raw := range cells {
		c := strings.TrimSpace(raw)
		if len(c) == 0 {
			return nil, false
		}
		leftColon := c[0] == ':'
		rightColon := c[len(c)-1] == ':'
		inner := c
		if leftColon {
			inner = inner[1:]
		}
		if rightColon && len(inner) > 0 {
			inner = inner[:len(inner)-1]
		}
		if len(inner) == 0 {
			return nil, false
		}
		for k := 0; k < len(inner); k++ {
			if inner[k] != '-' {
				return nil, false
			}
		}
		switch {
		case leftColon && rightColon:
			aligns[i] = TextCenter
		case rightColon:
			aligns[i] = TextRight
		default:
			aligns[i] = TextLeft
		}
	}
	return aligns, true
}

func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	if s == "" {
		return nil
	}
	s = strings.TrimPrefix(s, "|")
	if strings.HasSuffix(s, "|") && !isEscapedAt(s, len(s)-1) {
		s = s[:len(s)-1]
	}

	var cells []string
	var cur strings.Builder
	inCode := false
	codeTicks := 0

	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '|' && !inCode {
			cur.WriteByte('|')
			i += 2
			continue
		}
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			run := j - i
			if !inCode {
				inCode = true
				codeTicks = run
			} else if run == codeTicks {
				inCode = false
				codeTicks = 0
			}
			cur.WriteString(s[i:j])
			i = j
			continue
		}
		if s[i] == '|' && !inCode {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			i++
			continue
		}
		cur.WriteByte(s[i])
		i++
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func isEscapedAt(s string, idx int) bool {
	bs := 0
	for j := idx - 1; j >= 0 && s[j] == '\\'; j-- {
		bs++
	}
	return bs%2 == 1
}

func joinParagraphLines(lines []string) string {
	var sb strings.Builder
	for i, raw := range lines {
		line := strings.TrimLeft(raw, " \t")
		if i > 0 {
			prev := lines[i-1]
			switch {
			case strings.HasSuffix(prev, "  "):
				sb.WriteByte('\n')
			case strings.HasSuffix(prev, "\\") && !isEscapedAt(prev, len(prev)-1):
				sb.WriteByte('\n')
			default:
				sb.WriteByte(' ')
			}
		}
		trimmed := strings.TrimRight(line, " \t")
		if i+1 < len(lines) && strings.HasSuffix(line, "\\") && !isEscapedAt(line, len(line)-1) {
			trimmed = trimmed[:len(trimmed)-1]
		}
		sb.WriteString(trimmed)
	}
	return sb.String()
}

func leadingSpaces(s string) int {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

func leadingCols(s string) int {
	cols, _ := leadingColsAndIndex(s)
	return cols
}

func leadingColsAndIndex(s string) (int, int) {
	cols := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			cols++
		case '\t':
			cols += textTabWidth - cols%textTabWidth
		default:
			return cols, i
		}
	}
	return cols, len(s)
}

func advanceWhitespaceCols(s string, idx, startCol int) (int, int) {
	col := startCol
	i := idx
	for i < len(s) {
		switch s[i] {
		case ' ':
			col++
			i++
		case '\t':
			col += textTabWidth - col%textTabWidth
			i++
		default:
			return col - startCol, i
		}
	}
	return col - startCol, i
}

func stripLeadingSpaces(s string, maxSpaces int) string {
	i := 0
	for i < len(s) && i < maxSpaces && s[i] == ' ' {
		i++
	}
	return s[i:]
}

func stripLeadingCols(s string, maxCols int) string {
	cols := 0
	i := 0
	for i < len(s) && cols < maxCols {
		switch s[i] {
		case ' ':
			cols++
			i++
		case '\t':
			step := textTabWidth - cols%textTabWidth
			if cols+step > maxCols {
				rem := cols + step - maxCols
				return strings.Repeat(" ", rem) + s[i+1:]
			}
			cols += step
			i++
		default:
			return s[i:]
		}
	}
	return s[i:]
}

// --- Inline Parser ---

type mdInlineKind uint8

const (
	mdInlineSpan mdInlineKind = iota
	mdInlineImage
)

type mdInline struct {
	kind  mdInlineKind
	span  Span
	alt   string
	src   string
	style Style
}

func parseInline(src string, base Style, th Theme, baseURL string) []mdInline {
	var out []mdInline
	appendInlineSpan := func(text string, st Style) {
		if text == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].kind == mdInlineSpan && out[n-1].span.Style.Equal(st) {
			out[n-1].span.Text += text
			return
		}
		out = append(out, mdInline{kind: mdInlineSpan, span: Span{Text: text, Style: st}})
	}

	codeFG := Mix(th.Primary, th.Success, 0.45)
	codeStyle := NewStyle().FGColor(codeFG).BGColor(th.BGInset)

	var walk func(s string, cur Style)
	walk = func(s string, cur Style) {
		n := len(s)
		for i := 0; i < n; {
			ch := s[i]

			// Backslash escape for ASCII punctuation.
			if ch == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
				appendInlineSpan(s[i+1:i+2], cur)
				i += 2
				continue
			}

			// Inline code span (multi-backtick CommonMark rule).
			if ch == '`' {
				j := i
				for j < n && s[j] == '`' {
					j++
				}
				ticks := j - i
				if closeStart, closeEnd, ok := findClosingBackticks(s, j, ticks); ok {
					content := strings.ReplaceAll(s[j:closeStart], "\n", " ")
					if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.Trim(content, " ") != "" {
						content = content[1 : len(content)-1]
					}
					appendInlineSpan(content, cur.Merge(codeStyle))
					i = closeEnd
					continue
				}
				appendInlineSpan(s[i:j], cur)
				i = j
				continue
			}

			// Inline image: ![alt](src).
			if ch == '!' && i+1 < n && s[i+1] == '[' {
				if alt, dest, end, ok := parseLinkOrImage(s, i+1); ok {
					out = append(out, mdInline{
						kind:  mdInlineImage,
						alt:   unescapeMarkdown(alt),
						src:   dest,
						style: cur,
					})
					i = end
					continue
				}
				appendInlineSpan("!", cur)
				i++
				continue
			}

			// Inline link: [label](url).
			if ch == '[' && cur.LinkURL == "" {
				if label, dest, end, ok := parseLinkOrImage(s, i); ok {
					resolved := resolveMarkdownURL(baseURL, dest)
					linkSt := cur.Merge(NewStyle().FGColor(th.Primary).Underline().Link(resolved))
					walk(label, linkSt)
					i = end
					continue
				}
			}

			// Angle-bracket autolink: <https://...> or <mailto:...>.
			if ch == '<' && cur.LinkURL == "" {
				if display, href, end, ok := parseAngleAutolink(s, i); ok {
					linkSt := cur.Merge(NewStyle().FGColor(th.Primary).Underline().Link(href))
					appendInlineSpan(display, linkSt)
					i = end
					continue
				}
			}

			// GFM bare autolink: https://..., http://..., www....
			if (ch == 'h' || ch == 'w') && cur.LinkURL == "" && isAutolinkBoundary(s, i) {
				if display, href, end, ok := parseBareAutolink(s, i); ok {
					linkSt := cur.Merge(NewStyle().FGColor(th.Primary).Underline().Link(href))
					appendInlineSpan(display, linkSt)
					i = end
					continue
				}
			}

			// GFM strikethrough: ~~text~~.
			if ch == '~' && i+1 < n && s[i+1] == '~' && (i+2 < n && !isInlineSpace(s[i+2])) {
				if closeIdx, ok := findClosingDelim(s, i+2, "~~", false, false); ok {
					walk(s[i+2:closeIdx], cur.Merge(NewStyle().Strikethrough()))
					i = closeIdx + 2
					continue
				}
			}

			// Emphasis: ***, ___, **, __, *, _.
			if ch == '*' || ch == '_' {
				intrawordGuard := ch == '_'
				if !intrawordGuard || !isPrevWordRune(s, i) {
					run := 0
					for i+run < n && s[i+run] == ch {
						run++
					}
					if tryLen, closeIdx, ok := matchEmphasis(s, i, ch, run, intrawordGuard); ok {
						inner := s[i+tryLen : closeIdx]
						var em Style
						switch tryLen {
						case 3:
							em = NewStyle().Bold().Italic()
						case 2:
							em = NewStyle().Bold()
						default:
							em = NewStyle().Italic()
						}
						walk(inner, cur.Merge(em))
						i = closeIdx + tryLen
						continue
					}
					appendInlineSpan(s[i:i+run], cur)
					i += run
					continue
				}
			}

			_, sz := utf8.DecodeRuneInString(s[i:])
			appendInlineSpan(s[i:i+sz], cur)
			i += sz
		}
	}

	walk(src, base)
	return out
}

func matchEmphasis(s string, i int, ch byte, run int, intrawordGuard bool) (tryLen, closeIdx int, ok bool) {
	n := len(s)
	if run >= 3 && i+3 < n && !isInlineSpace(s[i+3]) {
		if c3, found := findClosingDelim(s, i+3, s[i:i+3], intrawordGuard, true); found {
			return 3, c3, true
		}
		// Handle nested openers like ***bold** and italic* or ***italic* and bold**:
		// pick whichever outer delimiter closes later so the inner span stays nested.
		c2, ok2 := findClosingDelim(s, i+2, s[i:i+2], intrawordGuard, true)
		c1, ok1 := findClosingDelim(s, i+1, s[i:i+1], intrawordGuard, true)
		switch {
		case ok1 && ok2:
			if c1 > c2 {
				return 1, c1, true
			}
			return 2, c2, true
		case ok2:
			return 2, c2, true
		case ok1:
			return 1, c1, true
		}
		return 0, 0, false
	}
	if run >= 2 && i+2 < n && !isInlineSpace(s[i+2]) {
		if c2, found := findClosingDelim(s, i+2, s[i:i+2], intrawordGuard, false); found {
			return 2, c2, true
		}
	}
	if i+1 < n && !isInlineSpace(s[i+1]) {
		if c1, found := findClosingDelim(s, i+1, s[i:i+1], intrawordGuard, true); found {
			return 1, c1, true
		}
	}
	return 0, 0, false
}

func findClosingDelim(s string, from int, delim string, intrawordGuard, exact bool) (int, bool) {
	n := len(s)
	dlen := len(delim)
	dch := delim[0]
	for i := from; i+dlen <= n; {
		if s[i] == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
			i += 2
			continue
		}
		if s[i] == '`' {
			j := i
			for j < n && s[j] == '`' {
				j++
			}
			if _, closeEnd, ok := findClosingBackticks(s, j, j-i); ok {
				i = closeEnd
				continue
			}
			i = j
			continue
		}
		if s[i] == dch {
			if exact {
				j := i
				for j < n && s[j] == dch {
					j++
				}
				if j-i == dlen && i > from && !isInlineSpace(s[i-1]) && (!intrawordGuard || !isNextWordRune(s, j)) {
					return i, true
				}
				i = j
				continue
			}
			if strings.HasPrefix(s[i:], delim) && i > from && !isInlineSpace(s[i-1]) && (!intrawordGuard || !isNextWordRune(s, i+dlen)) {
				return i, true
			}
		}
		i++
	}
	return 0, false
}

func isMarkdownEscapable(b byte) bool {
	return (b >= '!' && b <= '/') || (b >= ':' && b <= '@') || (b >= '[' && b <= '`') || (b >= '{' && b <= '~')
}

func unescapeMarkdown(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\\' && i+1 < len(s) && isMarkdownEscapable(s[i+1]) {
			sb.WriteByte(s[i+1])
			i += 2
			continue
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String()
}

func isInlineSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isPrevWordRune(s string, i int) bool {
	if i <= 0 {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isNextWordRune(s string, i int) bool {
	if i >= len(s) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func findClosingBackticks(s string, from, ticks int) (int, int, bool) {
	n := len(s)
	for i := from; i < n; {
		if s[i] != '`' {
			i++
			continue
		}
		j := i
		for j < n && s[j] == '`' {
			j++
		}
		if j-i == ticks {
			return i, j, true
		}
		i = j
	}
	return 0, 0, false
}

func parseLinkOrImage(s string, openBracket int) (label, dest string, end int, ok bool) {
	n := len(s)
	if openBracket >= n || s[openBracket] != '[' {
		return "", "", 0, false
	}
	depth := 1
	i := openBracket + 1
	for i < n && depth > 0 {
		if s[i] == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
			i += 2
			continue
		}
		if s[i] == '`' {
			j := i
			for j < n && s[j] == '`' {
				j++
			}
			if _, closeEnd, found := findClosingBackticks(s, j, j-i); found {
				i = closeEnd
				continue
			}
			i = j
			continue
		}
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				label = s[openBracket+1 : i]
			}
		}
		i++
	}
	if depth != 0 || i >= n || s[i] != '(' {
		return "", "", 0, false
	}
	i++ // skip '('
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= n {
		return "", "", 0, false
	}

	// Angle-bracketed destination: (<url>)
	if s[i] == '<' {
		i++
		start := i
		for i < n && s[i] != '>' && s[i] != '\n' {
			if s[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			i++
		}
		if i >= n || s[i] != '>' {
			return "", "", 0, false
		}
		dest = unescapeMarkdown(s[start:i])
		i++ // skip '>'
	} else {
		start := i
		parenDepth := 0
		for i < n {
			if s[i] == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
				i += 2
				continue
			}
			if s[i] == '(' {
				parenDepth++
			} else if s[i] == ')' {
				if parenDepth == 0 {
					break
				}
				parenDepth--
			} else if isInlineSpace(s[i]) {
				break
			}
			i++
		}
		dest = unescapeMarkdown(s[start:i])
	}

	// Skip optional whitespace and optional title ("...", '...', or (...)).
	for i < n && isInlineSpace(s[i]) {
		i++
	}
	if i < n && (s[i] == '"' || s[i] == '\'') {
		q := s[i]
		i++
		for i < n && s[i] != q {
			if s[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			i++
		}
		if i >= n {
			return "", "", 0, false
		}
		i++
		for i < n && isInlineSpace(s[i]) {
			i++
		}
	}
	if i >= n || s[i] != ')' {
		return "", "", 0, false
	}
	return label, dest, i + 1, true
}

func parseAngleAutolink(s string, open int) (display, href string, end int, ok bool) {
	closeIdx := strings.IndexByte(s[open+1:], '>')
	if closeIdx <= 0 {
		return "", "", 0, false
	}
	raw := s[open+1 : open+1+closeIdx]
	if strings.ContainsAny(raw, " \t\n\r<>") {
		return "", "", 0, false
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		return raw, raw, open + closeIdx + 2, true
	case strings.HasPrefix(lower, "mailto:"):
		return raw[7:], raw, open + closeIdx + 2, true
	case strings.ContainsRune(raw, '@') && strings.ContainsRune(raw, '.'):
		return raw, "mailto:" + raw, open + closeIdx + 2, true
	default:
		return "", "", 0, false
	}
}

func isAutolinkBoundary(s string, i int) bool {
	if i == 0 {
		return true
	}
	prev := s[i-1]
	return isInlineSpace(prev) || strings.ContainsRune("([{*_~:>", rune(prev))
}

func parseBareAutolink(s string, start int) (display, href string, end int, ok bool) {
	rest := s[start:]
	var prefix string
	switch {
	case strings.HasPrefix(rest, "https://"):
		prefix = "https://"
	case strings.HasPrefix(rest, "http://"):
		prefix = "http://"
	case strings.HasPrefix(rest, "www."):
		prefix = "www."
	default:
		return "", "", 0, false
	}
	i := start + len(prefix)
	for i < len(s) && !isInlineSpace(s[i]) && s[i] != '<' && s[i] != '>' {
		i++
	}
	raw := s[start:i]
	// Trim trailing sentence punctuation and unmatched closing brackets per GFM spec.
	for len(raw) > len(prefix) {
		last := raw[len(raw)-1]
		if strings.ContainsRune(".,!?;:'\"", rune(last)) {
			raw = raw[:len(raw)-1]
			continue
		}
		if last == ')' && strings.Count(raw, ")") > strings.Count(raw, "(") {
			raw = raw[:len(raw)-1]
			continue
		}
		if last == ']' && strings.Count(raw, "]") > strings.Count(raw, "[") {
			raw = raw[:len(raw)-1]
			continue
		}
		if last == '}' && strings.Count(raw, "}") > strings.Count(raw, "{") {
			raw = raw[:len(raw)-1]
			continue
		}
		break
	}
	if len(raw) <= len(prefix) || !strings.ContainsRune(raw[len(prefix):], '.') && prefix == "www." {
		return "", "", 0, false
	}
	href = raw
	if prefix == "www." {
		href = "https://" + raw
	}
	return raw, href, start + len(raw), true
}

func resolveMarkdownURL(baseURL, raw string) string {
	if baseURL == "" || raw == "" || strings.HasPrefix(raw, "#") {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil || ref.IsAbs() {
		return raw
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return raw
	}
	return base.ResolveReference(ref).String()
}

// --- Native Matrix Node Renderer ---

type mdRenderCtx struct {
	th              Theme
	baseURL         string
	showLineNumbers bool
	imageLoader     func(src string) *Framebuffer
}

func (rc mdRenderCtx) renderBlocks(blocks []mdBlock, quoteDepth, listDepth int) []Node {
	if len(blocks) == 0 {
		return nil
	}
	out := make([]Node, 0, len(blocks))
	for i, blk := range blocks {
		key := fmt.Sprintf("b-%d-%d-%d", quoteDepth, listDepth, i)
		node := rc.renderBlock(blk, quoteDepth, listDepth)
		if el, ok := node.(*Element); ok && el != nil {
			node = el.Key(key)
		}
		if node != nil {
			out = append(out, node)
		}
	}
	return out
}

func (rc mdRenderCtx) renderBlock(blk mdBlock, quoteDepth, listDepth int) Node {
	th := rc.th
	borderColor := th.Border.BlendOver(th.BG)
	infoColor := Mix(th.Primary, th.Success, 0.45)

	switch blk.kind {
	case mdBlockHeading:
		var base Style
		switch blk.level {
		case 1:
			base = NewStyle().FGColor(th.Primary).Bold()
		case 2:
			base = NewStyle().FGColor(th.Secondary).Bold()
		case 3:
			base = NewStyle().FGColor(infoColor).Bold()
		case 4:
			base = NewStyle().FGColor(th.FGHighlight).Bold()
		case 5:
			base = NewStyle().FGColor(th.FG).Bold()
		default:
			base = NewStyle().FGColor(th.FGSecondary).Bold().Italic()
		}
		content := rc.renderInlineNodes(blk.text, base, TextAuto)
		switch blk.level {
		case 1:
			return Box(Props{
				Style: NewStyle().WPct(100).WithBorder(BorderHeavy, BorderBottom).WithBorderColor(th.Primary),
			}, content)
		case 2:
			return Box(Props{
				Style: NewStyle().WPct(100).WithBorder(BorderSingle, BorderBottom).WithBorderColor(borderColor),
			}, content)
		default:
			return content
		}

	case mdBlockParagraph:
		base := NewStyle().FGColor(th.FG)
		if quoteDepth > 0 {
			base = NewStyle().FGColor(th.FGSecondary).Italic()
		}
		return rc.renderInlineNodes(blk.text, base, TextAuto)

	case mdBlockCode:
		return renderCodeBlock(blk.code, blk.lang, rc.showLineNumbers, th, Style{})

	case mdBlockHR:
		return Divider()

	case mdBlockQuote:
		accent := th.Primary
		switch quoteDepth % 3 {
		case 1:
			accent = th.Secondary
		case 2:
			accent = infoColor
		}
		children := rc.renderBlocks(blk.children, quoteDepth+1, listDepth)
		return Box(Props{
			Style: NewStyle().WPct(100).Col().GapAll(1).
				WithBorder(BorderHeavy, BorderLeft).WithBorderColor(accent).
				PadTRBL(0, 0, 0, 2),
		}, children...)

	case mdBlockList:
		return rc.renderList(blk, quoteDepth, listDepth)

	case mdBlockTable:
		return rc.renderTable(blk)
	}
	return nil
}

func (rc mdRenderCtx) renderList(blk mdBlock, quoteDepth, listDepth int) Node {
	th := rc.th
	bullets := [...]string{"•", "◦", "▪"}
	numW := len(strconv.Itoa(blk.start + max(0, len(blk.items)-1)))
	listGap := 0
	if blk.loose {
		listGap = 1
	}

	rows := make([]Node, 0, len(blk.items))
	for i, item := range blk.items {
		var marker string
		markerStyle := NewStyle().FGColor(th.Primary).Bold().NoWrapText().Fixed()

		switch item.task {
		case mdTaskChecked:
			marker = "☑"
			markerStyle = NewStyle().FGColor(th.Success).Bold().NoWrapText().Fixed()
		case mdTaskUnchecked:
			marker = "☐"
			markerStyle = NewStyle().FGColor(th.FGSecondary).NoWrapText().Fixed()
		default:
			if blk.ordered {
				marker = fmt.Sprintf("%*d.", numW, blk.start+i)
			} else {
				marker = bullets[min(listDepth, len(bullets)-1)]
			}
		}

		bodyNodes := rc.renderBlocks(item.children, quoteDepth, listDepth+1)
		if len(bodyNodes) == 0 {
			bodyNodes = []Node{Text("", NewStyle().WPct(100))}
		}
		itemGap := 0
		if blk.loose {
			itemGap = 1
		}
		rows = append(rows, Row(Props{
			Key:   strconv.Itoa(i),
			Style: NewStyle().WPct(100).GapAll(1).Align(AlignStart),
		},
			Text(marker, markerStyle),
			Col(Props{Style: NewStyle().Grow(1).Basis(Cells(0)).Clip().GapAll(itemGap)}, bodyNodes...),
		))
	}
	return Col(Props{Style: NewStyle().WPct(100).GapAll(listGap)}, rows...)
}

func (rc mdRenderCtx) renderTable(blk mdBlock) Node {
	th := rc.th
	cols := len(blk.aligns)
	if cols == 0 {
		return nil
	}
	borderColor := th.Border.BlendOver(th.BG)

	// Pre-parse cells so CSS Grid weights reflect visible rendered widths rather than raw Markdown syntax.
	hdrText := NewStyle().FGColor(th.FGHighlight).Bold()
	bodyText := NewStyle().FGColor(th.FG)
	parsedHeaders := make([][]mdInline, cols)
	colW := make([]int, cols)
	for c := 0; c < cols; c++ {
		if c < len(blk.headers) {
			parsedHeaders[c] = parseInline(blk.headers[c], hdrText, th, rc.baseURL)
			colW[c] = max(colW[c], inlineDisplayWidth(parsedHeaders[c]))
		}
	}
	parsedRows := make([][][]mdInline, len(blk.rows))
	for r, row := range blk.rows {
		parsedRows[r] = make([][]mdInline, cols)
		for c := 0; c < cols; c++ {
			if c < len(row) {
				parsedRows[r][c] = parseInline(row[c], bodyText, th, rc.baseURL)
				colW[c] = max(colW[c], inlineDisplayWidth(parsedRows[r][c]))
			}
		}
	}
	tracks := make([]GridTrack, cols)
	for c, w := range colW {
		chrome := 2
		if c > 0 {
			chrome = 3
		}
		weight := float64(clampInt(w+chrome, 4, 40))
		tracks[c] = Fr(weight)
	}

	cellCount := cols + len(blk.rows)*cols
	if len(blk.rows) > 0 {
		cellCount++
	}
	items := make([]Node, 0, cellCount)

	makeCell := func(key string, inlines []mdInline, col int, align TextAlign, cellBG Style) Node {
		boxSt := cellBG.PadXY(1, 0)
		if col > 0 {
			boxSt = boxSt.WithBorder(BorderSingle, BorderLeft).WithBorderColor(borderColor)
		}
		return Box(Props{Key: key, Style: boxSt}, rc.renderParsedInlines(inlines, align))
	}

	// Header row.
	hdrBG := NewStyle().BGColor(th.BGSecondary)
	for c := 0; c < cols; c++ {
		items = append(items, makeCell(fmt.Sprintf("h-%d", c), parsedHeaders[c], c, blk.aligns[c], hdrBG))
	}

	// Header separator spanning all columns.
	if len(blk.rows) > 0 {
		items = append(items, Divider(DividerProps{Style: NewStyle().Span(cols, 1)}).Key("sep"))
	}

	// Body rows with subtle alternating row tint.
	for r := range parsedRows {
		var rowBG Style
		if r%2 == 1 {
			rowBG = NewStyle().BGColor(th.BGTinted)
		}
		for c := 0; c < cols; c++ {
			items = append(items, makeCell(fmt.Sprintf("r-%d-%d", r, c), parsedRows[r][c], c, blk.aligns[c], rowBG))
		}
	}

	return Grid(Props{
		Style: NewStyle().WPct(100).Grid(tracks...).WithBorder(BorderRounded).WithBorderColor(borderColor).Clip(),
	}, items...)
}

func inlineDisplayWidth(items []mdInline) int {
	w := 0
	for _, it := range items {
		if it.kind == mdInlineSpan {
			w += StringWidth(it.span.Text)
		} else {
			w += StringWidth(imageFallbackLabel(it.alt, it.src))
		}
	}
	return w
}

func imageFallbackLabel(alt, src string) string {
	if alt != "" {
		return "[image: " + alt + "]"
	}
	if src != "" {
		return "[image: " + src + "]"
	}
	return "[image]"
}

func (rc mdRenderCtx) renderInlineNodes(src string, base Style, align TextAlign) Node {
	return rc.renderParsedInlines(parseInline(src, base, rc.th, rc.baseURL), align)
}

func (rc mdRenderCtx) renderParsedInlines(items []mdInline, align TextAlign) Node {
	textStyle := NewStyle().WPct(100).WrapMode(WrapWord)
	if align != TextAuto {
		textStyle = textStyle.AlignText(align)
	}

	if len(items) == 0 {
		return RichText(Props{Style: textStyle})
	}

	fallbackStyle := NewStyle().FGColor(rc.th.FGSecondary).Italic()
	var nodes []Node
	var curSpans []Span

	flushSpans := func() {
		if len(curSpans) == 0 {
			return
		}
		nodes = append(nodes, RichText(Props{Style: textStyle}, curSpans...))
		curSpans = nil
	}

	for _, it := range items {
		if it.kind == mdInlineSpan {
			curSpans = append(curSpans, it.span)
			continue
		}
		if rc.imageLoader != nil {
			if fb := rc.imageLoader(it.src); fb != nil {
				flushSpans()
				w, h := imageCellSize(fb)
				nodes = append(nodes, Image(fb, GraphicsAuto, Props{Style: NewStyle().W(w).H(h)}))
				continue
			}
		}
		curSpans = append(curSpans, Span{Text: imageFallbackLabel(it.alt, it.src), Style: it.style.Merge(fallbackStyle)})
	}
	flushSpans()

	if len(nodes) == 1 {
		return nodes[0]
	}
	return Col(Props{Style: NewStyle().WPct(100).GapAll(0)}, nodes...)
}

func imageCellSize(fb *Framebuffer) (int, int) {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 {
		return 1, 1
	}
	const maxCols = 60
	const maxRows = 16
	rawCols := float64(fb.Width)
	rawRows := math.Ceil(float64(fb.Height) / 2.0)
	scale := 1.0
	if rawCols > maxCols {
		scale = min(scale, float64(maxCols)/rawCols)
	}
	if rawRows > maxRows {
		scale = min(scale, float64(maxRows)/rawRows)
	}
	w := max(1, int(math.Round(rawCols*scale)))
	h := max(1, int(math.Round(rawRows*scale)))
	return w, h
}
