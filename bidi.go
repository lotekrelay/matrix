package matrix

import (
	"iter"
	"slices"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
)

// DetectDirection determines the base paragraph direction of text from its
// first strong directional character according to UAX #9 rules P2 and P3.
// Characters inside explicit isolate sequences (LRI, RLI, FSI through matching
// PDI) are skipped, and [DirLTR] is returned when no strong character exists.
func DetectDirection(text string) TextDirection { return firstStrong(text, false) }

// firstStrong is [DetectDirection]. If isolated, text begins inside an isolate and only what comes before
// its PDI counts.
func firstStrong(text string, isolated bool) TextDirection {
	depth := 0
	for i := 0; i < len(text); {
		if b := text[i]; b < utf8.RuneSelf {
			if depth == 0 && ((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')) {
				return DirLTR
			}
			i++
			continue
		}
		p, size := bidi.LookupString(text[i:])
		i += max(size, 1)
		switch cls := p.Class(); {
		case size == 0:
		case cls == bidi.LRI || cls == bidi.RLI || cls == bidi.FSI:
			depth++
		case cls == bidi.PDI:
			if isolated && depth == 0 {
				return DirLTR
			}
			depth = max(0, depth-1)
		case depth > 0:
		case cls == bidi.L:
			return DirLTR
		case cls == bidi.R || cls == bidi.AL:
			return DirRTL
		}
	}
	return DirLTR
}

// ReorderBidi reorders text into terminal visual display order according to
// UAX #9, preserving multi-rune grapheme clusters and applying bracket
// mirroring inside right-to-left runs. It returns the reordered string and the
// resolved base direction ([DirLTR] or [DirRTL]).
//
// When dir is [DirLTR] or [DirAuto] and text contains no RTL or bidirectional
// control characters, ReorderBidi returns text untouched without allocating.
func ReorderBidi(text string, dir TextDirection) (visual string, resolved TextDirection) {
	if dir != DirRTL && !containsRTL(text) {
		return text, DirLTR
	}
	// Plain text is one span: there is one reordering, and the styled one carries it.
	spans, resolved := ReorderBidiSpans([]Span{{Text: text}}, dir)
	if len(spans) == 0 {
		return "", resolved
	}
	return spans[0].Text, resolved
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
	resolved = DirLTR
	if dir == DirRTL {
		resolved = DirRTL
	} else if !slices.ContainsFunc(spans, func(sp Span) bool { return containsRTL(sp.Text) }) {
		return spans, resolved
	}
	text := joinSpanText(spans)
	toks := make([]textTok, 0, utf8.RuneCountInString(text))
	at, sp, end := 0, -1, 0
	for state := -1; text != ""; {
		var tok textTok
		tok.text, text, tok.r, tok.w, state = nextCluster(text, state)
		for at >= end {
			sp++
			end += len(spans[sp].Text)
		}
		tok.st = &spans[sp].Style
		at += len(tok.text)
		toks = append(toks, tok)
	}
	first := true
	for para := range bidiParagraphs(toks) {
		base := resolveBidi(para, dir)
		if first {
			resolved, first = base, false
		}
		orderBidi(para, base)
	}
	return tokSpans(toks), resolved
}

// level returns the embedding level of a paragraph with base direction d.
func (d TextDirection) level() uint8 {
	if d == DirRTL {
		return 1
	}
	return 0
}

// bidiParagraphs yields the paragraphs of UAX #9 in toks, without the separators between them.
func bidiParagraphs(toks []textTok) iter.Seq[[]textTok] {
	return func(yield func([]textTok) bool) {
		start := 0
		for i := range toks {
			if isParagraphSeparator(toks[i].r) {
				if i > start && !yield(toks[start:i]) {
					return
				}
				start = i + 1
			}
		}
		if start < len(toks) {
			yield(toks[start:])
		}
	}
}

// resolveBidi sets the embedding levels of whole paragraphs and returns their base direction, which is
// that of their first strong character if dir is [DirAuto].
func resolveBidi(toks []textTok, dir TextDirection) TextDirection {
	if dir == DirAuto {
		dir = DetectDirection(joinToks(toks))
	}
	for para := range bidiParagraphs(toks) {
		levels := bidiLevels(joinToks(para), dir)
		at := 0
		for i := range para {
			para[i].level = levels[at]
			at += utf8.RuneCountInString(para[i].text)
		}
	}
	return dir
}

// orderBidi puts the clusters of a line whose levels are resolved in visual order (UAX #9 rules L1, L2 and L4).
func orderBidi(line []textTok, base TextDirection) {
	for part := range bidiParagraphs(line) {
		resetTrailing(part, base.level())
		highest, lowestOdd := uint8(0), uint8(bidiMaxDepth+2)
		for i := range part {
			lvl := part[i].level
			highest = max(highest, lvl)
			if lvl&1 != 0 {
				lowestOdd = min(lowestOdd, lvl)
				part[i].text = mirrorCluster(part[i].text)
			}
		}
		for lvl := highest; lvl >= lowestOdd; lvl-- {
			for i := 0; i < len(part); i++ {
				from := i
				for i < len(part) && part[i].level >= lvl {
					i++
				}
				slices.Reverse(part[from:i])
			}
		}
	}
}

// resetTrailing gives the white space and controls that end a line the base level (UAX #9 rule L1).
func resetTrailing(line []textTok, base uint8) {
	for i := len(line) - 1; i >= 0; i-- {
		if p, _ := bidi.LookupRune(line[i].r); !isBidiSpace(p.Class()) {
			return
		}
		line[i].level = base
	}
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

func isParagraphSeparator(r rune) bool {
	switch r {
	case '\n', '\r', '\u001c', '\u001d', '\u001e', '\u0085', '\u2029':
		return true
	}
	return false
}

// bidiLevels returns the embedding level of every rune of a paragraph with base direction dir.
func bidiLevels(text string, dir TextDirection) []uint8 {
	baseLevel := dir.level()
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
		return levels
	}
	for i := range levels {
		levels[i] = baseLevel
	}

	var para bidi.Paragraph
	syntheticPrefix := false
	if dir == DirRTL {
		_, _ = para.SetString(text, bidi.DefaultDirection(bidi.RightToLeft))
	} else if DetectDirection(text) == DirRTL {
		// Prepend U+200E (LRM) to force paragraph embedding level 0 because
		// x/text/unicode/bidi's DefaultDirection(LeftToRight) leaves the level implicit.
		syntheticPrefix = true
		_, _ = para.SetString("\u200e" + text)
	} else {
		_, _ = para.SetString(text)
	}
	order, err := para.Order()
	if err != nil || order.NumRuns() == 0 {
		return levels
	}

	var expLevels []uint8
	if hasExplicit {
		expLevels = computeExplicitLevels(text, classes, baseLevel)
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
	return levels
}

func isExplicitControlClass(c bidi.Class) bool {
	switch c {
	case bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF,
		bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
		return true
	}
	return false
}

func computeExplicitLevels(text string, classes []bidi.Class, baseLevel uint8) []uint8 {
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

	i := -1
	for at, r := range text {
		i++
		cls := classes[i]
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
			rtl := cls == bidi.RLI || (cls == bidi.FSI && firstStrong(text[at+utf8.RuneLen(r):], true) == DirRTL)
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

// isBidiSpace reports whether rule L1 resets characters of class c.
func isBidiSpace(c bidi.Class) bool {
	return c == bidi.WS || c == bidi.BN || isExplicitControlClass(c)
}

// applyRuleL1 gives tabs and the white space before them the base level.
func applyRuleL1(levels []uint8, classes []bidi.Class, baseLevel uint8) {
	for i, c := range classes {
		if c == bidi.S {
			levels[i] = baseLevel
			for j := i - 1; j >= 0 && isBidiSpace(classes[j]); j-- {
				levels[j] = baseLevel
			}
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
