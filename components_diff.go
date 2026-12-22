package matrix

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DiffMode selects the layout of a [DiffView].
type DiffMode uint8

// DiffMode constants select between unified and side-by-side diff layouts.
const (
	DiffUnified DiffMode = iota // Single-column unified patch layout.
	DiffSplit                   // Side-by-side old/new layout (collapses to unified below SplitMinWidth).
)

// String returns "unified" or "split".
func (m DiffMode) String() string {
	if m == DiffSplit {
		return "split"
	}
	return "unified"
}

// DiffViewProps configures a [DiffView] showing structured line and word diffs.
type DiffViewProps struct {
	Unified       string   // Unified diff patch text (takes precedence over Old/New when non-empty).
	Old           string   // Original text when computing a diff directly.
	New           string   // Updated text when computing a diff directly.
	FileName      string   // Optional header filename; also supplies a language hint for syntax highlighting.
	Mode          DiffMode // Unified (default) or side-by-side split layout.
	SplitMinWidth int      // Minimum width in columns for split mode before auto-collapsing to unified (default 80).
	WordDiff      bool     // Highlight intraline changed segments between paired deleted/inserted lines.
	ShowGutter    *bool    // Show old/new line-number gutters (defaults to true when nil).
	Collapsible   bool     // Allow toggling individual hunks collapsed/expanded via click or keyboard.
	ContextLines  int      // Unchanged context lines around edits when diffing Old/New (default 3; <0 shows all lines).
	ID            string   // Optional element identifier.
	Style         Style    // Container style overrides.
}

// DiffView renders a unified or side-by-side code diff with line-number gutters,
// optional intraline word-diff emphasis, and collapsible hunks.
func DiffView(props DiffViewProps) *Element {
	return diffViewComp(props)
}

const (
	defaultSplitMinWidth = 80
	defaultDiffContext   = 3
	maxMyersLineDist     = 2048
	maxMyersTokenDist    = 512
)

type diffFoldState struct {
	sourceKey string
	folded    map[int]bool
}

type diffHunkHeaderProps struct {
	ID          string
	Header      string
	Summary     string
	Collapsible bool
	Collapsed   bool
	BG          Color
	OnToggle    func()
}

var diffHunkHeaderComp = Component(func(c *Ctx, p diffHunkHeaderProps) Node {
	th := resolveMarkdownTheme(UseTheme(c))
	focus := UseFocus(c, FocusOpts{ID: p.ID, Disabled: !p.Collapsible})

	bg := p.BG
	headerFG := th.Primary
	if p.Collapsible && focus.Visible {
		bg = th.Primary.Alpha(0.24).BlendOver(th.BGInset)
	}

	prefix := ""
	if p.Collapsible {
		if p.Collapsed {
			prefix = "▸ "
		} else {
			prefix = "▾ "
		}
	}

	rowStyle := NewStyle().WPct(100).Align(AlignCenter).BGColor(bg).GapAll(1)
	if p.Collapsible {
		rowStyle = rowStyle.CursorShape(MouseShapePointer)
	}

	props := Props{
		ID:        focus.ID,
		Focusable: p.Collapsible,
		Style:     rowStyle,
	}
	if p.Collapsible && p.OnToggle != nil {
		onToggle := p.OnToggle
		props.OnClick = func(ev *MouseEvent) {
			onToggle()
			if ev != nil {
				ev.StopPropagation()
			}
		}
		props.OnKeyDown = func(ev *KeyEvent) {
			if ev == nil || ev.Mod != ModNone {
				return
			}
			switch ev.Key {
			case KeyEnter, KeySpace:
				onToggle()
			case KeyLeft:
				if !p.Collapsed {
					onToggle()
				}
			case KeyRight:
				if p.Collapsed {
					onToggle()
				}
			default:
				return
			}
			ev.StopPropagation()
			ev.PreventDefault()
		}
	}

	spans := make([]Span, 0, 3)
	if prefix != "" {
		spans = append(spans, Span{Text: prefix, Style: NewStyle().FGColor(headerFG).Bold()})
	}
	spans = append(spans, Span{Text: p.Header, Style: NewStyle().FGColor(headerFG).Bold()})
	if p.Collapsed && p.Summary != "" {
		spans = append(spans, Span{Text: "  " + p.Summary, Style: NewStyle().FGColor(th.FGSecondary).Dim()})
	}
	return Row(props, RichText(Props{Style: NewStyle().WPct(100).NoWrapText().BGColor(bg)}, spans...))
})

var diffViewComp = Memo(func(c *Ctx, p DiffViewProps) Node {
	th := resolveMarkdownTheme(UseTheme(c))
	measureRef, bounds := UseMeasure(c)
	winSize := UseWindowSize(c)

	showGutter := true
	if p.ShowGutter != nil {
		showGutter = *p.ShowGutter
	}

	parsed := UseMemo(c, func() parsedDiff {
		if p.Unified != "" {
			return parseUnifiedDiff(p.Unified)
		}
		return computeLineDiff(p.Old, p.New, p.ContextLines)
	}, p.Unified, p.Old, p.New, p.ContextLines)

	fileName := p.FileName
	if fileName == "" {
		fileName = parsed.fileName
	}
	lang := DetectLanguage(fileName)

	prepared := UseMemo(c, func() []preparedDiffHunk {
		return prepareDiffHunks(parsed.hunks, lang, p.WordDiff, th)
	}, parsed, lang, p.WordDiff, th)

	sourceKey := p.Unified
	if sourceKey == "" {
		sourceKey = p.Old + "\x00" + p.New + "\x00" + strconv.Itoa(p.ContextLines)
	}
	foldState, setFoldState := UseUpdater(c, diffFoldState{})
	var folded map[int]bool
	if foldState.sourceKey == sourceKey {
		folded = foldState.folded
	}

	toggleHunk := func(idx int) {
		setFoldState(func(prev diffFoldState) diffFoldState {
			next := make(map[int]bool)
			if prev.sourceKey == sourceKey {
				maps.Copy(next, prev.folded)
			}
			next[idx] = !next[idx]
			return diffFoldState{sourceKey: sourceKey, folded: next}
		})
	}

	splitMin := p.SplitMinWidth
	if splitMin <= 0 {
		splitMin = defaultSplitMinWidth
	}
	effWidth := bounds.W
	if effWidth <= 0 {
		effWidth = winSize.W
	}
	effectiveMode := p.Mode
	if effectiveMode == DiffSplit && effWidth < splitMin {
		effectiveMode = DiffUnified
	}

	colors := newDiffPalette(th)
	oldW, newW := diffGutterWidths(parsed.hunks)

	children := make([]Node, 0, len(prepared)*2+2)
	if fileName != "" {
		children = append(children, renderDiffFileHeader(fileName, parsed.added, parsed.deleted, th, colors.border))
	}

	if len(prepared) == 0 {
		children = append(children, Text("No changes", NewStyle().FGColor(th.FGSecondary).Italic().NoWrapText()).Key("empty"))
	} else {
		for hIdx, hunk := range prepared {
			isCollapsed := p.Collapsible && folded[hIdx]
			summary := fmt.Sprintf("(+%d -%d, %d lines)", hunk.added, hunk.deleted, len(hunk.lines))
			hdrID := ""
			if p.Collapsible {
				if p.ID != "" {
					hdrID = p.ID + "-hunk-" + strconv.Itoa(hIdx)
				}
			}
			hunkIndex := hIdx
			children = append(children, diffHunkHeaderComp(diffHunkHeaderProps{
				ID:          hdrID,
				Header:      hunk.header,
				Summary:     summary,
				Collapsible: p.Collapsible,
				Collapsed:   isCollapsed,
				BG:          colors.hunkBG,
				OnToggle:    func() { toggleHunk(hunkIndex) },
			}).Key("hunk-hdr-"+strconv.Itoa(hIdx)))

			if isCollapsed {
				continue
			}

			var bodyNodes []Node
			if effectiveMode == DiffSplit {
				bodyNodes = renderSplitHunk(hunk, showGutter, oldW, newW, colors)
			} else {
				bodyNodes = renderUnifiedHunk(hunk, showGutter, oldW, newW, colors)
			}
			children = append(children, Col(Props{
				Key:   "hunk-body-" + strconv.Itoa(hIdx),
				Style: NewStyle().WPct(100),
			}, bodyNodes...))
		}
	}

	st := NewStyle().WPct(100).Col().PadXY(1, 0).Clip().Merge(p.Style)
	if p.Style.Border != BorderNone {
		if !st.BG.IsSet() {
			st.BG = th.BGInset
		}
		if st.BorderColors == ([4]Color{}) {
			st = st.WithBorderColor(th.Border.BlendOver(th.BG))
		}
		return Box(Props{ID: p.ID, Ref: measureRef, Style: st}, children...)
	}
	return Surface(SurfaceProps{
		ID:        p.ID,
		Ref:       measureRef,
		Elevation: -1,
		Rounded:   RadiusMD,
		Style:     st,
	}, children...)
})

type diffPalette struct {
	addBG     Color
	delBG     Color
	addWordBG Color
	delWordBG Color
	hunkBG    Color
	emptyBG   Color
	border    Color
	gutterSt  Style
	addSignSt Style
	delSignSt Style
	ctxSignSt Style
}

func newDiffPalette(th Theme) diffPalette {
	baseBG := th.BGInset
	border := th.Border.BlendOver(baseBG)
	return diffPalette{
		addBG:     th.Success.Alpha(0.14).BlendOver(baseBG),
		delBG:     th.Error.Alpha(0.14).BlendOver(baseBG),
		addWordBG: th.Success.Alpha(0.36).BlendOver(baseBG),
		delWordBG: th.Error.Alpha(0.36).BlendOver(baseBG),
		hunkBG:    th.Primary.Alpha(0.12).BlendOver(baseBG),
		emptyBG:   Mix(baseBG, border, 0.14),
		border:    border,
		gutterSt:  NewStyle().FGColor(th.FGSecondary).Dim(),
		addSignSt: NewStyle().FGColor(th.Success).Bold(),
		delSignSt: NewStyle().FGColor(th.Error).Bold(),
		ctxSignSt: NewStyle().FGColor(th.FGSecondary).Dim(),
	}
}

func renderDiffFileHeader(fileName string, added, deleted int, th Theme, border Color) Node {
	statSpans := make([]Span, 0, 3)
	if added > 0 {
		statSpans = append(statSpans, Span{Text: fmt.Sprintf("+%d", added), Style: NewStyle().FGColor(th.Success).Bold()})
	}
	if deleted > 0 {
		if len(statSpans) > 0 {
			statSpans = append(statSpans, Span{Text: " "})
		}
		statSpans = append(statSpans, Span{Text: fmt.Sprintf("-%d", deleted), Style: NewStyle().FGColor(th.Error).Bold()})
	}

	var right Node
	if len(statSpans) > 0 {
		right = RichText(Props{Style: NewStyle().NoWrapText().Fixed()}, statSpans...)
	}
	return Row(Props{
		Key: "file-hdr",
		Style: NewStyle().WPct(100).Justify(JustifySpaceBetween).Align(AlignCenter).GapAll(1).
			WithBorder(BorderSingle, BorderBottom).WithBorderColor(border),
	},
		Text(fileName, NewStyle().FGColor(th.FGHighlight).Bold().Truncate().Grow(1)),
		right,
	)
}

func diffGutterWidths(hunks []diffHunk) (oldW, newW int) {
	maxOld, maxNew := 1, 1
	for _, h := range hunks {
		for _, ln := range h.lines {
			if ln.oldNum > maxOld {
				maxOld = ln.oldNum
			}
			if ln.newNum > maxNew {
				maxNew = ln.newNum
			}
		}
	}
	return max(2, len(strconv.Itoa(maxOld))), max(2, len(strconv.Itoa(maxNew)))
}

// --- Diff Model, Highlighting & Word-Diff Preparation ---

type diffLineKind uint8

const (
	diffLineContext diffLineKind = iota
	diffLineDelete
	diffLineInsert
)

type diffLine struct {
	kind   diffLineKind
	oldNum int
	newNum int
	text   string
}

type diffHunk struct {
	oldStart int
	oldCount int
	newStart int
	newCount int
	header   string
	section  string
	lines    []diffLine
	added    int
	deleted  int
}

type parsedDiff struct {
	fileName string
	hunks    []diffHunk
	added    int
	deleted  int
}

type byteRange struct {
	start int
	end   int
}

type preparedDiffLine struct {
	kind   diffLineKind
	oldNum int
	newNum int
	spans  []Span
}

type preparedSplitRow struct {
	hasLeft  bool
	hasRight bool
	left     preparedDiffLine
	right    preparedDiffLine
}

type preparedDiffHunk struct {
	header  string
	added   int
	deleted int
	lines   []preparedDiffLine
	split   []preparedSplitRow
}

func prepareDiffHunks(hunks []diffHunk, lang string, wordDiff bool, th Theme) []preparedDiffHunk {
	if len(hunks) == 0 {
		return nil
	}
	colors := newDiffPalette(th)
	out := make([]preparedDiffHunk, len(hunks))

	for hi, h := range hunks {
		var oldSrc, newSrc []string
		oldIdxMap := make([]int, len(h.lines))
		newIdxMap := make([]int, len(h.lines))
		for i, ln := range h.lines {
			oldIdxMap[i] = -1
			newIdxMap[i] = -1
			switch ln.kind {
			case diffLineContext:
				oldIdxMap[i] = len(oldSrc)
				oldSrc = append(oldSrc, ln.text)
				newIdxMap[i] = len(newSrc)
				newSrc = append(newSrc, ln.text)
			case diffLineDelete:
				oldIdxMap[i] = len(oldSrc)
				oldSrc = append(oldSrc, ln.text)
			case diffLineInsert:
				newIdxMap[i] = len(newSrc)
				newSrc = append(newSrc, ln.text)
			}
		}

		var oldHighlighted, newHighlighted [][]Span
		if len(oldSrc) > 0 {
			oldHighlighted = Highlight(strings.Join(oldSrc, "\n"), lang, th)
		}
		if len(newSrc) > 0 {
			newHighlighted = Highlight(strings.Join(newSrc, "\n"), lang, th)
		}

		var wordRanges [][]byteRange
		if wordDiff {
			wordRanges = computeHunkWordRanges(h.lines)
		}

		prepLines := make([]preparedDiffLine, len(h.lines))
		for i, ln := range h.lines {
			var baseSpans []Span
			var lineBG, wordBG Color
			switch ln.kind {
			case diffLineContext:
				if idx := newIdxMap[i]; idx >= 0 && idx < len(newHighlighted) {
					baseSpans = newHighlighted[idx]
				}
			case diffLineDelete:
				if idx := oldIdxMap[i]; idx >= 0 && idx < len(oldHighlighted) {
					baseSpans = oldHighlighted[idx]
				}
				lineBG = colors.delBG
				wordBG = colors.delWordBG
			case diffLineInsert:
				if idx := newIdxMap[i]; idx >= 0 && idx < len(newHighlighted) {
					baseSpans = newHighlighted[idx]
				}
				lineBG = colors.addBG
				wordBG = colors.addWordBG
			}

			var wr []byteRange
			if wordRanges != nil {
				wr = wordRanges[i]
			}
			styled := overlayDiffSpanBG(baseSpans, lineBG, wordBG, wr)
			styled = expandLineSpanTabs(styled)
			prepLines[i] = preparedDiffLine{
				kind:   ln.kind,
				oldNum: ln.oldNum,
				newNum: ln.newNum,
				spans:  styled,
			}
		}

		out[hi] = preparedDiffHunk{
			header:  h.header,
			added:   h.added,
			deleted: h.deleted,
			lines:   prepLines,
			split:   pairSplitRows(prepLines),
		}
	}
	return out
}

func computeHunkWordRanges(lines []diffLine) [][]byteRange {
	ranges := make([][]byteRange, len(lines))
	i := 0
	for i < len(lines) {
		if lines[i].kind != diffLineDelete {
			i++
			continue
		}
		delStart := i
		for i < len(lines) && lines[i].kind == diffLineDelete {
			i++
		}
		delEnd := i
		insStart := i
		for i < len(lines) && lines[i].kind == diffLineInsert {
			i++
		}
		insEnd := i
		pairs := min(delEnd-delStart, insEnd-insStart)
		for k := 0; k < pairs; k++ {
			dr, ir := computeWordDiffRanges(lines[delStart+k].text, lines[insStart+k].text)
			ranges[delStart+k] = dr
			ranges[insStart+k] = ir
		}
	}
	return ranges
}

func pairSplitRows(lines []preparedDiffLine) []preparedSplitRow {
	rows := make([]preparedSplitRow, 0, len(lines))
	i := 0
	for i < len(lines) {
		if lines[i].kind == diffLineContext {
			rows = append(rows, preparedSplitRow{
				hasLeft:  true,
				hasRight: true,
				left:     lines[i],
				right:    lines[i],
			})
			i++
			continue
		}
		delStart := i
		for i < len(lines) && lines[i].kind == diffLineDelete {
			i++
		}
		delEnd := i
		insStart := i
		for i < len(lines) && lines[i].kind == diffLineInsert {
			i++
		}
		insEnd := i
		nDel := delEnd - delStart
		nIns := insEnd - insStart
		count := max(nDel, nIns)
		for k := 0; k < count; k++ {
			var row preparedSplitRow
			if k < nDel {
				row.hasLeft = true
				row.left = lines[delStart+k]
			}
			if k < nIns {
				row.hasRight = true
				row.right = lines[insStart+k]
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func renderUnifiedHunk(hunk preparedDiffHunk, showGutter bool, oldW, newW int, colors diffPalette) []Node {
	nodes := make([]Node, len(hunk.lines))
	blankOld := strings.Repeat(" ", oldW)
	blankNew := strings.Repeat(" ", newW)

	for i, ln := range hunk.lines {
		var rowBG Color
		sign := " "
		signSt := colors.ctxSignSt
		switch ln.kind {
		case diffLineDelete:
			rowBG = colors.delBG
			sign = "-"
			signSt = colors.delSignSt
		case diffLineInsert:
			rowBG = colors.addBG
			sign = "+"
			signSt = colors.addSignSt
		}

		spans := make([]Span, 0, len(ln.spans)+2)
		if showGutter {
			oldStr := blankOld
			if ln.oldNum > 0 {
				oldStr = fmt.Sprintf("%*d", oldW, ln.oldNum)
			}
			newStr := blankNew
			if ln.newNum > 0 {
				newStr = fmt.Sprintf("%*d", newW, ln.newNum)
			}
			gst := colors.gutterSt
			if rowBG.IsSet() {
				gst = gst.BGColor(rowBG)
			}
			spans = append(spans, Span{Text: oldStr + " " + newStr + " │ ", Style: gst})
		}
		sst := signSt
		if rowBG.IsSet() {
			sst = sst.BGColor(rowBG)
		}
		spans = append(spans, Span{Text: sign, Style: sst})
		spans = append(spans, ln.spans...)

		lineSt := NewStyle().WPct(100).NoWrapText()
		if rowBG.IsSet() {
			lineSt = lineSt.BGColor(rowBG)
		}
		nodes[i] = RichText(Props{Key: strconv.Itoa(i), Style: lineSt}, spans...)
	}
	return nodes
}

func renderSplitHunk(hunk preparedDiffHunk, showGutter bool, oldW, newW int, colors diffPalette) []Node {
	nodes := make([]Node, len(hunk.split))
	div := Text("│", NewStyle().FGColor(colors.border).Fixed().NoWrapText())

	renderSide := func(present bool, ln preparedDiffLine, numW int, isRight bool) Node {
		if !present {
			fillerSt := NewStyle().Grow(1).Basis(Cells(0)).Clip().NoWrapText().BGColor(colors.emptyBG)
			return RichText(Props{Style: fillerSt}, Span{Text: " ", Style: NewStyle().BGColor(colors.emptyBG)})
		}
		var paneBG Color
		sign := " "
		signSt := colors.ctxSignSt
		switch ln.kind {
		case diffLineDelete:
			paneBG = colors.delBG
			sign = "-"
			signSt = colors.delSignSt
		case diffLineInsert:
			paneBG = colors.addBG
			sign = "+"
			signSt = colors.addSignSt
		}

		spans := make([]Span, 0, len(ln.spans)+2)
		if showGutter {
			num := ln.oldNum
			if isRight {
				num = ln.newNum
			}
			numStr := strings.Repeat(" ", numW)
			if num > 0 {
				numStr = fmt.Sprintf("%*d", numW, num)
			}
			gst := colors.gutterSt
			if paneBG.IsSet() {
				gst = gst.BGColor(paneBG)
			}
			spans = append(spans, Span{Text: numStr + " │ ", Style: gst})
		}
		sst := signSt
		if paneBG.IsSet() {
			sst = sst.BGColor(paneBG)
		}
		spans = append(spans, Span{Text: sign, Style: sst})
		spans = append(spans, ln.spans...)

		paneSt := NewStyle().Grow(1).Basis(Cells(0)).Clip().NoWrapText()
		if paneBG.IsSet() {
			paneSt = paneSt.BGColor(paneBG)
		}
		return RichText(Props{Style: paneSt}, spans...)
	}

	for i, sr := range hunk.split {
		leftNode := renderSide(sr.hasLeft, sr.left, oldW, false)
		rightNode := renderSide(sr.hasRight, sr.right, newW, true)
		nodes[i] = Row(Props{
			Key:   strconv.Itoa(i),
			Style: NewStyle().WPct(100),
		}, leftNode, div, rightNode)
	}
	return nodes
}

// --- Unified Diff Parser ---

func parseUnifiedDiff(patch string) parsedDiff {
	norm := strings.TrimSuffix(normalizeNewlines(patch), "\n")
	if strings.TrimSpace(norm) == "" {
		return parsedDiff{}
	}
	lines := strings.Split(norm, "\n")

	var out parsedDiff
	var oldFile, newFile string
	var cur *diffHunk
	oldCur, newCur := 0, 0
	oldSeen, newSeen := 0, 0

	flushHunk := func() {
		if cur == nil {
			return
		}
		out.added += cur.added
		out.deleted += cur.deleted
		out.hunks = append(out.hunks, *cur)
		cur = nil
	}

	inOpenHunk := func() bool {
		return cur != nil && (oldSeen < cur.oldCount || newSeen < cur.newCount)
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "@@ ") {
			if os, oc, ns, nc, sec, ok := parseHunkHeader(line); ok {
				flushHunk()
				cur = &diffHunk{
					oldStart: os,
					oldCount: oc,
					newStart: ns,
					newCount: nc,
					header:   line,
					section:  sec,
				}
				oldCur = max(1, os)
				newCur = max(1, ns)
				oldSeen = 0
				newSeen = 0
				continue
			}
		}

		if !inOpenHunk() {
			if strings.HasPrefix(line, "diff --git ") {
				flushHunk()
				continue
			}
			if strings.HasPrefix(line, "--- ") {
				flushHunk()
				if p := parseDiffPath(line[4:]); p != "" {
					oldFile = p
				}
				continue
			}
			if strings.HasPrefix(line, "+++ ") {
				flushHunk()
				if p := parseDiffPath(line[4:]); p != "" {
					newFile = p
				}
				continue
			}
		}

		if cur == nil {
			continue
		}

		if strings.HasPrefix(line, `\ `) {
			// "\ No newline at end of file" metadata marker.
			continue
		}

		if len(line) == 0 {
			if oldSeen < cur.oldCount && newSeen < cur.newCount {
				cur.lines = append(cur.lines, diffLine{
					kind:   diffLineContext,
					oldNum: oldCur,
					newNum: newCur,
					text:   "",
				})
				oldCur++
				newCur++
				oldSeen++
				newSeen++
			}
			continue
		}

		switch line[0] {
		case '+':
			cur.lines = append(cur.lines, diffLine{
				kind:   diffLineInsert,
				newNum: newCur,
				text:   line[1:],
			})
			newCur++
			newSeen++
			cur.added++
		case '-':
			cur.lines = append(cur.lines, diffLine{
				kind:   diffLineDelete,
				oldNum: oldCur,
				text:   line[1:],
			})
			oldCur++
			oldSeen++
			cur.deleted++
		case ' ':
			cur.lines = append(cur.lines, diffLine{
				kind:   diffLineContext,
				oldNum: oldCur,
				newNum: newCur,
				text:   line[1:],
			})
			oldCur++
			newCur++
			oldSeen++
			newSeen++
		}
	}
	flushHunk()

	if newFile != "" {
		out.fileName = newFile
	} else if oldFile != "" {
		out.fileName = oldFile
	}
	return out
}

func parseDiffPath(raw string) string {
	s := raw
	if tab := strings.IndexByte(s, '\t'); tab >= 0 {
		s = s[:tab]
	}
	s = strings.TrimSpace(s)
	if s == "" || s == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(s, "a/") || strings.HasPrefix(s, "b/") {
		s = s[2:]
	}
	return s
}

func parseHunkHeader(line string) (oldStart, oldCount, newStart, newCount int, section string, ok bool) {
	if !strings.HasPrefix(line, "@@ ") {
		return 0, 0, 0, 0, "", false
	}
	rest := line[3:]
	end := strings.Index(rest, " @@")
	if end < 0 {
		return 0, 0, 0, 0, "", false
	}
	ranges := strings.Fields(rest[:end])
	if len(ranges) != 2 {
		return 0, 0, 0, 0, "", false
	}
	os, oc, ok1 := parseHunkRange(ranges[0], '-')
	ns, nc, ok2 := parseHunkRange(ranges[1], '+')
	if !ok1 || !ok2 {
		return 0, 0, 0, 0, "", false
	}
	sec := strings.TrimSpace(rest[end+3:])
	return os, oc, ns, nc, sec, true
}

func parseHunkRange(tok string, prefix byte) (start, count int, ok bool) {
	if len(tok) < 2 || tok[0] != prefix {
		return 0, 0, false
	}
	body := tok[1:]
	if comma := strings.IndexByte(body, ','); comma >= 0 {
		s, err1 := strconv.Atoi(body[:comma])
		c, err2 := strconv.Atoi(body[comma+1:])
		if err1 != nil || err2 != nil || s < 0 || c < 0 {
			return 0, 0, false
		}
		return s, c, true
	}
	s, err := strconv.Atoi(body)
	if err != nil || s < 0 {
		return 0, 0, false
	}
	return s, 1, true
}

// --- Line Diff Engine (Myers SES) ---

type diffOpKind uint8

const (
	diffOpEqual diffOpKind = iota
	diffOpDelete
	diffOpInsert
)

type diffOp struct {
	kind   diffOpKind
	oldIdx int
	newIdx int
}

func splitDiffLines(s string) []string {
	if s == "" {
		return nil
	}
	norm := strings.TrimSuffix(normalizeNewlines(s), "\n")
	if norm == "" && !strings.Contains(s, "\n") && !strings.Contains(s, "\r") {
		return nil
	}
	return strings.Split(norm, "\n")
}

func computeLineDiff(oldText, newText string, contextLines int) parsedDiff {
	oldLines := splitDiffLines(oldText)
	newLines := splitDiffLines(newText)
	if len(oldLines) == 0 && len(newLines) == 0 {
		return parsedDiff{}
	}

	ops := myersDiffStrings(oldLines, newLines, maxMyersLineDist)
	normalizeDiffOpBlocks(ops)

	all := make([]diffLine, len(ops))
	hasChange := false
	for i, op := range ops {
		switch op.kind {
		case diffOpEqual:
			all[i] = diffLine{
				kind:   diffLineContext,
				oldNum: op.oldIdx + 1,
				newNum: op.newIdx + 1,
				text:   oldLines[op.oldIdx],
			}
		case diffOpDelete:
			hasChange = true
			all[i] = diffLine{
				kind:   diffLineDelete,
				oldNum: op.oldIdx + 1,
				text:   oldLines[op.oldIdx],
			}
		case diffOpInsert:
			hasChange = true
			all[i] = diffLine{
				kind:   diffLineInsert,
				newNum: op.newIdx + 1,
				text:   newLines[op.newIdx],
			}
		}
	}
	if !hasChange {
		return parsedDiff{}
	}

	ctx := contextLines
	if ctx == 0 {
		ctx = defaultDiffContext
	}
	return groupDiffHunks(all, ctx)
}

func groupDiffHunks(lines []diffLine, ctx int) parsedDiff {
	if len(lines) == 0 {
		return parsedDiff{}
	}

	type span struct{ start, end int }
	var spans []span
	if ctx < 0 {
		spans = []span{{0, len(lines)}}
	} else {
		for i, ln := range lines {
			if ln.kind == diffLineContext {
				continue
			}
			s := max(0, i-ctx)
			e := min(len(lines), i+ctx+1)
			if len(spans) > 0 && s <= spans[len(spans)-1].end {
				spans[len(spans)-1].end = max(spans[len(spans)-1].end, e)
			} else {
				spans = append(spans, span{s, e})
			}
		}
	}

	var out parsedDiff
	out.hunks = make([]diffHunk, 0, len(spans))
	for _, sp := range spans {
		slice := make([]diffLine, sp.end-sp.start)
		copy(slice, lines[sp.start:sp.end])

		oldStart, oldCount := 0, 0
		newStart, newCount := 0, 0
		added, deleted := 0, 0
		for _, ln := range slice {
			switch ln.kind {
			case diffLineContext:
				if oldStart == 0 {
					oldStart = ln.oldNum
				}
				if newStart == 0 {
					newStart = ln.newNum
				}
				oldCount++
				newCount++
			case diffLineDelete:
				if oldStart == 0 {
					oldStart = ln.oldNum
				}
				oldCount++
				deleted++
			case diffLineInsert:
				if newStart == 0 {
					newStart = ln.newNum
				}
				newCount++
				added++
			}
		}
		if oldCount == 0 {
			for j := sp.start - 1; j >= 0; j-- {
				if lines[j].oldNum > 0 {
					oldStart = lines[j].oldNum
					break
				}
			}
		}
		if newCount == 0 {
			for j := sp.start - 1; j >= 0; j-- {
				if lines[j].newNum > 0 {
					newStart = lines[j].newNum
					break
				}
			}
		}

		header := fmt.Sprintf("@@ -%s +%s @@", formatHunkRange(oldStart, oldCount), formatHunkRange(newStart, newCount))
		out.hunks = append(out.hunks, diffHunk{
			oldStart: oldStart,
			oldCount: oldCount,
			newStart: newStart,
			newCount: newCount,
			header:   header,
			lines:    slice,
			added:    added,
			deleted:  deleted,
		})
		out.added += added
		out.deleted += deleted
	}
	return out
}

func formatHunkRange(start, count int) string {
	if count == 1 {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "," + strconv.Itoa(count)
}

// myersDiffStrings computes a minimal edit script between a and b using Myers'
// O((N+M)D) algorithm with common prefix/suffix trimming and a bounded edit cap.
func myersDiffStrings(a, b []string, maxDist int) []diffOp {
	n, m := len(a), len(b)
	prefix := 0
	for prefix < n && prefix < m && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < n-prefix && suffix < m-prefix && a[n-1-suffix] == b[m-1-suffix] {
		suffix++
	}

	ma := a[prefix : n-suffix]
	mb := b[prefix : m-suffix]
	mn, mm := len(ma), len(mb)

	ops := make([]diffOp, 0, n+m)
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{kind: diffOpEqual, oldIdx: i, newIdx: i})
	}

	switch {
	case mn == 0:
		for j := 0; j < mm; j++ {
			ops = append(ops, diffOp{kind: diffOpInsert, newIdx: prefix + j})
		}
	case mm == 0:
		for i := 0; i < mn; i++ {
			ops = append(ops, diffOp{kind: diffOpDelete, oldIdx: prefix + i})
		}
	default:
		mid := myersMiddle(ma, mb, maxDist)
		for _, op := range mid {
			op.oldIdx += prefix
			op.newIdx += prefix
			ops = append(ops, op)
		}
	}

	for i := 0; i < suffix; i++ {
		ops = append(ops, diffOp{kind: diffOpEqual, oldIdx: n - suffix + i, newIdx: m - suffix + i})
	}
	return ops
}

func myersMiddle(a, b []string, maxDist int) []diffOp {
	n, m := len(a), len(b)
	limit := min(n+m, maxDist)
	v := make([]int, 2*limit+1)
	offset := limit
	trace := make([][]int, 0, min(limit+1, 64))

	foundD := -1
	for d := 0; d <= limit; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if d == 0 {
				x = 0
			} else if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
		snap := make([]int, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)
	}

	if foundD < 0 {
		fallback := make([]diffOp, 0, n+m)
		for i := 0; i < n; i++ {
			fallback = append(fallback, diffOp{kind: diffOpDelete, oldIdx: i})
		}
		for j := 0; j < m; j++ {
			fallback = append(fallback, diffOp{kind: diffOpInsert, newIdx: j})
		}
		return fallback
	}

	rev := make([]diffOp, 0, n+m)
	x, y := n, m
	for d := foundD; d > 0; d-- {
		prev := trace[d-1]
		prevOff := d - 1
		k := x - y
		var prevK int
		if k == -d || (k != d && prev[prevOff+k-1] < prev[prevOff+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prev[prevOff+prevK]
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, diffOp{kind: diffOpEqual, oldIdx: x, newIdx: y})
		}
		if x == prevX {
			y--
			rev = append(rev, diffOp{kind: diffOpInsert, newIdx: y})
		} else {
			x--
			rev = append(rev, diffOp{kind: diffOpDelete, oldIdx: x})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, diffOp{kind: diffOpEqual, oldIdx: x, newIdx: y})
	}

	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// normalizeDiffOpBlocks orders contiguous runs of edits so deletions precede
// insertions, matching standard unified diff grouping and pairing lines cleanly.
func normalizeDiffOpBlocks(ops []diffOp) {
	i := 0
	for i < len(ops) {
		if ops[i].kind == diffOpEqual {
			i++
			continue
		}
		start := i
		for i < len(ops) && ops[i].kind != diffOpEqual {
			i++
		}
		run := ops[start:i]
		hasDel, hasIns := false, false
		ordered := true
		for _, op := range run {
			if op.kind == diffOpDelete {
				if hasIns {
					ordered = false
				}
				hasDel = true
			} else {
				hasIns = true
			}
		}
		if ordered || !hasDel || !hasIns {
			continue
		}
		buf := make([]diffOp, 0, len(run))
		for _, op := range run {
			if op.kind == diffOpDelete {
				buf = append(buf, op)
			}
		}
		for _, op := range run {
			if op.kind == diffOpInsert {
				buf = append(buf, op)
			}
		}
		copy(run, buf)
	}
}

// --- Intraline Word Diff & Span Overlay ---

type diffToken struct {
	text  string
	start int
	end   int
}

func tokenizeDiffLine(s string) []diffToken {
	if s == "" {
		return nil
	}
	var toks []diffToken
	n := len(s)
	for i := 0; i < n; {
		r, sz := utf8.DecodeRuneInString(s[i:])
		start := i
		switch {
		case r == ' ' || r == '\t':
			i += sz
			for i < n && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			i += sz
			for i < n {
				nr, nsz := utf8.DecodeRuneInString(s[i:])
				if !(unicode.IsLetter(nr) || unicode.IsDigit(nr) || nr == '_') {
					break
				}
				i += nsz
			}
		default:
			i += sz
		}
		toks = append(toks, diffToken{text: s[start:i], start: start, end: i})
	}
	return toks
}

func computeWordDiffRanges(oldLine, newLine string) (delRanges, insRanges []byteRange) {
	if oldLine == newLine {
		return nil, nil
	}
	oldToks := tokenizeDiffLine(oldLine)
	newToks := tokenizeDiffLine(newLine)
	if len(oldToks) == 0 && len(newToks) == 0 {
		return nil, nil
	}

	oldStrs := make([]string, len(oldToks))
	for i, t := range oldToks {
		oldStrs[i] = t.text
	}
	newStrs := make([]string, len(newToks))
	for i, t := range newToks {
		newStrs[i] = t.text
	}

	ops := myersDiffStrings(oldStrs, newStrs, maxMyersTokenDist)
	appendRange := func(dst []byteRange, r byteRange) []byteRange {
		if r.start >= r.end {
			return dst
		}
		if len(dst) > 0 && dst[len(dst)-1].end == r.start {
			dst[len(dst)-1].end = r.end
			return dst
		}
		return append(dst, r)
	}

	for _, op := range ops {
		switch op.kind {
		case diffOpDelete:
			t := oldToks[op.oldIdx]
			delRanges = appendRange(delRanges, byteRange{start: t.start, end: t.end})
		case diffOpInsert:
			t := newToks[op.newIdx]
			insRanges = appendRange(insRanges, byteRange{start: t.start, end: t.end})
		}
	}
	return delRanges, insRanges
}

func overlayDiffSpanBG(spans []Span, lineBG, wordBG Color, wordRanges []byteRange) []Span {
	if len(spans) == 0 {
		return nil
	}
	if !lineBG.IsSet() && len(wordRanges) == 0 {
		return spans
	}

	out := make([]Span, 0, len(spans)+len(wordRanges)*2)
	pos := 0
	rIdx := 0
	for _, sp := range spans {
		spStart := pos
		spEnd := pos + len(sp.Text)
		pos = spEnd
		if sp.Text == "" {
			continue
		}

		for rIdx < len(wordRanges) && wordRanges[rIdx].end <= spStart {
			rIdx++
		}
		if rIdx >= len(wordRanges) || wordRanges[rIdx].start >= spEnd || !wordBG.IsSet() {
			st := sp.Style
			if lineBG.IsSet() {
				st = st.BGColor(lineBG)
			}
			out = append(out, Span{Text: sp.Text, Style: st})
			continue
		}

		cur := spStart
		for k := rIdx; k < len(wordRanges) && wordRanges[k].start < spEnd; k++ {
			wr := wordRanges[k]
			ovStart := max(cur, wr.start)
			ovEnd := min(spEnd, wr.end)
			if ovStart > cur {
				st := sp.Style
				if lineBG.IsSet() {
					st = st.BGColor(lineBG)
				}
				out = append(out, Span{Text: sp.Text[cur-spStart : ovStart-spStart], Style: st})
			}
			if ovEnd > ovStart {
				st := sp.Style.BGColor(wordBG)
				out = append(out, Span{Text: sp.Text[ovStart-spStart : ovEnd-spStart], Style: st})
			}
			cur = ovEnd
		}
		if cur < spEnd {
			st := sp.Style
			if lineBG.IsSet() {
				st = st.BGColor(lineBG)
			}
			out = append(out, Span{Text: sp.Text[cur-spStart:], Style: st})
		}
	}
	return out
}
