package matrix

import (
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/bidi"
)

// DetectDirection determines the base paragraph direction of text from its
// first strong directional character according to UAX #9 rules P2 and P3.
// Characters inside explicit isolate sequences (LRI, RLI, FSI through matching
// PDI) are skipped, and [DirLTR] is returned when no strong character exists.
func DetectDirection(text string) TextDirection {
	depth := 0
	dir, _ := stepDirection(text, &depth)
	return dir
}

func stepDirection(text string, isolateDepth *int) (TextDirection, bool) {
	depth := *isolateDepth
	for i := 0; i < len(text); {
		b := text[i]
		if b < utf8.RuneSelf {
			if depth == 0 && ((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')) {
				*isolateDepth = depth
				return DirLTR, true
			}
			i++
			continue
		}
		p, sz := bidi.LookupString(text[i:])
		if sz <= 0 {
			i++
			continue
		}
		i += sz
		switch p.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			depth++
		case bidi.PDI:
			if depth > 0 {
				depth--
			}
		case bidi.L:
			if depth == 0 {
				*isolateDepth = depth
				return DirLTR, true
			}
		case bidi.R, bidi.AL:
			if depth == 0 {
				*isolateDepth = depth
				return DirRTL, true
			}
		}
	}
	*isolateDepth = depth
	return DirLTR, false
}

// ReorderBidi reorders text into terminal visual display order according to
// UAX #9, preserving multi-rune grapheme clusters and applying bracket
// mirroring inside right-to-left runs. It returns the reordered string and the
// resolved base direction ([DirLTR] or [DirRTL]).
//
// When dir is [DirLTR] or [DirAuto] and text contains no RTL or bidirectional
// control characters, ReorderBidi returns text untouched without allocating.
func ReorderBidi(text string, dir TextDirection) (visual string, resolved TextDirection) {
	if text == "" {
		if dir == DirRTL {
			return "", DirRTL
		}
		return "", DirLTR
	}
	if dir != DirRTL && !containsRTL(text) {
		return text, DirLTR
	}
	if !hasParagraphSeparator(text) {
		return reorderBidiLine(text, dir)
	}

	var sb strings.Builder
	sb.Grow(len(text))
	resolved = DirLTR
	if dir == DirRTL {
		resolved = DirRTL
	}
	haveResolved := false
	start := 0
	for i := 0; i < len(text); {
		r, sz := utf8.DecodeRuneInString(text[i:])
		if isParagraphSeparator(r) {
			if i > start {
				seg, segDir := reorderBidiLine(text[start:i], dir)
				sb.WriteString(seg)
				if !haveResolved {
					resolved = segDir
					haveResolved = true
				}
			}
			sb.WriteString(text[i : i+sz])
			i += sz
			start = i
			continue
		}
		i += sz
	}
	if start < len(text) {
		seg, segDir := reorderBidiLine(text[start:], dir)
		sb.WriteString(seg)
		if !haveResolved {
			resolved = segDir
		}
	}
	return sb.String(), resolved
}

// ReorderBidiSpans reorders styled inline [Span] runs into terminal visual
// display order according to UAX #9 while preserving each grapheme cluster's
// [Style] and hyperlink URL across run boundaries. It returns the reordered
// spans and the resolved base direction ([DirLTR] or [DirRTL]).
//
// When dir is [DirLTR] or [DirAuto] and no span contains RTL or bidirectional
// control characters, ReorderBidiSpans returns spans untouched without
// allocating.
func ReorderBidiSpans(spans []Span, dir TextDirection) (visual []Span, resolved TextDirection) {
	if len(spans) == 0 {
		if dir == DirRTL {
			return spans, DirRTL
		}
		return spans, DirLTR
	}
	hasRTL := false
	totalBytes := 0
	for i := range spans {
		t := spans[i].Text
		totalBytes += len(t)
		if !hasRTL && containsRTL(t) {
			hasRTL = true
		}
	}
	if totalBytes == 0 {
		if dir == DirRTL {
			return spans, DirRTL
		}
		return spans, DirLTR
	}
	if dir != DirRTL && !hasRTL {
		return spans, DirLTR
	}

	var jb strings.Builder
	jb.Grow(totalBytes)
	spanEnds := make([]int, len(spans))
	for i := range spans {
		jb.WriteString(spans[i].Text)
		spanEnds[i] = jb.Len()
	}
	joined := jb.String()

	type spanCluster struct {
		text    string
		spanIdx int
		level   uint8
		sep     bool
	}

	clusters := make([]spanCluster, 0, len(joined))
	spanIdx := 0
	byteOff := 0
	hasSep := false
	rem := joined
	state := -1
	for len(rem) > 0 {
		var cl string
		cl, rem, _, state = uniseg.FirstGraphemeClusterInString(rem, state)
		for spanIdx < len(spanEnds)-1 && byteOff >= spanEnds[spanIdx] {
			spanIdx++
		}
		r, _ := utf8.DecodeRuneInString(cl)
		sep := isParagraphSeparator(r)
		if sep {
			hasSep = true
		}
		clusters = append(clusters, spanCluster{
			text:    cl,
			spanIdx: spanIdx,
			sep:     sep,
		})
		byteOff += len(cl)
	}

	resolved = DirLTR
	if dir == DirRTL {
		resolved = DirRTL
	}
	applySegment := func(seg []spanCluster, segText string, setResolved *bool) {
		if len(seg) == 0 {
			return
		}
		levels, segDir := computeBidiLevels(segText, dir)
		if !*setResolved {
			resolved = segDir
			*setResolved = true
		}
		baseLevel := uint8(0)
		if segDir == DirRTL {
			baseLevel = 1
		}
		runeIdx := 0
		for i := range seg {
			if runeIdx < len(levels) {
				seg[i].level = levels[runeIdx]
			} else {
				seg[i].level = baseLevel
			}
			runeIdx += utf8.RuneCountInString(seg[i].text)
		}
		reorderClustersL2(seg, func(c spanCluster) uint8 { return c.level })
		for i := range seg {
			if seg[i].level&1 != 0 {
				seg[i].text = mirrorCluster(seg[i].text)
			}
		}
	}

	haveResolved := false
	if !hasSep {
		applySegment(clusters, joined, &haveResolved)
	} else {
		segStart := 0
		segByteStart := 0
		curByte := 0
		for i := range clusters {
			if clusters[i].sep {
				if i > segStart {
					applySegment(clusters[segStart:i], joined[segByteStart:curByte], &haveResolved)
				}
				curByte += len(clusters[i].text)
				segStart = i + 1
				segByteStart = curByte
				continue
			}
			curByte += len(clusters[i].text)
		}
		if segStart < len(clusters) {
			applySegment(clusters[segStart:], joined[segByteStart:], &haveResolved)
		}
	}

	out := make([]Span, 0, len(spans))
	var run strings.Builder
	curSpan := -1
	flush := func() {
		if curSpan >= 0 && run.Len() > 0 {
			out = append(out, Span{
				Text:  run.String(),
				Style: spans[curSpan].Style,
			})
			run.Reset()
		}
	}
	for i := range clusters {
		c := clusters[i]
		if c.spanIdx != curSpan {
			flush()
			curSpan = c.spanIdx
		}
		run.WriteString(c.text)
	}
	flush()
	return out, resolved
}

const bidiMaxDepth = 125

// containsRTL reports whether s contains any right-to-left character (BiDi
// class R or AL) or explicit bidirectional format control. Pure ASCII and
// non-RTL text return false without allocating.
func containsRTL(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return containsRTLFrom(s, i)
		}
	}
	return false
}

func containsRTLFrom(s string, i int) bool {
	for i < len(s) {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		if isRTLOrBidiControl(r) {
			return true
		}
		i += sz
	}
	return false
}

func isRTLOrBidiControl(r rune) bool {
	if r < 0x0590 {
		return false
	}
	if r >= 0x0900 && r < 0xFB1D && (r < 0x200F || r > 0x2069) {
		return false
	}
	p, _ := bidi.LookupRune(r)
	switch p.Class() {
	case bidi.R, bidi.AL,
		bidi.RLE, bidi.RLO, bidi.LRE, bidi.LRO, bidi.PDF,
		bidi.RLI, bidi.LRI, bidi.FSI, bidi.PDI:
		return true
	}
	return false
}

func isBidiControlRune(r rune) bool {
	switch r {
	case '\u061c', '\u200e', '\u200f',
		'\u202a', '\u202b', '\u202c', '\u202d', '\u202e',
		'\u2066', '\u2067', '\u2068', '\u2069':
		return true
	}
	return false
}

func isParagraphSeparator(r rune) bool {
	switch r {
	case '\n', '\r', '\u001c', '\u001d', '\u001e', '\u0085', '\u2029':
		return true
	}
	return false
}

func hasParagraphSeparator(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '\n' || b == '\r' || b == 0x1c || b == 0x1d || b == 0x1e {
			return true
		}
		if b >= utf8.RuneSelf {
			r, sz := utf8.DecodeRuneInString(s[i:])
			if r == '\u0085' || r == '\u2029' {
				return true
			}
			i += sz - 1
		}
	}
	return false
}

func reorderBidiLine(line string, dir TextDirection) (string, TextDirection) {
	if line == "" {
		if dir == DirRTL {
			return "", DirRTL
		}
		return "", DirLTR
	}
	levels, resolved := computeBidiLevels(line, dir)
	baseLevel := uint8(0)
	if resolved == DirRTL {
		baseLevel = 1
	}

	hasOdd := false
	for _, lvl := range levels {
		if lvl&1 != 0 {
			hasOdd = true
			break
		}
	}
	if !hasOdd {
		return line, resolved
	}

	type textCluster struct {
		text  string
		level uint8
	}
	clusters := make([]textCluster, 0, len(levels))
	rem := line
	state := -1
	runeIdx := 0
	for len(rem) > 0 {
		var cl string
		cl, rem, _, state = uniseg.FirstGraphemeClusterInString(rem, state)
		lvl := baseLevel
		if runeIdx < len(levels) {
			lvl = levels[runeIdx]
		}
		clusters = append(clusters, textCluster{text: cl, level: lvl})
		runeIdx += utf8.RuneCountInString(cl)
	}

	reorderClustersL2(clusters, func(c textCluster) uint8 { return c.level })

	var sb strings.Builder
	sb.Grow(len(line))
	for _, c := range clusters {
		if c.level&1 != 0 {
			sb.WriteString(mirrorCluster(c.text))
		} else {
			sb.WriteString(c.text)
		}
	}
	return sb.String(), resolved
}

func computeBidiLevels(text string, dir TextDirection) ([]uint8, TextDirection) {
	detected := DetectDirection(text)
	resolved := detected
	switch dir {
	case DirLTR:
		resolved = DirLTR
	case DirRTL:
		resolved = DirRTL
	}
	baseLevel := uint8(0)
	if resolved == DirRTL {
		baseLevel = 1
	}

	classes := make([]bidi.Class, 0, len(text))
	hasExplicit := false
	for i := 0; i < len(text); {
		r, sz := utf8.DecodeRuneInString(text[i:])
		p, _ := bidi.LookupRune(r)
		cls := p.Class()
		classes = append(classes, cls)
		if isExplicitControlClass(cls) {
			hasExplicit = true
		}
		i += sz
	}
	n := len(classes)
	levels := make([]uint8, n)
	if n == 0 {
		return levels, resolved
	}
	for i := range levels {
		levels[i] = baseLevel
	}

	var para bidi.Paragraph
	syntheticPrefix := false
	if resolved == DirRTL {
		_, _ = para.SetString(text, bidi.DefaultDirection(bidi.RightToLeft))
	} else if detected == DirRTL {
		// Prepend U+200E (LRM) to force paragraph embedding level 0 because
		// x/text/unicode/bidi's DefaultDirection(LeftToRight) leaves the level implicit.
		syntheticPrefix = true
		_, _ = para.SetString("\u200e" + text)
	} else {
		_, _ = para.SetString(text)
	}
	order, err := para.Order()
	if err != nil || order.NumRuns() == 0 {
		return levels, resolved
	}

	var expLevels []uint8
	if hasExplicit {
		expLevels = computeExplicitLevels(classes, baseLevel)
	}

	prevStrong := bidi.ON
	for rIdx := range order.NumRuns() {
		run := order.Run(rIdx)
		start, end := run.Pos()
		if syntheticPrefix {
			if end == 0 {
				continue
			}
			if start == 0 {
				start = 1
			}
			start--
			end--
		}
		runEnd := min(end+1, n)
		if start < 0 || start >= runEnd {
			continue
		}
		runParity := uint8(0)
		if run.Direction() == bidi.RightToLeft {
			runParity = 1
		}
		for i := start; i < runEnd; i++ {
			base := baseLevel
			if hasExplicit {
				base = expLevels[i]
			}
			if base&1 == runParity {
				levels[i] = base
			} else {
				levels[i] = base + 1
			}
		}

		// Recover level+2 numeric runs (UAX #9 Rule I1) that x/text/unicode/bidi
		// merges with adjacent even-level runs when collapsing levels by parity.
		if runParity == 0 && start > 0 && levels[start-1]&1 == 1 && levels[start] < levels[start-1] {
			limit := runEnd
			if hasExplicit {
				startExp := expLevels[start]
				for j := start + 1; j < runEnd; j++ {
					if expLevels[j] != startExp {
						limit = j
						break
					}
				}
			}
			prefLen := level2NumericPrefix(classes[start:limit], prevStrong == bidi.AL)
			for j := range prefLen {
				levels[start+j] = levels[start-1] + 1
			}
		}

		for i := start; i < runEnd; i++ {
			switch classes[i] {
			case bidi.L, bidi.R, bidi.AL:
				prevStrong = classes[i]
			case bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI,
				bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF:
				prevStrong = bidi.ON
			}
		}
	}

	if hasExplicit {
		applyRuleL1(levels, classes, baseLevel)
	}
	return levels, resolved
}

func isExplicitControlClass(c bidi.Class) bool {
	switch c {
	case bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF,
		bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
		return true
	}
	return false
}

func computeExplicitLevels(classes []bidi.Class, baseLevel uint8) []uint8 {
	type status struct {
		level   uint8
		isolate bool
	}
	exp := make([]uint8, len(classes))
	stack := make([]status, 1, 8)
	stack[0] = status{level: baseLevel}
	overflowIsolate := 0
	overflowEmbedding := 0
	validIsolate := 0

	for i, cls := range classes {
		cur := stack[len(stack)-1].level
		switch cls {
		case bidi.RLE, bidi.RLO:
			exp[i] = cur
			next := (cur + 1) | 1
			if next <= bidiMaxDepth && overflowIsolate == 0 && overflowEmbedding == 0 {
				stack = append(stack, status{level: next})
			} else if overflowIsolate == 0 {
				overflowEmbedding++
			}
		case bidi.LRE, bidi.LRO:
			exp[i] = cur
			next := (cur + 2) &^ 1
			if next <= bidiMaxDepth && overflowIsolate == 0 && overflowEmbedding == 0 {
				stack = append(stack, status{level: next})
			} else if overflowIsolate == 0 {
				overflowEmbedding++
			}
		case bidi.RLI, bidi.LRI, bidi.FSI:
			exp[i] = cur
			rtl := cls == bidi.RLI || (cls == bidi.FSI && detectClassDirection(classes[i+1:]) == DirRTL)
			var next uint8
			if rtl {
				next = (cur + 1) | 1
			} else {
				next = (cur + 2) &^ 1
			}
			if next <= bidiMaxDepth && overflowIsolate == 0 && overflowEmbedding == 0 {
				validIsolate++
				stack = append(stack, status{level: next, isolate: true})
			} else {
				overflowIsolate++
			}
		case bidi.PDI:
			if overflowIsolate > 0 {
				overflowIsolate--
			} else if validIsolate > 0 {
				overflowEmbedding = 0
				for len(stack) > 1 && !stack[len(stack)-1].isolate {
					stack = stack[:len(stack)-1]
				}
				if len(stack) > 1 {
					stack = stack[:len(stack)-1]
				}
				validIsolate--
			}
			exp[i] = stack[len(stack)-1].level
		case bidi.PDF:
			exp[i] = cur
			if overflowIsolate == 0 {
				if overflowEmbedding > 0 {
					overflowEmbedding--
				} else if len(stack) > 1 && !stack[len(stack)-1].isolate {
					stack = stack[:len(stack)-1]
				}
			}
		default:
			exp[i] = cur
		}
	}
	return exp
}

func detectClassDirection(classes []bidi.Class) TextDirection {
	depth := 0
	for _, cls := range classes {
		switch cls {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			depth++
		case bidi.PDI:
			if depth == 0 {
				return DirLTR
			}
			depth--
		case bidi.L:
			if depth == 0 {
				return DirLTR
			}
		case bidi.R, bidi.AL:
			if depth == 0 {
				return DirRTL
			}
		}
	}
	return DirLTR
}

func level2NumericPrefix(classes []bidi.Class, prevStrongAL bool) int {
	n := len(classes)
	if n == 0 {
		return 0
	}
	i := 0
	for i < n && classes[i] == bidi.BN {
		i++
	}
	if i >= n {
		return 0
	}

	// Leading ET sequence merges into EN under Rule W5 when not preceded by AL.
	if classes[i] == bidi.ET && !prevStrongAL {
		j := i + 1
		for j < n && (classes[j] == bidi.ET || classes[j] == bidi.NSM || classes[j] == bidi.BN) {
			j++
		}
		if j >= n || classes[j] != bidi.EN {
			return 0
		}
		i = j
	}
	if classes[i] != bidi.EN && classes[i] != bidi.AN {
		return 0
	}

	curType := bidi.AN
	if classes[i] == bidi.EN && !prevStrongAL {
		curType = bidi.EN
	}
	i++
	end := i

	for i < n {
		c := classes[i]
		switch c {
		case bidi.EN:
			if prevStrongAL {
				curType = bidi.AN
			} else {
				curType = bidi.EN
			}
			i++
			end = i
		case bidi.AN:
			curType = bidi.AN
			i++
			end = i
		case bidi.NSM, bidi.BN:
			i++
			end = i
		case bidi.ET:
			if curType != bidi.EN {
				return end
			}
			i++
			end = i
		case bidi.ES:
			if curType != bidi.EN {
				return end
			}
			j := i + 1
			for j < n && classes[j] == bidi.BN {
				j++
			}
			if j < n && classes[j] == bidi.EN {
				i = j + 1
				end = i
			} else {
				return end
			}
		case bidi.CS:
			j := i + 1
			for j < n && classes[j] == bidi.BN {
				j++
			}
			if j < n {
				nextEN := classes[j] == bidi.EN && !prevStrongAL
				nextAN := classes[j] == bidi.AN || (classes[j] == bidi.EN && prevStrongAL)
				if (curType == bidi.EN && nextEN) || (curType == bidi.AN && nextAN) {
					i = j + 1
					end = i
					continue
				}
			}
			return end
		default:
			return end
		}
	}
	return end
}

func applyRuleL1(levels []uint8, classes []bidi.Class, baseLevel uint8) {
	isL1Resettable := func(c bidi.Class) bool {
		switch c {
		case bidi.WS, bidi.FSI, bidi.LRI, bidi.RLI, bidi.PDI,
			bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF, bidi.BN:
			return true
		}
		return false
	}
	for i, c := range classes {
		if c == bidi.S || c == bidi.B {
			levels[i] = baseLevel
			for j := i - 1; j >= 0 && isL1Resettable(classes[j]); j-- {
				levels[j] = baseLevel
			}
		}
	}
	for j := len(classes) - 1; j >= 0 && isL1Resettable(classes[j]); j-- {
		levels[j] = baseLevel
	}
}

func reorderClustersL2[T any](items []T, levelOf func(T) uint8) {
	var maxLevel uint8
	lowestOdd := uint8(bidiMaxDepth + 2)
	for _, item := range items {
		lvl := levelOf(item)
		if lvl > maxLevel {
			maxLevel = lvl
		}
		if lvl&1 != 0 && lvl < lowestOdd {
			lowestOdd = lvl
		}
	}
	if lowestOdd > maxLevel {
		return
	}
	for lvl := int(maxLevel); lvl >= int(lowestOdd); lvl-- {
		for i := 0; i < len(items); i++ {
			if int(levelOf(items[i])) < lvl {
				continue
			}
			end := i + 1
			for end < len(items) && int(levelOf(items[end])) >= lvl {
				end++
			}
			for l, r := i, end-1; l < r; l, r = l+1, r-1 {
				items[l], items[r] = items[r], items[l]
			}
			i = end
		}
	}
}

func mirrorCluster(cluster string) string {
	r, sz := utf8.DecodeRuneInString(cluster)
	mr := mirrorRune(r)
	if mr == r {
		return cluster
	}
	if sz == len(cluster) {
		return string(mr)
	}
	return string(mr) + cluster[sz:]
}

func mirrorRune(r rune) rune {
	switch r {
	case '(':
		return ')'
	case ')':
		return '('
	case '[':
		return ']'
	case ']':
		return '['
	case '{':
		return '}'
	case '}':
		return '{'
	case '<':
		return '>'
	case '>':
		return '<'
	case '«':
		return '»'
	case '»':
		return '«'
	case '‹':
		return '›'
	case '›':
		return '‹'
	}
	if r < utf8.RuneSelf {
		return r
	}
	if prop, _ := bidi.LookupRune(r); prop.IsBracket() {
		if mr, _ := utf8.DecodeRuneInString(bidi.ReverseString(string(r))); mr != utf8.RuneError {
			return mr
		}
	}
	return r
}
