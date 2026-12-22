package matrix

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// MarkdownProps configures the declarative [Markdown] component.
type MarkdownProps struct {
	Content         string                        // CommonMark and GFM source text to render.
	BaseURL         string                        // Base URL used to resolve relative link destinations.
	MaxWidth        int                           // Optional maximum width in cells (0 leaves width unconstrained).
	ShowLineNumbers bool                          // Whether fenced and indented code blocks display line numbers.
	SoftWrapCode    bool                          // Whether fenced and indented code blocks soft-wrap long lines instead of clipping.
	Streaming       bool                          // Hints that Content is growing incrementally so incomplete fences and inline spans render cleanly.
	OnLinkClick     func(url string)              // Optional callback invoked with the resolved URL when a rendered hyperlink is clicked.
	ImageLoader     func(src string) *Framebuffer // Optional loader resolving image sources to pixel framebuffers.
	Style           Style                         // Style overrides merged onto the root container.
	ID              string                        // Optional element identifier on the root container.
}

// Markdown renders CommonMark and GitHub Flavored Markdown directly into native
// Matrix [Node] elements (headings, paragraphs with nested inline styles and
// OSC 8 links, blockquotes, nested & task lists, dividers, CSS [Grid] tables,
// syntax-highlighted fenced code blocks, and images). It subscribes to
// [UseTheme] so live Dark/Light theme changes update automatically and works
// identically in static [RenderString].
func Markdown(props MarkdownProps) *Element {
	return markdownComp(props)
}

// CodeBlockProps configures the declarative [CodeBlock] component.
type CodeBlockProps struct {
	Code            string // Source code text to highlight and render.
	Lang            string // Language identifier or filename used for syntax highlighting.
	ShowLineNumbers bool   // Whether to display a line-number gutter.
	SoftWrap        bool   // Whether to soft-wrap long lines instead of clipping horizontally.
	Header          Node   // Optional custom header node replacing the default Lang label.
	Style           Style  // Style overrides merged onto the container.
	ID              string // Optional element identifier on the container.
}

// CodeBlock renders syntax-highlighted source code inside a theme-reactive inset
// [Surface] (or a classic bordered [Box] when props.Style configures
// a border).
func CodeBlock(props CodeBlockProps) *Element {
	return codeBlockComp(props)
}

const (
	mdTabWidth      = 4
	maxNestingDepth = 64
	maxTableCols    = 128
	maxTableCells   = 10_000
)

type mdRenderCacheKey struct {
	th              Theme
	baseURL         string
	showLineNumbers bool
	softWrapCode    bool
	imageLoaderPtr  unsafe.Pointer
	hasOnLinkClick  bool
}

type mdDocCache struct {
	norm              string
	blocks            []mdBlock
	nodes             []Node
	renderedStreaming []bool
	renderKey         mdRenderCacheKey
	valid             bool
	lastReusedBlocks  int
	lastRendered      int
	lastHighlights    int
}

func (dc *mdDocCache) update(
	src string,
	streaming bool,
	key mdRenderCacheKey,
	imageLoader func(string) *Framebuffer,
	onLinkClick func(string),
) []Node {
	norm := normalizeNewlines(src)
	keyChanged := !dc.valid || dc.renderKey != key

	if dc.valid && norm == dc.norm {
		if !keyChanged {
			dc.lastReusedBlocks = len(dc.blocks)
			dc.lastRendered = 0
			dc.lastHighlights = 0
			dc.refreshStreamingFlags(streaming, key, imageLoader, onLinkClick)
			return dc.nodes
		}
		highlights := 0
		dc.renderKey = key
		dc.nodes, dc.renderedStreaming = renderTopLevelBlocks(dc.blocks, streaming, key, imageLoader, onLinkClick, &highlights)
		dc.lastReusedBlocks = 0
		dc.lastRendered = len(dc.blocks)
		dc.lastHighlights = highlights
		return dc.nodes
	}

	keep := 0
	if dc.valid && len(dc.blocks) > 0 {
		prefix := commonPrefixBytes(dc.norm, norm)
		for k := len(dc.blocks) - 1; k >= 0; k-- {
			if isBlockSealed(dc.norm, dc.blocks, k, prefix) {
				keep = k + 1
				break
			}
		}
	}

	var tailBlocks []mdBlock
	if keep == 0 {
		tailBlocks = parseMarkdownNormalized(norm, 0, 0)
	} else {
		resumeByte := dc.blocks[keep-1].endByte
		resumeLine := dc.blocks[keep-1].endLine
		tailBlocks = parseMarkdownNormalized(norm[resumeByte:], resumeByte, resumeLine)
	}

	blocks := make([]mdBlock, keep+len(tailBlocks))
	copy(blocks, dc.blocks[:keep])
	copy(blocks[keep:], tailBlocks)

	if keyChanged || keep == 0 {
		highlights := 0
		nodes, flags := renderTopLevelBlocks(blocks, streaming, key, imageLoader, onLinkClick, &highlights)
		dc.norm = norm
		dc.blocks = blocks
		dc.nodes = nodes
		dc.renderedStreaming = flags
		dc.renderKey = key
		dc.valid = true
		dc.lastReusedBlocks = 0
		dc.lastRendered = len(blocks)
		dc.lastHighlights = highlights
		return dc.nodes
	}

	nodes := make([]Node, len(blocks))
	flags := make([]bool, len(blocks))
	copy(nodes, dc.nodes[:keep])
	copy(flags, dc.renderedStreaming[:keep])

	reused := keep
	rendered := 0
	highlights := 0
	rcBase := mdRenderCtx{
		th:              key.th,
		baseURL:         key.baseURL,
		showLineNumbers: key.showLineNumbers,
		softWrapCode:    key.softWrapCode,
		imageLoader:     imageLoader,
		onLinkClick:     onLinkClick,
		highlightCount:  &highlights,
	}
	for i := 0; i < keep; i++ {
		wantStream := streaming && i == len(blocks)-1
		if flags[i] != wantStream {
			rc := rcBase
			rc.streaming = wantStream
			nodes[i] = renderTopLevelBlock(rc, blocks[i], i)
			flags[i] = wantStream
			reused--
			rendered++
		}
	}
	for j, blk := range tailBlocks {
		idx := keep + j
		wantStream := streaming && idx == len(blocks)-1
		rc := rcBase
		rc.streaming = wantStream
		nodes[idx] = renderTopLevelBlock(rc, blk, idx)
		flags[idx] = wantStream
		rendered++
	}

	dc.norm = norm
	dc.blocks = blocks
	dc.nodes = nodes
	dc.renderedStreaming = flags
	dc.renderKey = key
	dc.valid = true
	dc.lastReusedBlocks = reused
	dc.lastRendered = rendered
	dc.lastHighlights = highlights
	return dc.nodes
}

func (dc *mdDocCache) refreshStreamingFlags(
	streaming bool,
	key mdRenderCacheKey,
	imageLoader func(string) *Framebuffer,
	onLinkClick func(string),
) {
	n := len(dc.blocks)
	if n == 0 {
		return
	}
	changed := false
	for i := 0; i < n; i++ {
		wantStream := streaming && i == n-1
		if dc.renderedStreaming[i] != wantStream {
			changed = true
			break
		}
	}
	if !changed {
		return
	}
	nodes := make([]Node, n)
	flags := make([]bool, n)
	copy(nodes, dc.nodes)
	copy(flags, dc.renderedStreaming)

	highlights := 0
	rendered := 0
	rcBase := mdRenderCtx{
		th:              key.th,
		baseURL:         key.baseURL,
		showLineNumbers: key.showLineNumbers,
		softWrapCode:    key.softWrapCode,
		imageLoader:     imageLoader,
		onLinkClick:     onLinkClick,
		highlightCount:  &highlights,
	}
	for i := 0; i < n; i++ {
		wantStream := streaming && i == n-1
		if flags[i] != wantStream {
			rc := rcBase
			rc.streaming = wantStream
			nodes[i] = renderTopLevelBlock(rc, dc.blocks[i], i)
			flags[i] = wantStream
			rendered++
		}
	}
	dc.nodes = nodes
	dc.renderedStreaming = flags
	dc.lastReusedBlocks = n - rendered
	dc.lastRendered = rendered
	dc.lastHighlights = highlights
}

func renderTopLevelBlocks(
	blocks []mdBlock,
	streaming bool,
	key mdRenderCacheKey,
	imageLoader func(string) *Framebuffer,
	onLinkClick func(string),
	highlightCount *int,
) ([]Node, []bool) {
	if len(blocks) == 0 {
		return nil, nil
	}
	rcBase := mdRenderCtx{
		th:              key.th,
		baseURL:         key.baseURL,
		showLineNumbers: key.showLineNumbers,
		softWrapCode:    key.softWrapCode,
		imageLoader:     imageLoader,
		onLinkClick:     onLinkClick,
		highlightCount:  highlightCount,
	}
	nodes := make([]Node, len(blocks))
	flags := make([]bool, len(blocks))
	for i, blk := range blocks {
		wantStream := streaming && i == len(blocks)-1
		rc := rcBase
		rc.streaming = wantStream
		nodes[i] = renderTopLevelBlock(rc, blk, i)
		flags[i] = wantStream
	}
	return nodes, flags
}

func renderTopLevelBlock(rc mdRenderCtx, blk mdBlock, idx int) Node {
	node := rc.renderBlock(blk, 0, 0)
	if el, ok := node.(*Element); ok && el != nil {
		node = el.Key(fmt.Sprintf("b-0-0-%d", idx))
	}
	return node
}

func commonPrefixBytes(a, b string) int {
	if len(b) >= len(a) && b[:len(a)] == a {
		return len(a)
	}
	if len(a) > len(b) && a[:len(b)] == b {
		return len(b)
	}
	n := min(len(a), len(b))
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}

// isBlockSealed reports whether top-level blocks[k] cannot be retroactively
// altered by edits occurring at or after byte offset commonPrefix in norm.
func isBlockSealed(norm string, blocks []mdBlock, k, commonPrefix int) bool {
	b := blocks[k]
	if b.endByte <= 0 || b.endByte > commonPrefix || b.endByte > len(norm) {
		return false
	}
	if norm[b.endByte-1] != '\n' {
		return false
	}
	switch b.kind {
	case mdBlockHeading, mdBlockHR:
		return true
	case mdBlockCode:
		if b.fenced {
			return !b.unclosed
		}
		return nextBlockTerminates(norm, blocks, k, commonPrefix)
	case mdBlockParagraph, mdBlockQuote, mdBlockTable:
		if hasBlankLineAfter(norm, b.endByte, commonPrefix) {
			return true
		}
		return nextBlockTerminates(norm, blocks, k, commonPrefix)
	case mdBlockList:
		return nextBlockTerminates(norm, blocks, k, commonPrefix)
	}
	return false
}

func hasBlankLineAfter(norm string, pos, limit int) bool {
	if pos >= limit || limit > len(norm) {
		return false
	}
	for i := pos; i < limit; i++ {
		switch norm[i] {
		case ' ', '\t':
			continue
		case '\n':
			return true
		default:
			return false
		}
	}
	return false
}

func hasBlankLineBefore(norm string, pos int) bool {
	if pos <= 0 || norm[pos-1] != '\n' {
		return false
	}
	i := pos - 2
	for i >= 0 && (norm[i] == ' ' || norm[i] == '\t') {
		i--
	}
	return i < 0 || norm[i] == '\n'
}

func nextBlockTerminates(norm string, blocks []mdBlock, k, commonPrefix int) bool {
	if k+1 >= len(blocks) {
		return false
	}
	next := blocks[k+1]
	if next.startByte >= commonPrefix {
		return false
	}
	nl1 := strings.IndexByte(norm[next.startByte:commonPrefix], '\n')
	if nl1 < 0 {
		return false
	}
	line1End := next.startByte + nl1 + 1
	if hasBlankLineBefore(norm, next.startByte) {
		return true
	}
	return strings.IndexByte(norm[line1End:commonPrefix], '\n') >= 0
}

var markdownComp = Memo(func(c *Ctx, p MarkdownProps) Node {
	th := UseTheme(c)
	onLinkClick := useEventWrapper(c, p.OnLinkClick, eventWithArg[string])
	cacheRef := UseRef(c, (*mdDocCache)(nil))
	if cacheRef.Current == nil {
		cacheRef.Current = &mdDocCache{}
	}
	var imgPtr unsafe.Pointer
	if p.ImageLoader != nil {
		imgPtr = funcIdentity(p.ImageLoader)
	}
	var linkHandler func(string)
	if p.OnLinkClick != nil {
		linkHandler = onLinkClick
	}
	key := mdRenderCacheKey{
		th:              th,
		baseURL:         p.BaseURL,
		showLineNumbers: p.ShowLineNumbers,
		softWrapCode:    p.SoftWrapCode,
		imageLoaderPtr:  imgPtr,
		hasOnLinkClick:  p.OnLinkClick != nil,
	}
	children := cacheRef.Current.update(p.Content, p.Streaming, key, p.ImageLoader, linkHandler)

	st := NewStyle().WPct(100).Col().GapAll(1)
	if p.MaxWidth > 0 {
		st = st.MaxW(p.MaxWidth)
	}
	st = st.Merge(p.Style)
	return Col(Props{ID: p.ID, Style: st}, children...)
})

var codeBlockComp = Memo(func(c *Ctx, p CodeBlockProps) Node {
	th := UseTheme(c)
	highlighted := UseMemo(c, func() [][]Span {
		rth := resolveMarkdownTheme(th)
		trimmed := strings.TrimSuffix(normalizeNewlines(p.Code), "\n")
		return Highlight(trimmed, p.Lang, rth)
	}, p.Code, p.Lang, th)
	return UseMemo(c, func() Node {
		return buildCodeBlockNode(highlighted, p.Lang, p.ShowLineNumbers, p.SoftWrap, p.Header, th, p.Style, p.ID)
	}, highlighted, p.Lang, p.ShowLineNumbers, p.SoftWrap, p.Header, th, p.Style, p.ID)
})

func expandLineSpanTabs(spans []Span) []Span {
	hasTab := false
	for _, sp := range spans {
		if strings.IndexByte(sp.Text, '\t') >= 0 {
			hasTab = true
			break
		}
	}
	if !hasTab {
		return spans
	}
	out := make([]Span, len(spans))
	col := 0
	for i, sp := range spans {
		if strings.IndexByte(sp.Text, '\t') < 0 {
			out[i] = sp
			col += StringWidth(sp.Text)
			continue
		}
		var sb strings.Builder
		sb.Grow(len(sp.Text) + mdTabWidth)
		s := sp.Text
		for len(s) > 0 {
			idx := strings.IndexByte(s, '\t')
			if idx < 0 {
				sb.WriteString(s)
				col += StringWidth(s)
				break
			}
			sb.WriteString(s[:idx])
			col += StringWidth(s[:idx])
			pad := mdTabWidth - col%mdTabWidth
			for range pad {
				sb.WriteByte(' ')
			}
			col += pad
			s = s[idx+1:]
		}
		out[i] = Span{Text: sb.String(), Style: sp.Style}
	}
	return out
}

func renderCodeBlock(code, lang string, showLineNumbers, softWrap bool, header Node, th Theme, extra Style, id string, highlightCount *int) Node {
	rth := resolveMarkdownTheme(th)
	trimmed := strings.TrimSuffix(normalizeNewlines(code), "\n")
	if highlightCount != nil {
		*highlightCount++
	}
	highlighted := Highlight(trimmed, lang, rth)
	return buildCodeBlockNode(highlighted, lang, showLineNumbers, softWrap, header, th, extra, id)
}

func buildCodeBlockNode(highlighted [][]Span, lang string, showLineNumbers, softWrap bool, header Node, th Theme, extra Style, id string) Node {
	th = resolveMarkdownTheme(th)

	children := make([]Node, 0, len(highlighted)+1)
	if header != nil {
		children = append(children, Box(Props{Key: "hdr", Style: NewStyle().WPct(100)}, header))
	} else if label := strings.TrimSpace(lang); label != "" {
		children = append(children, Text(label, NewStyle().FGColor(th.Primary).Dim().NoWrapText()).Key("lang"))
	}

	gutterW := len(strconv.Itoa(max(1, len(highlighted))))
	gutterStyle := NewStyle().FGColor(th.FGSecondary).Dim()
	gutterBorderColor := th.Border.BlendOver(th.BGInset)
	lineStyle := NewStyle().WPct(100).NoWrapText()
	wrapLineStyle := NewStyle().WPct(100).WrapMode(WrapChar)

	for i, spans := range highlighted {
		spans = expandLineSpanTabs(spans)
		if !softWrap {
			if showLineNumbers {
				gutter := Span{Text: fmt.Sprintf("%*d │ ", gutterW, i+1), Style: gutterStyle}
				withGutter := make([]Span, 0, len(spans)+1)
				withGutter = append(withGutter, gutter)
				withGutter = append(withGutter, spans...)
				spans = withGutter
			}
			children = append(children, RichText(Props{Key: strconv.Itoa(i), Style: lineStyle}, spans...))
			continue
		}
		if !showLineNumbers {
			children = append(children, RichText(Props{Key: strconv.Itoa(i), Style: wrapLineStyle}, spans...))
			continue
		}
		// Keep wrapped continuation rows aligned to the code column with a continuous gutter rail.
		gutterBox := Box(Props{
			Style: NewStyle().W(gutterW+2).Fixed().PadTRBL(0, 1, 0, 0).
				WithBorder(BorderSingle, BorderRight).WithBorderColor(gutterBorderColor),
		}, Text(fmt.Sprintf("%*d", gutterW, i+1), gutterStyle.NoWrapText()))
		codeNode := RichText(Props{
			Style: NewStyle().Grow(1).Basis(Cells(0)).PadTRBL(0, 0, 0, 1).WrapMode(WrapChar),
		}, spans...)
		children = append(children, Row(Props{
			Key:   strconv.Itoa(i),
			Style: NewStyle().WPct(100).Align(AlignStretch),
		}, gutterBox, codeNode))
	}

	st := NewStyle().WPct(100).Col().PadXY(1, 0).Clip().Merge(extra)
	if extra.Border != BorderNone {
		if !st.BG.IsSet() {
			st.BG = th.BGInset
		}
		if st.BorderColors == ([4]Color{}) {
			st = st.WithBorderColor(th.Border.BlendOver(th.BG))
		}
		return Box(Props{ID: id, Style: st}, children...)
	}
	return Surface(SurfaceProps{
		ID:        id,
		Elevation: -1,
		Rounded:   RadiusMD,
		Style:     st,
	}, children...)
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
	kind      mdBlockKind
	level     int          // heading 1..6
	text      string       // paragraph or heading source
	lang      string       // code block language
	code      string       // code block body
	fenced    bool         // fenced code block (vs indented)
	unclosed  bool         // fenced code block without a closing fence
	fenceChar byte         // opening fence marker character ('`' or '~')
	fenceLen  int          // opening fence marker length
	children  []mdBlock    // blockquote nested blocks
	ordered   bool         // list
	start     int          // ordered list start number
	loose     bool         // list item spacing
	items     []mdListItem // list items
	headers   []string     // table headers
	aligns    []TextAlign  // table column alignments
	rows      [][]string   // table body rows
	startLine int          // 0-based inclusive start line in normalized source (top-level)
	endLine   int          // 0-based exclusive end line in normalized source (top-level)
	startByte int          // inclusive byte offset in normalized source (top-level)
	endByte   int          // exclusive byte offset in normalized source (top-level)
}

func parseMarkdown(src string) []mdBlock {
	return parseMarkdownNormalized(normalizeNewlines(src), 0, 0)
}

func parseMarkdownNormalized(norm string, baseByte, baseLine int) []mdBlock {
	if strings.TrimSpace(norm) == "" {
		return nil
	}
	lines := strings.Split(norm, "\n")
	lineStarts := make([]int, len(lines)+1)
	pos := 0
	for i, ln := range lines {
		lineStarts[i] = baseByte + pos
		pos += len(ln)
		if i+1 < len(lines) {
			pos++
		}
	}
	lineStarts[len(lines)] = baseByte + len(norm)
	return parseMarkdownLinesAt(lines, nil, 0, lineStarts, baseLine)
}

func parseMarkdownLines(lines []string, lazy []bool, depth int) []mdBlock {
	return parseMarkdownLinesAt(lines, lazy, depth, nil, 0)
}

func parseMarkdownLinesAt(lines []string, lazy []bool, depth int, lineStarts []int, baseLine int) []mdBlock {
	var blocks []mdBlock
	appendBlock := func(blk mdBlock, startIdx, endIdx int) {
		if depth == 0 && len(lineStarts) > endIdx {
			blk.startLine = baseLine + startIdx
			blk.endLine = baseLine + endIdx
			blk.startByte = lineStarts[startIdx]
			blk.endByte = lineStarts[endIdx]
		}
		blocks = append(blocks, blk)
	}

	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		blockStart := i

		// Fenced code block (``` or ~~~).
		if f, ok := parseCodeFence(lines[i]); ok {
			i++
			var codeLines []string
			closed := false
			for i < len(lines) {
				if isClosingFence(lines[i], f) {
					i++
					closed = true
					break
				}
				codeLines = append(codeLines, stripLeadingSpaces(lines[i], f.indent))
				i++
			}
			appendBlock(mdBlock{
				kind:      mdBlockCode,
				lang:      f.lang,
				code:      strings.Join(codeLines, "\n"),
				fenced:    true,
				unclosed:  !closed,
				fenceChar: f.char,
				fenceLen:  f.length,
			}, blockStart, i)
			continue
		}

		// ATX heading (# .. ######).
		if lvl, text, ok := parseATXHeading(lines[i]); ok {
			i++
			appendBlock(mdBlock{kind: mdBlockHeading, level: lvl, text: text}, blockStart, i)
			continue
		}

		// Horizontal rule / thematic break (---, ***, ___).
		if isThematicBreak(lines[i]) {
			i++
			appendBlock(mdBlock{kind: mdBlockHR}, blockStart, i)
			continue
		}

		// Blockquote (> ...).
		if depth < maxNestingDepth && isBlockquoteLine(lines[i]) {
			inner, innerLazy, next := collectBlockquote(lines, lazy, i, depth)
			i = next
			appendBlock(mdBlock{
				kind:     mdBlockQuote,
				children: parseMarkdownLines(inner, innerLazy, depth+1),
			}, blockStart, i)
			continue
		}

		// GFM Table (header + delimiter row).
		if tbl, next, ok := parseGFMTable(lines, i); ok {
			i = next
			appendBlock(tbl, blockStart, i)
			continue
		}

		// Unordered / Ordered / Task List.
		if depth < maxNestingDepth {
			if li, ok := parseListMarker(lines[i]); ok {
				blk, next := parseListBlock(lines, lazy, i, li, depth)
				i = next
				appendBlock(blk, blockStart, i)
				continue
			}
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
			appendBlock(mdBlock{
				kind: mdBlockCode,
				code: strings.Join(codeLines, "\n"),
			}, blockStart, i)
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
				if lazy == nil || !lazy[i] {
					if lvl := parseSetextUnderline(lines[i]); lvl > 0 {
						setextLevel = lvl
						i++
						break
					}
					if isSingleLineBlockStarter(lines[i]) {
						break
					}
				}
				if isTableStart(lines, i) {
					break
				}
			}
			paraLines = append(paraLines, lines[i])
			i++
		}
		joined := joinParagraphLines(paraLines)
		if setextLevel > 0 {
			appendBlock(mdBlock{kind: mdBlockHeading, level: setextLevel, text: joined}, blockStart, i)
		} else {
			appendBlock(mdBlock{kind: mdBlockParagraph, text: joined}, blockStart, i)
		}
	}

	return blocks
}

// collectBlockquote gathers lines belonging to a blockquote starting at lines[i],
// permitting CommonMark lazy continuation lines only when the blockquote's deepest
// trailing block is an open paragraph.
func collectBlockquote(lines []string, lazy []bool, i, depth int) (inner []string, innerLazy []bool, next int) {
	var tracker openParaTracker
	tracker.init(depth + 1)
	for i < len(lines) {
		isLazy := len(inner) > 0 && lazy != nil && lazy[i]
		if !isLazy {
			if stripped, ok := stripBlockquotePrefix(lines[i]); ok {
				inner = append(inner, stripped)
				innerLazy = append(innerLazy, false)
				i++
				continue
			}
		}
		if strings.TrimSpace(lines[i]) == "" {
			break
		}
		if !isLazy {
			if isBlockStarter(lines, i) {
				break
			}
		} else if isTableStart(lines, i) {
			break
		}
		if !tracker.endsWithOpenParagraph(inner, innerLazy) {
			break
		}
		inner = append(inner, lines[i])
		innerLazy = append(innerLazy, true)
		i++
	}
	return inner, innerLazy, i
}

type openBlockKind uint8

const (
	openNone openBlockKind = iota
	openParagraph
	openFencedCode
	openIndentedCode
	openTable
	openBlockquote
	openList
)

type openFrame struct {
	kind             openBlockKind
	lastParaLine     string
	fence            mdFence
	tableCols        int
	tableRows        int
	firstMarker      listMarkerInfo
	curMarker        listMarkerInfo
	listPendingBlank bool
	lazyCount        int
	lastLazyLine     string
}

// openParaTracker incrementally tracks whether a container's accumulated inner
// lines currently end inside an unclosed paragraph (including through nested
// blockquotes and list items) in O(1) amortized lines per call without ever
// rescanning already-fed lines.
type openParaTracker struct {
	baseDepth int
	frames    []openFrame
	fed       int
}

func (t *openParaTracker) init(baseDepth int) {
	t.baseDepth = baseDepth
	t.frames = t.frames[:0]
	t.fed = 0
}

func (t *openParaTracker) endsWithOpenParagraph(lines []string, lazy []bool) bool {
	if len(lines) == 0 || t.baseDepth > maxNestingDepth {
		return false
	}
	for t.fed < len(lines) {
		isLazy := lazy != nil && lazy[t.fed]
		t.feed(0, lines[t.fed], isLazy)
		t.fed++
	}
	if strings.TrimSpace(lines[len(lines)-1]) == "" {
		return false
	}
	return t.isOpenFrom(0)
}

func (t *openParaTracker) ensureFrame(lvl int) *openFrame {
	for len(t.frames) <= lvl {
		t.frames = append(t.frames, openFrame{})
	}
	return &t.frames[lvl]
}

func (t *openParaTracker) isOpenFrom(lvl int) bool {
	for lvl < len(t.frames) {
		f := &t.frames[lvl]
		switch f.kind {
		case openParagraph:
			return true
		case openBlockquote:
			lvl++
		case openList:
			if f.listPendingBlank {
				return false
			}
			lvl++
		default:
			return false
		}
	}
	return false
}

func (t *openParaTracker) feed(lvl int, line string, isLazy bool) {
	for {
		curDepth := t.baseDepth + lvl
		if curDepth > maxNestingDepth {
			return
		}
		f := t.ensureFrame(lvl)

		switch f.kind {
		case openFencedCode:
			if isClosingFence(line, f.fence) {
				*f = openFrame{}
			}
			return

		case openIndentedCode:
			if strings.TrimSpace(line) == "" || leadingCols(line) >= 4 {
				return
			}
			*f = openFrame{}
			continue

		case openTable:
			if f.tableCols*(f.tableRows+1) <= maxTableCells &&
				strings.TrimSpace(line) != "" &&
				!isThematicBreak(line) &&
				!isBlockquoteLine(line) &&
				strings.ContainsRune(line, '|') {
				if _, ok := parseCodeFence(line); !ok {
					if _, _, ok := parseATXHeading(line); !ok {
						f.tableRows++
						return
					}
				}
			}
			*f = openFrame{}
			continue

		case openBlockquote:
			if !isLazy {
				if stripped, ok := stripBlockquotePrefix(line); ok {
					f.lazyCount = 0
					f.lastLazyLine = ""
					lvl++
					line = stripped
					isLazy = false
					continue
				}
			}
			if f.lazyCount > 0 {
				if cols := tablePairCols(f.lastLazyLine, line); cols > 0 {
					t.frames = t.frames[:lvl+1]
					t.frames[lvl] = openFrame{kind: openTable, tableCols: cols, tableRows: 1}
					return
				}
			}
			if strings.TrimSpace(line) == "" || (!isLazy && isSingleLineBlockStarter(line)) {
				t.frames = t.frames[:lvl+1]
				t.frames[lvl] = openFrame{}
				continue
			}
			if !t.isOpenFrom(lvl + 1) {
				t.frames = t.frames[:lvl+1]
				t.frames[lvl] = openFrame{}
				continue
			}
			f.lazyCount++
			f.lastLazyLine = line
			lvl++
			isLazy = true
			continue

		case openList:
			if f.lastParaLine != "" {
				firstRaw := f.lastParaLine
				f.lastParaLine = ""
				if cols := tablePairCols(firstRaw, line); cols > 0 {
					t.frames = t.frames[:lvl+1]
					t.frames[lvl] = openFrame{kind: openTable, tableCols: cols, tableRows: 1}
					return
				}
			}
			if strings.TrimSpace(line) == "" {
				f.listPendingBlank = true
				f.lazyCount = 0
				f.lastLazyLine = ""
				return
			}
			lineCols := leadingCols(line)
			if f.listPendingBlank {
				if !isLazy {
					if lineCols >= f.curMarker.contentIndent {
						f.listPendingBlank = false
						f.lazyCount = 0
						f.lastLazyLine = ""
						t.feed(lvl+1, "", false)
						lvl++
						line = stripLeadingCols(line, f.curMarker.contentIndent)
						isLazy = false
						continue
					}
					if next, ok := parseListMarker(line); ok {
						if next.markerIndent > f.curMarker.markerIndent {
							f.listPendingBlank = false
							f.lazyCount = 0
							f.lastLazyLine = ""
							strip := min(lineCols, f.curMarker.contentIndent)
							t.feed(lvl+1, "", false)
							lvl++
							line = stripLeadingCols(line, strip)
							isLazy = false
							continue
						}
						if !isThematicBreak(line) &&
							next.ordered == f.firstMarker.ordered &&
							next.delim == f.firstMarker.delim &&
							next.markerIndent <= f.firstMarker.markerIndent+1 {
							f.listPendingBlank = false
							f.lazyCount = 0
							f.lastLazyLine = ""
							f.curMarker = next
							t.frames = t.frames[:lvl+1]
							lvl++
							line, _ = stripTaskListPrefix(next.rest)
							isLazy = false
							continue
						}
					}
				}
				t.frames = t.frames[:lvl+1]
				t.frames[lvl] = openFrame{}
				continue
			}

			if f.lazyCount > 0 {
				if cols := tablePairCols(f.lastLazyLine, line); cols > 0 {
					t.frames = t.frames[:lvl+1]
					t.frames[lvl] = openFrame{kind: openTable, tableCols: cols, tableRows: 1}
					return
				}
			}
			if !isLazy {
				if lineCols >= f.curMarker.contentIndent {
					f.lazyCount = 0
					f.lastLazyLine = ""
					lvl++
					line = stripLeadingCols(line, f.curMarker.contentIndent)
					isLazy = false
					continue
				}
				if next, ok := parseListMarker(line); ok {
					if next.markerIndent > f.curMarker.markerIndent {
						f.lazyCount = 0
						f.lastLazyLine = ""
						strip := min(lineCols, f.curMarker.contentIndent)
						lvl++
						line = stripLeadingCols(line, strip)
						isLazy = false
						continue
					}
					if !isThematicBreak(line) &&
						next.ordered == f.firstMarker.ordered &&
						next.delim == f.firstMarker.delim &&
						next.markerIndent <= f.firstMarker.markerIndent+1 {
						f.lazyCount = 0
						f.lastLazyLine = ""
						f.curMarker = next
						t.frames = t.frames[:lvl+1]
						lvl++
						line, _ = stripTaskListPrefix(next.rest)
						isLazy = false
						continue
					}
					t.frames = t.frames[:lvl+1]
					t.frames[lvl] = openFrame{}
					continue
				}
				if isThematicBreak(line) || isSingleLineBlockStarter(line) {
					t.frames = t.frames[:lvl+1]
					t.frames[lvl] = openFrame{}
					continue
				}
			}
			if !t.isOpenFrom(lvl + 1) {
				t.frames = t.frames[:lvl+1]
				t.frames[lvl] = openFrame{}
				continue
			}
			f.lazyCount++
			f.lastLazyLine = line
			lvl++
			isLazy = true
			continue

		case openParagraph:
			if strings.TrimSpace(line) == "" {
				*f = openFrame{}
				return
			}
			if !isLazy && parseSetextUnderline(line) > 0 {
				*f = openFrame{}
				return
			}
			if cols := tablePairCols(f.lastParaLine, line); cols > 0 {
				*f = openFrame{kind: openTable, tableCols: cols, tableRows: 1}
				return
			}
			if !isLazy && isSingleLineBlockStarter(line) {
				*f = openFrame{}
				continue
			}
			f.lastParaLine = line
			return

		default: // openNone
			if strings.TrimSpace(line) == "" {
				return
			}
			if fence, ok := parseCodeFence(line); ok {
				*f = openFrame{kind: openFencedCode, fence: fence}
				return
			}
			if _, _, ok := parseATXHeading(line); ok {
				return
			}
			if isThematicBreak(line) {
				return
			}
			if curDepth < maxNestingDepth && isBlockquoteLine(line) {
				stripped, _ := stripBlockquotePrefix(line)
				*f = openFrame{kind: openBlockquote}
				t.frames = t.frames[:lvl+1]
				lvl++
				line = stripped
				isLazy = false
				continue
			}
			if curDepth < maxNestingDepth {
				if li, ok := parseListMarker(line); ok {
					*f = openFrame{kind: openList, firstMarker: li, curMarker: li, lastParaLine: line}
					t.frames = t.frames[:lvl+1]
					lvl++
					line, _ = stripTaskListPrefix(li.rest)
					isLazy = false
					continue
				}
			}
			if leadingCols(line) >= 4 {
				*f = openFrame{kind: openIndentedCode}
				return
			}
			*f = openFrame{kind: openParagraph, lastParaLine: line}
			return
		}
	}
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
	cols, idx := leadingColsAndIndex(line)
	if cols > 3 || idx >= len(line) {
		return 0
	}
	trimmed := strings.TrimSpace(line[idx:])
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
	cols, idx := leadingColsAndIndex(line)
	if cols > 3 || idx >= len(line) {
		return false
	}
	var marker byte
	count := 0
	for i := idx; i < len(line); i++ {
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
	rest := line[indent+1:]
	if len(rest) == 0 {
		return "", true
	}
	if rest[0] == ' ' {
		return rest[1:], true
	}
	if rest[0] == '\t' {
		tabCols := mdTabWidth - (indent+1)%mdTabWidth
		if tabCols > 1 {
			return strings.Repeat(" ", tabCols-1) + rest[1:], true
		}
		return rest[1:], true
	}
	return rest, true
}

func isSingleLineBlockStarter(line string) bool {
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
	return false
}

func tablePairCols(header, delim string) int {
	if leadingCols(header) > 3 || !strings.ContainsRune(header, '|') {
		return 0
	}
	aligns, ok := parseTableDelimiter(delim)
	if !ok || len(aligns) == 0 || len(aligns) > maxTableCols {
		return 0
	}
	headers := splitTableRow(header)
	if len(headers) != len(aligns) {
		return 0
	}
	return len(aligns)
}

func isTablePair(header, delim string) bool {
	return tablePairCols(header, delim) > 0
}

func isTableStart(lines []string, i int) bool {
	return i+1 < len(lines) && isTablePair(lines[i], lines[i+1])
}

func isBlockStarter(lines []string, i int) bool {
	if isSingleLineBlockStarter(lines[i]) {
		return true
	}
	return isTableStart(lines, i)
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

func stripTaskListPrefix(line string) (string, mdTaskState) {
	switch {
	case strings.HasPrefix(line, "[ ] "):
		return line[4:], mdTaskUnchecked
	case line == "[ ]":
		return "", mdTaskUnchecked
	case strings.HasPrefix(line, "[x] ") || strings.HasPrefix(line, "[X] "):
		return line[4:], mdTaskChecked
	case line == "[x]" || line == "[X]":
		return "", mdTaskChecked
	default:
		return line, mdTaskNone
	}
}

type rawListItem struct {
	task  mdTaskState
	lines []string
	lazy  []bool
}

func collectListItems(lines []string, lazy []bool, i int, first listMarkerInfo, depth int) (items []rawListItem, loose bool, nextIdx int) {
	cur := first
	var tracker openParaTracker
	for {
		firstLine, task := stripTaskListPrefix(cur.rest)
		itemLines := []string{firstLine}
		itemLazy := []bool{false}
		i++
		hadBlankAfter := false
		tracker.init(depth + 1)

		for i < len(lines) {
			if strings.TrimSpace(lines[i]) == "" {
				// Look ahead past blank lines to see if this item or list continues.
				j := i
				for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
					j++
				}
				if j >= len(lines) || (lazy != nil && lazy[j]) {
					hadBlankAfter = true
					i = j
					break
				}
				nextCols := leadingCols(lines[j])
				if nextCols >= cur.contentIndent {
					for i < j {
						itemLines = append(itemLines, "")
						itemLazy = append(itemLazy, false)
						i++
					}
					loose = true
					continue
				}
				if next, ok := parseListMarker(lines[j]); ok && next.ordered == first.ordered && next.delim == first.delim && next.markerIndent <= first.markerIndent+1 {
					if next.markerIndent > cur.markerIndent {
						for i < j {
							itemLines = append(itemLines, "")
							itemLazy = append(itemLazy, false)
							i++
						}
						loose = true
						continue
					}
					hadBlankAfter = true
					i = j
					break
				}
				if next, ok := parseListMarker(lines[j]); ok && next.markerIndent > cur.markerIndent {
					for i < j {
						itemLines = append(itemLines, "")
						itemLazy = append(itemLazy, false)
						i++
					}
					loose = true
					continue
				}
				hadBlankAfter = true
				i = j
				break
			}

			isLazy := lazy != nil && lazy[i]
			if !isLazy {
				lineCols := leadingCols(lines[i])
				if lineCols >= cur.contentIndent {
					itemLines = append(itemLines, stripLeadingCols(lines[i], cur.contentIndent))
					itemLazy = append(itemLazy, false)
					i++
					continue
				}

				// Nested sub-list indented strictly deeper than parent marker (e.g. 2 spaces under "1. ").
				if next, ok := parseListMarker(lines[i]); ok {
					if next.markerIndent > cur.markerIndent {
						strip := min(lineCols, cur.contentIndent)
						itemLines = append(itemLines, stripLeadingCols(lines[i], strip))
						itemLazy = append(itemLazy, false)
						i++
						continue
					}
					break
				}

				if isThematicBreak(lines[i]) || isBlockStarter(lines, i) {
					break
				}
			} else if isTableStart(lines, i) {
				break
			}

			// Lazy paragraph continuation inside a list item.
			if !tracker.endsWithOpenParagraph(itemLines, itemLazy) {
				break
			}
			itemLines = append(itemLines, lines[i])
			itemLazy = append(itemLazy, true)
			i++
		}

		items = append(items, rawListItem{
			task:  task,
			lines: itemLines,
			lazy:  itemLazy,
		})

		if i >= len(lines) || (lazy != nil && lazy[i]) || isThematicBreak(lines[i]) {
			break
		}
		next, ok := parseListMarker(lines[i])
		if !ok || next.ordered != first.ordered || next.delim != first.delim || next.markerIndent > first.markerIndent+1 {
			break
		}
		if hadBlankAfter {
			loose = true
		}
		cur = next
	}
	return items, loose, i
}

func parseListBlock(lines []string, lazy []bool, i int, first listMarkerInfo, depth int) (mdBlock, int) {
	rawItems, loose, next := collectListItems(lines, lazy, i, first, depth)
	blk := mdBlock{
		kind:    mdBlockList,
		ordered: first.ordered,
		start:   first.number,
		loose:   loose,
		items:   make([]mdListItem, 0, len(rawItems)),
	}
	if !blk.ordered {
		blk.start = 1
	}

	for _, raw := range rawItems {
		children := parseMarkdownLines(raw.lines, raw.lazy, depth+1)
		blk.items = append(blk.items, mdListItem{task: raw.task, children: children})
	}
	return blk, next
}

func parseGFMTable(lines []string, i int) (mdBlock, int, bool) {
	if i+1 >= len(lines) {
		return mdBlock{}, i, false
	}
	if leadingCols(lines[i]) > 3 || !strings.ContainsRune(lines[i], '|') {
		return mdBlock{}, i, false
	}
	aligns, ok := parseTableDelimiter(lines[i+1])
	if !ok || len(aligns) == 0 || len(aligns) > maxTableCols {
		return mdBlock{}, i, false
	}
	headers := splitTableRow(lines[i])
	if len(headers) != len(aligns) {
		return mdBlock{}, i, false
	}

	var rows [][]string
	j := i + 2
	for j < len(lines) {
		if len(aligns)*(len(rows)+2) > maxTableCells {
			break
		}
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
	if leadingCols(line) > 3 {
		return nil, false
	}
	if !strings.ContainsRune(line, '-') || !strings.ContainsRune(line, '|') {
		return nil, false
	}
	cells := splitTableRow(line)
	if len(cells) == 0 || len(cells) > maxTableCols {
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

// splitTableRow splits a GFM table row into cell strings. Consecutive backslashes
// preceding '|' are counted so odd runs (\|, \\\|) keep the pipe inside the cell
// while even runs (\\|, \\\\|) end the cell and preserve the escaped backslashes.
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
	var ticksCache backtickCache

	for i := 0; i < len(s); {
		if s[i] == '\\' {
			j := i
			for j < len(s) && s[j] == '\\' {
				j++
			}
			bs := j - i
			if j < len(s) && s[j] == '|' {
				if bs%2 == 1 {
					// Odd backslash run escapes '|'; keep bs-1 backslashes for inline parsing.
					cur.WriteString(s[i : j-1])
					cur.WriteByte('|')
					i = j + 1
					continue
				}
				// Even backslash run: backslashes pair up, '|' is a real cell delimiter.
				cur.WriteString(s[i:j])
				cells = append(cells, strings.TrimSpace(cur.String()))
				cur.Reset()
				i = j + 1
				continue
			}
			cur.WriteString(s[i:j])
			i = j
			continue
		}
		if s[i] == '`' {
			j := i
			for j < len(s) && s[j] == '`' {
				j++
			}
			if _, closeEnd, ok := ticksCache.find(s, j, j-i); ok {
				cur.WriteString(s[i:closeEnd])
				i = closeEnd
				continue
			}
			cur.WriteString(s[i:j])
			i = j
			continue
		}
		if s[i] == '|' {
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
			cols += mdTabWidth - cols%mdTabWidth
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
			col += mdTabWidth - col%mdTabWidth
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
			step := mdTabWidth - cols%mdTabWidth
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
	kind mdInlineKind
	span Span
	alt  string
	src  string
}

type inlineStyle struct {
	fg      Color
	bg      Color
	attrs   TextAttr
	linkURL string
}

type rawInline struct {
	kind  mdInlineKind
	text  string // span text or image alt
	src   string // image src
	style inlineStyle
}

// inlineBuilder coalesces adjacent inline spans of equal style in O(N) time
// without copying full Style structs during slice growth.
type inlineBuilder struct {
	raw     []rawInline
	first   string
	buf     strings.Builder
	style   inlineStyle
	pending bool
}

func (b *inlineBuilder) appendSpan(text string, st inlineStyle) {
	if text == "" {
		return
	}
	if b.pending && b.style == st {
		if b.buf.Len() == 0 {
			b.buf.WriteString(b.first)
			b.first = ""
		}
		b.buf.WriteString(text)
		return
	}
	b.flush()
	b.style = st
	b.first = text
	b.pending = true
}

func (b *inlineBuilder) appendImage(alt, src string, st inlineStyle) {
	b.flush()
	b.raw = append(b.raw, rawInline{
		kind:  mdInlineImage,
		text:  alt,
		src:   src,
		style: st,
	})
}

func (b *inlineBuilder) flush() {
	if !b.pending {
		return
	}
	text := b.first
	if b.buf.Len() > 0 {
		text = b.buf.String()
		b.buf.Reset()
	}
	b.first = ""
	b.pending = false
	if text != "" {
		b.raw = append(b.raw, rawInline{
			kind:  mdInlineSpan,
			text:  text,
			style: b.style,
		})
	}
}

func (b *inlineBuilder) finish(base Style) []mdInline {
	b.flush()
	if len(b.raw) == 0 {
		return nil
	}
	out := make([]mdInline, len(b.raw))
	for i, r := range b.raw {
		st := base
		st.FG = r.style.fg
		st.BG = r.style.bg
		st.Attrs = r.style.attrs
		st.LinkURL = r.style.linkURL
		if r.kind == mdInlineSpan {
			out[i] = mdInline{
				kind: mdInlineSpan,
				span: Span{Text: r.text, Style: st},
			}
		} else {
			out[i] = mdInline{
				kind: mdInlineImage,
				span: Span{Style: st},
				alt:  r.text,
				src:  r.src,
			}
		}
	}
	return out
}

func isInlineTrigger(b byte) bool {
	switch b {
	case '\\', '`', '!', '[', '<', 'h', 'w', '~', '*', '_':
		return true
	}
	return false
}

const (
	maxInlineDepth       = 32
	maxLinkParenDepth    = 32
	maxTickInvalidations = 8
	maxDualDelimRescans  = 8
)

type backtickCache struct {
	indexed bool
	// lastSmall stores the latest byte start index+1 of each backtick run length
	// < 64 in the scanned string (0 = no run of that length exists).
	lastSmall [64]int
	// lastBig stores the latest byte start index+1 of each backtick run length
	// >= 64 in the scanned string.
	lastBig map[int]int
}

func (c *backtickCache) index(s string) {
	c.indexed = true
	n := len(s)
	for i := 0; i < n; {
		if s[i] != '`' {
			i++
			continue
		}
		j := i + 1
		for j < n && s[j] == '`' {
			j++
		}
		run := j - i
		if run < len(c.lastSmall) {
			c.lastSmall[run] = i + 1
		} else {
			if c.lastBig == nil {
				c.lastBig = make(map[int]int)
			}
			c.lastBig[run] = i + 1
		}
		i = j
	}
}

func (c *backtickCache) find(s string, from, ticks int) (int, int, bool) {
	if ticks <= 0 || from < 0 || from >= len(s) {
		return 0, 0, false
	}
	if !c.indexed {
		if cs, ce, ok := findClosingBackticks(s, from, len(s), ticks); ok {
			return cs, ce, true
		}
		c.index(s)
		return 0, 0, false
	}
	var lastPlusOne int
	if ticks < len(c.lastSmall) {
		lastPlusOne = c.lastSmall[ticks]
	} else if c.lastBig != nil {
		lastPlusOne = c.lastBig[ticks]
	}
	if lastPlusOne == 0 {
		return 0, 0, false
	}
	lastStart := lastPlusOne - 1
	if from > lastStart {
		return 0, 0, false
	}
	return findClosingBackticks(s, from, lastStart+1, ticks)
}

const (
	delimSlotStrike = iota
	delimSlotStar1
	delimSlotStar2Inexact
	delimSlotStar2Exact
	delimSlotStar3
	delimSlotUnder1
	delimSlotUnder2Inexact
	delimSlotUnder2Exact
	delimSlotUnder3
	delimSlotCount
)

func delimSlot(dch byte, dlen int, exact bool) int {
	switch dch {
	case '~':
		return delimSlotStrike
	case '*':
		switch dlen {
		case 1:
			return delimSlotStar1
		case 2:
			if exact {
				return delimSlotStar2Exact
			}
			return delimSlotStar2Inexact
		default:
			return delimSlotStar3
		}
	case '_':
		switch dlen {
		case 1:
			return delimSlotUnder1
		case 2:
			if exact {
				return delimSlotUnder2Exact
			}
			return delimSlotUnder2Inexact
		default:
			return delimSlotUnder3
		}
	}
	return -1
}

// inlineScanState caches negative-search bounds and lazily-resolved bracket
// matches for a single string slice in parseInline so unmatched openers never
// rescan past known failure positions.
type inlineScanState struct {
	ticks             backtickCache
	noCloseDelim      [delimSlotCount]bool
	dualDelimRescans  [delimSlotCount]int
	linksChecked      bool
	noLinks           bool
	maxLinkClose      int
	bracketScanLimit  int
	matchClose        map[int]int
	tickInvalidations int
}

// invalidateTickCaches clears negative delimiter and bracket caches after a
// link/image destination/title or autolink consumes a backtick that earlier
// speculative scans may have paired as a code span opener. Bounded by
// maxTickInvalidations so pathological inputs remain strictly O(N).
func (st *inlineScanState) invalidateTickCaches() {
	if st.tickInvalidations >= maxTickInvalidations {
		return
	}
	st.tickInvalidations++
	st.noCloseDelim = [delimSlotCount]bool{}
	st.dualDelimRescans = [delimSlotCount]int{}
	st.bracketScanLimit = 0
	st.matchClose = nil
}

func (st *inlineScanState) initLinks(s string) {
	if st.linksChecked {
		return
	}
	st.linksChecked = true
	lastCloseParen := strings.LastIndexByte(s, ')')
	if lastCloseParen <= 0 {
		st.noLinks = true
		return
	}
	maxLinkClose := strings.LastIndex(s[:lastCloseParen], "](")
	if maxLinkClose < 0 {
		st.noLinks = true
		return
	}
	st.maxLinkClose = maxLinkClose
}

func parseInline(src string, base Style, th Theme, baseURL string) []mdInline {
	return parseInlineOpts(src, base, th, baseURL, false)
}

func parseInlineOpts(src string, base Style, th Theme, baseURL string, streaming bool) []mdInline {
	var ib inlineBuilder
	codeFG := Mix(th.Primary, th.Success, 0.45)

	var walk func(s string, cur inlineStyle, inLink bool, depth int)
	walk = func(s string, cur inlineStyle, inLink bool, depth int) {
		if depth > maxInlineDepth {
			ib.appendSpan(s, cur)
			return
		}
		n := len(s)
		var scan inlineScanState
		for i := 0; i < n; {
			ch := s[i]

			// Backslash escape for ASCII punctuation.
			if ch == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
				ib.appendSpan(s[i+1:i+2], cur)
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
				if closeStart, closeEnd, ok := scan.ticks.find(s, j, ticks); ok {
					content := strings.ReplaceAll(s[j:closeStart], "\n", " ")
					if len(content) >= 2 && content[0] == ' ' && content[len(content)-1] == ' ' && strings.Trim(content, " ") != "" {
						content = content[1 : len(content)-1]
					}
					cs := cur
					if codeFG.IsSet() {
						cs.fg = codeFG
					}
					if th.BGInset.IsSet() {
						cs.bg = th.BGInset
					}
					ib.appendSpan(content, cs)
					i = closeEnd
					continue
				}
				if streaming && ticks <= 2 {
					if j == n {
						i = n
						continue
					}
					content := trimTrailingPartialDelim(s[j:], '`', ticks)
					content = strings.ReplaceAll(content, "\n", " ")
					cs := cur
					if codeFG.IsSet() {
						cs.fg = codeFG
					}
					if th.BGInset.IsSet() {
						cs.bg = th.BGInset
					}
					ib.appendSpan(content, cs)
					i = n
					continue
				}
				ib.appendSpan(s[i:j], cur)
				i = j
				continue
			}

			// Inline image: ![alt](src).
			if ch == '!' && i+1 < n && s[i+1] == '[' {
				if alt, dest, end, ok := scan.parseLinkOrImage(s, i+1); ok {
					ib.appendImage(unescapeMarkdown(alt), dest, cur)
					i = end
					continue
				}
				if streaming {
					if alt, ok := parseStreamingUnclosedLinkLabel(s, i+1); ok {
						ib.appendSpan(imageFallbackLabel(unescapeMarkdown(alt), ""), cur)
						i = n
						continue
					}
				}
				ib.appendSpan("!", cur)
				i++
				continue
			}

			// Inline link: [label](url).
			if ch == '[' && !inLink {
				if label, dest, end, ok := scan.parseLinkOrImage(s, i); ok {
					resolved := resolveMarkdownURL(baseURL, dest)
					linkSt := cur
					if th.Primary.IsSet() {
						linkSt.fg = th.Primary
					}
					linkSt.attrs |= AttrUnderline
					if resolved != "" {
						linkSt.linkURL = resolved
					}
					walk(label, linkSt, true, depth+1)
					i = end
					continue
				}
				if streaming {
					if label, ok := parseStreamingUnclosedLinkLabel(s, i); ok {
						linkSt := cur
						if th.Primary.IsSet() {
							linkSt.fg = th.Primary
						}
						linkSt.attrs |= AttrUnderline
						walk(label, linkSt, true, depth+1)
						i = n
						continue
					}
				}
			}

			// Angle-bracket autolink: <https://...> or <mailto:...>.
			if ch == '<' && !inLink {
				if display, href, end, ok := parseAngleAutolink(s, i); ok {
					if strings.IndexByte(s[i:end], '`') >= 0 {
						scan.invalidateTickCaches()
					}
					linkSt := cur
					if th.Primary.IsSet() {
						linkSt.fg = th.Primary
					}
					linkSt.attrs |= AttrUnderline
					if href != "" {
						linkSt.linkURL = href
					}
					ib.appendSpan(display, linkSt)
					i = end
					continue
				}
			}

			// GFM bare autolink: https://..., http://..., www....
			if (ch == 'h' || ch == 'w') && !inLink && isAutolinkBoundary(s, i) {
				if display, href, end, ok := parseBareAutolink(s, i); ok {
					if strings.IndexByte(s[i:end], '`') >= 0 {
						scan.invalidateTickCaches()
					}
					linkSt := cur
					if th.Primary.IsSet() {
						linkSt.fg = th.Primary
					}
					linkSt.attrs |= AttrUnderline
					if href != "" {
						linkSt.linkURL = href
					}
					ib.appendSpan(display, linkSt)
					i = end
					continue
				}
			}

			// GFM strikethrough: ~~text~~.
			if ch == '~' && i+1 < n && s[i+1] == '~' {
				if i+2 < n && !isInlineSpace(s[i+2]) {
					if closeIdx, ok := scan.findClosingDelim(s, i+2, "~~", false, false); ok {
						st := cur
						st.attrs |= AttrStrikethrough
						walk(s[i+2:closeIdx], st, inLink, depth+1)
						i = closeIdx + 2
						continue
					}
					if streaming {
						st := cur
						st.attrs |= AttrStrikethrough
						walk(trimTrailingPartialDelim(s[i+2:], '~', 2), st, inLink, depth+1)
						i = n
						continue
					}
				} else if streaming && i+2 == n && (i == 0 || isInlineSpace(s[i-1])) {
					i = n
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
					if tryLen, closeIdx, ok := scan.matchEmphasis(s, i, run, intrawordGuard); ok {
						// While streaming, treat "**word*" or "***word**" at the tail as an
						// in-progress closing delimiter for the full run rather than falling
						// back to a shorter nested delimiter that flashes a stray leading marker.
						if streaming && run >= 2 && tryLen < run && closeIdx+tryLen == n &&
							strings.IndexByte(s[i+run:closeIdx], ch) < 0 {
							st := cur
							switch run {
							case 3:
								st.attrs |= AttrBold | AttrItalic
							case 2:
								st.attrs |= AttrBold
							}
							walk(s[i+run:closeIdx], st, inLink, depth+1)
							i = n
							continue
						}
						inner := s[i+tryLen : closeIdx]
						st := cur
						switch tryLen {
						case 3:
							st.attrs |= AttrBold | AttrItalic
						case 2:
							st.attrs |= AttrBold
						default:
							st.attrs |= AttrItalic
						}
						walk(inner, st, inLink, depth+1)
						i = closeIdx + tryLen
						continue
					}
					if streaming && run <= 3 {
						if i+run == n && (i == 0 || isInlineSpace(s[i-1])) {
							i = n
							continue
						}
						if i+run < n && !isInlineSpace(s[i+run]) {
							st := cur
							switch run {
							case 3:
								st.attrs |= AttrBold | AttrItalic
							case 2:
								st.attrs |= AttrBold
							default:
								st.attrs |= AttrItalic
							}
							walk(trimTrailingPartialDelim(s[i+run:], ch, run), st, inLink, depth+1)
							i = n
							continue
						}
					}
					ib.appendSpan(s[i:i+run], cur)
					i += run
					continue
				}
			}

			start := i
			_, sz := utf8.DecodeRuneInString(s[i:])
			i += sz
			for i < n && !isInlineTrigger(s[i]) {
				i++
			}
			ib.appendSpan(s[start:i], cur)
		}
	}

	baseInline := inlineStyle{
		fg:      base.FG,
		bg:      base.BG,
		attrs:   base.Attrs,
		linkURL: base.LinkURL,
	}
	walk(src, baseInline, base.LinkURL != "", 0)
	return ib.finish(base)
}

func trimTrailingPartialDelim(s string, delim byte, openLen int) string {
	if openLen <= 1 || len(s) == 0 {
		return s
	}
	trail := 0
	for trail < len(s) && trail < openLen-1 && s[len(s)-1-trail] == delim {
		trail++
	}
	if trail > 0 && trail < openLen {
		return s[:len(s)-trail]
	}
	return s
}

func parseStreamingUnclosedLinkLabel(s string, openBracket int) (string, bool) {
	n := len(s)
	if openBracket >= n || s[openBracket] != '[' {
		return "", false
	}
	var ticks backtickCache
	depth := 1
	closeBracket := -1
	for i := openBracket + 1; i < n; {
		if s[i] == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
			i += 2
			continue
		}
		if s[i] == '`' {
			j := i
			for j < n && s[j] == '`' {
				j++
			}
			if _, closeEnd, found := ticks.find(s, j, j-i); found {
				i = closeEnd
				continue
			}
			i = j
			continue
		}
		if s[i] == '[' {
			depth++
		} else if s[i] == ']' {
			depth--
			if depth == 0 {
				closeBracket = i
				break
			}
		}
		i++
	}
	if closeBracket < 0 || closeBracket+1 >= n || s[closeBracket+1] != '(' {
		return "", false
	}
	return s[openBracket+1 : closeBracket], true
}

func (st *inlineScanState) matchEmphasis(s string, i, run int, intrawordGuard bool) (tryLen, closeIdx int, ok bool) {
	n := len(s)
	if run >= 3 && i+3 < n && !isInlineSpace(s[i+3]) {
		if c3, found := st.findClosingDelim(s, i+3, s[i:i+3], intrawordGuard, true); found {
			return 3, c3, true
		}
		// Handle nested openers like ***bold** and italic* or ***italic* and bold**:
		// pick whichever outer delimiter closes later so the inner span stays nested.
		c2, ok2 := st.findClosingDelim(s, i+2, s[i:i+2], intrawordGuard, true)
		c1, ok1 := st.findClosingDelim(s, i+1, s[i:i+1], intrawordGuard, true)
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
		if c2, found := st.findClosingDelim(s, i+2, s[i:i+2], intrawordGuard, false); found {
			return 2, c2, true
		}
	}
	if i+1 < n && !isInlineSpace(s[i+1]) {
		if c1, found := st.findClosingDelim(s, i+1, s[i:i+1], intrawordGuard, true); found {
			return 1, c1, true
		}
	}
	return 0, 0, false
}

func (st *inlineScanState) findClosingDelim(s string, from int, delim string, intrawordGuard, exact bool) (int, bool) {
	n := len(s)
	dlen := len(delim)
	dch := delim[0]
	slot := delimSlot(dch, dlen, exact)
	if slot >= 0 && st.noCloseDelim[slot] {
		return 0, false
	}
	// For * / _ emphasis of length 1 or 2, track balanced inner emphasis of the
	// complementary length (3 - dlen) so shared closing triple runs such as
	// **bold *italic*** or *italic **bold*** split deterministically (inner closes first,
	// outer consumes the trailing dlen delimiters), while unnested **bold***
	// still closes ** on the leading two delimiters.
	trackNested := (dch == '*' || dch == '_') && (dlen == 1 || dlen == 2)
	wantInner := 3 - dlen
	innerDepth := 0
	skippedTriple := false
	sawDualInner := false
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
			if _, closeEnd, ok := st.ticks.find(s, j, j-i); ok {
				i = closeEnd
				continue
			}
			i = j
			continue
		}
		if s[i] == dch {
			if trackNested {
				j := i
				for j < n && s[j] == dch {
					j++
				}
				r := j - i
				canClose := i > from && !isInlineSpace(s[i-1]) && (!intrawordGuard || !isNextWordRune(s, j))
				canOpen := j < n && !isInlineSpace(s[j]) && (!intrawordGuard || !isPrevWordRune(s, i))
				switch {
				case r == dlen && canClose:
					return i, true
				case r == 3 && canClose && innerDepth > 0:
					return j - dlen, true
				case r == wantInner:
					if canClose && innerDepth > 0 {
						innerDepth--
						if canOpen {
							sawDualInner = true
						}
					} else if canOpen {
						innerDepth++
					}
				case !exact && r >= dlen && canClose:
					return i, true
				case exact && r == 3 && canClose && innerDepth == 0:
					skippedTriple = true
				}
				i = j
				continue
			}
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
	if slot >= 0 {
		if !skippedTriple || !sawDualInner {
			st.noCloseDelim[slot] = true
		} else {
			st.dualDelimRescans[slot]++
			if st.dualDelimRescans[slot] >= maxDualDelimRescans {
				st.noCloseDelim[slot] = true
			}
		}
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

func findClosingBackticks(s string, from, limit, ticks int) (int, int, bool) {
	n := len(s)
	if limit > n {
		limit = n
	}
	for i := from; i < limit; {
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

func (st *inlineScanState) parseLinkOrImage(s string, openBracket int) (label, dest string, end int, ok bool) {
	n := len(s)
	if openBracket >= n || s[openBracket] != '[' {
		return "", "", 0, false
	}
	st.initLinks(s)
	if st.noLinks || openBracket >= st.maxLinkClose {
		return "", "", 0, false
	}

	var closeBracket int
	if openBracket < st.bracketScanLimit {
		c, found := st.matchClose[openBracket]
		if !found {
			return "", "", 0, false
		}
		closeBracket = c
	} else {
		stack := []int{openBracket}
		i := openBracket + 1
		matched := false
		for i <= st.maxLinkClose && len(stack) > 0 {
			if s[i] == '\\' && i+1 < n && isMarkdownEscapable(s[i+1]) {
				i += 2
				continue
			}
			if s[i] == '`' {
				j := i
				for j < n && s[j] == '`' {
					j++
				}
				if _, closeEnd, found := st.ticks.find(s, j, j-i); found {
					i = closeEnd
					continue
				}
				i = j
				continue
			}
			switch s[i] {
			case '[':
				stack = append(stack, i)
			case ']':
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top == openBracket {
					closeBracket = i
					matched = true
				} else if i+1 < n && s[i+1] == '(' {
					if st.matchClose == nil {
						st.matchClose = make(map[int]int)
					}
					st.matchClose[top] = i
				}
			}
			i++
		}
		if !matched {
			st.bracketScanLimit = i
			return "", "", 0, false
		}
		if closeBracket+1 >= n || s[closeBracket+1] != '(' {
			st.bracketScanLimit = closeBracket + 1
			return "", "", 0, false
		}
	}

	label = s[openBracket+1 : closeBracket]
	dest, end, ok = parseLinkDestAndTitle(s, closeBracket+1)
	if !ok {
		if openBracket >= st.bracketScanLimit {
			st.bracketScanLimit = closeBracket + 1
		} else if st.matchClose != nil {
			delete(st.matchClose, openBracket)
		}
		return "", "", 0, false
	}
	if strings.IndexByte(s[closeBracket+1:end], '`') >= 0 {
		st.invalidateTickCaches()
	}
	return label, dest, end, true
}

func parseLinkDestAndTitle(s string, openParen int) (dest string, end int, ok bool) {
	n := len(s)
	if openParen >= n || s[openParen] != '(' {
		return "", 0, false
	}
	i := openParen + 1
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= n {
		return "", 0, false
	}

	// Angle-bracketed destination: (<url>)
	if s[i] == '<' {
		i++
		start := i
		for i < n && s[i] != '>' && s[i] != '<' && s[i] != '\n' {
			if s[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			i++
		}
		if i >= n || s[i] != '>' {
			return "", 0, false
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
				if parenDepth > maxLinkParenDepth {
					return "", 0, false
				}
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
	if i < n && (s[i] == '"' || s[i] == '\'' || s[i] == '(') {
		closeCh := s[i]
		if closeCh == '(' {
			closeCh = ')'
		}
		i++
		for i < n && s[i] != closeCh {
			if s[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if closeCh == ')' && s[i] == '(' {
				return "", 0, false
			}
			i++
		}
		if i >= n {
			return "", 0, false
		}
		i++
		for i < n && isInlineSpace(s[i]) {
			i++
		}
	}
	if i >= n || s[i] != ')' {
		return "", 0, false
	}
	return dest, i + 1, true
}

// sanitizeLinkURL rejects any URL containing ASCII C0 (0x00..0x1F), DEL (0x7F),
// or C1 (0x80..0x9F) control characters so untrusted Markdown cannot break out
// of or inject into OSC 8 terminal escape sequences.
func sanitizeLinkURL(raw string) string {
	if raw == "" {
		return ""
	}
	for _, r := range raw {
		if r <= 0x1F || r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			return ""
		}
	}
	return raw
}

func parseAngleAutolink(s string, open int) (display, href string, end int, ok bool) {
	n := len(s)
	j := open + 1
	for j < n {
		b := s[j]
		if b == '>' {
			break
		}
		if b <= 0x20 || b == 0x7F || b == '<' {
			return "", "", 0, false
		}
		j++
	}
	if j <= open+1 || j >= n {
		return "", "", 0, false
	}
	raw := s[open+1 : j]
	if sanitizeLinkURL(raw) == "" {
		return "", "", 0, false
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		return raw, raw, j + 1, true
	case strings.HasPrefix(lower, "mailto:"):
		return raw[7:], raw, j + 1, true
	case strings.ContainsRune(raw, '@') && strings.ContainsRune(raw, '.'):
		return raw, "mailto:" + raw, j + 1, true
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
	for i < len(s) && s[i] > 0x20 && s[i] != 0x7F && s[i] != '<' && s[i] != '>' {
		// Stop before UTF-8 encoded C1 control characters (U+0080..U+009F = 0xC2 0x80..0x9F).
		if s[i] == 0xC2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9F {
			break
		}
		i++
	}
	raw := s[start:i]
	// Count bracket pairs once so trailing bracket trimming runs in O(N).
	openParen, closeParen := 0, 0
	openBrack, closeBrack := 0, 0
	openBrace, closeBrace := 0, 0
	for k := 0; k < len(raw); k++ {
		switch raw[k] {
		case '(':
			openParen++
		case ')':
			closeParen++
		case '[':
			openBrack++
		case ']':
			closeBrack++
		case '{':
			openBrace++
		case '}':
			closeBrace++
		}
	}
	// Trim trailing sentence punctuation and unmatched closing brackets per GFM spec.
	for len(raw) > len(prefix) {
		last := raw[len(raw)-1]
		switch last {
		case '.', ',', '!', '?', ';', ':', '\'', '"':
			raw = raw[:len(raw)-1]
			continue
		case ')':
			if closeParen > openParen {
				closeParen--
				raw = raw[:len(raw)-1]
				continue
			}
		case ']':
			if closeBrack > openBrack {
				closeBrack--
				raw = raw[:len(raw)-1]
				continue
			}
		case '}':
			if closeBrace > openBrace {
				closeBrace--
				raw = raw[:len(raw)-1]
				continue
			}
		}
		break
	}
	if len(raw) <= len(prefix) || (!strings.ContainsRune(raw[len(prefix):], '.') && prefix == "www.") {
		return "", "", 0, false
	}
	href = raw
	if prefix == "www." {
		href = "https://" + raw
	}
	if sanitizeLinkURL(href) == "" {
		return "", "", 0, false
	}
	return raw, href, start + len(raw), true
}

func resolveMarkdownURL(baseURL, raw string) string {
	raw = sanitizeLinkURL(raw)
	if raw == "" {
		return ""
	}
	if baseURL == "" || strings.HasPrefix(raw, "#") {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if ref.IsAbs() {
		return raw
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return raw
	}
	return sanitizeLinkURL(base.ResolveReference(ref).String())
}

// --- Native Matrix Node Renderer ---

type mdRenderCtx struct {
	th              Theme
	baseURL         string
	showLineNumbers bool
	softWrapCode    bool
	streaming       bool
	imageLoader     func(src string) *Framebuffer
	onLinkClick     func(url string)
	highlightCount  *int
}

func (rc mdRenderCtx) renderBlocks(blocks []mdBlock, quoteDepth, listDepth int) []Node {
	if len(blocks) == 0 {
		return nil
	}
	out := make([]Node, 0, len(blocks))
	for i, blk := range blocks {
		childRC := rc
		if childRC.streaming && i < len(blocks)-1 {
			childRC.streaming = false
		}
		key := fmt.Sprintf("b-%d-%d-%d", quoteDepth, listDepth, i)
		node := childRC.renderBlock(blk, quoteDepth, listDepth)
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
		code := blk.code
		if rc.streaming && blk.unclosed {
			code = trimStreamingPartialFence(code, blk.fenceChar, blk.fenceLen)
		}
		return renderCodeBlock(code, blk.lang, rc.showLineNumbers, rc.softWrapCode, nil, th, Style{}, "", rc.highlightCount)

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

func trimStreamingPartialFence(code string, fenceChar byte, fenceLen int) string {
	if fenceLen <= 1 || (fenceChar != '`' && fenceChar != '~') || code == "" {
		return code
	}
	idx := strings.LastIndexByte(code, '\n')
	lastLine := code[idx+1:]
	indent := leadingSpaces(lastLine)
	if indent > 3 || indent >= len(lastLine) || lastLine[indent] != fenceChar {
		return code
	}
	j := indent
	for j < len(lastLine) && lastLine[j] == fenceChar {
		j++
	}
	run := j - indent
	if run >= 1 && run < fenceLen && j == len(lastLine) {
		if idx < 0 {
			return ""
		}
		return code[:idx]
	}
	return code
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

		itemRC := rc
		if itemRC.streaming && i < len(blk.items)-1 {
			itemRC.streaming = false
		}
		bodyNodes := itemRC.renderBlocks(item.children, quoteDepth, listDepth+1)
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
				streamCell := rc.streaming && r == len(blk.rows)-1 && c == cols-1
				parsedRows[r][c] = parseInlineOpts(row[c], bodyText, th, rc.baseURL, streamCell)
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
		weight := float64(min(40, max(4, w+chrome)))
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
	return rc.renderParsedInlines(parseInlineOpts(src, base, rc.th, rc.baseURL, rc.streaming), align)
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
		props := Props{Style: textStyle}
		if rc.onLinkClick != nil && spansContainLink(curSpans) {
			onClick := rc.onLinkClick
			if spansAllLinks(curSpans) {
				props.Style = props.Style.CursorShape(MouseShapePointer)
			}
			props.OnClick = func(ev *MouseEvent) {
				if ev == nil {
					return
				}
				if u := spanLinkAt(ev.CurrentTarget, ev.LocalX, ev.LocalY); u != "" {
					onClick(u)
					ev.StopPropagation()
				}
			}
		}
		nodes = append(nodes, RichText(props, curSpans...))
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
		curSpans = append(curSpans, Span{Text: imageFallbackLabel(it.alt, it.src), Style: it.span.Style.Merge(fallbackStyle)})
	}
	flushSpans()

	if len(nodes) == 1 {
		return nodes[0]
	}
	return Col(Props{Style: NewStyle().WPct(100).GapAll(0)}, nodes...)
}

func spansContainLink(spans []Span) bool {
	for _, sp := range spans {
		if sp.Style.LinkURL != "" {
			return true
		}
	}
	return false
}

func spansAllLinks(spans []Span) bool {
	hasText := false
	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		hasText = true
		if sp.Style.LinkURL == "" {
			return false
		}
	}
	return hasText
}

func spanLinkAt(n *HostNode, localX, localY int) string {
	if n == nil || len(n.spans) == 0 || localX < 0 || localY < 0 {
		return ""
	}
	cr := n.contentRect
	if cr.Empty() || localX >= cr.W || localY >= cr.H {
		return ""
	}
	lineOffset := func(width int) int {
		free := max(0, cr.W-width)
		switch n.style.TextAlign {
		case TextCenter:
			return free / 2
		case TextRight:
			return free
		default:
			return 0
		}
	}
	var lineSpans []Span
	var lineW int
	if n.singleLineSpans {
		if localY != 0 {
			return ""
		}
		lineSpans = n.spans
		lineW = n.spanWidth
	} else {
		lines := wrapStyledSpans(n.spans, n.style, cr.W, n.style.TextWrap)
		if localY >= len(lines) {
			return ""
		}
		lineSpans = lines[localY].spans
		lineW = lines[localY].width
	}
	col := lineOffset(lineW)
	for _, sp := range lineSpans {
		w := StringWidth(sp.Text)
		if localX >= col && localX < col+w {
			if sp.Style.LinkURL != "" {
				return sp.Style.LinkURL
			}
			return n.style.LinkURL
		}
		col += w
	}
	return ""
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
