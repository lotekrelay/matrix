package matrix

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// StyleRange styles the UTF-8 byte interval [Start, End) of a string, matching offsets returned
// by [regexp.Regexp.FindAllStringIndex] and [strings.Index].
type StyleRange struct {
	Start int   // Inclusive UTF-8 byte offset where Style begins
	End   int   // Exclusive UTF-8 byte offset where Style ends
	Style Style // Style merged onto the [Start, End) byte range
}

// StyleRanges splits s into non-overlapping styled [Span] runs starting from base and applying
// each [StyleRange] in order. Out-of-bounds offsets are clamped, empty or inverted ranges are
// skipped, unsorted or overlapping ranges are merged in input order, and adjacent identical styles
// are coalesced.
func StyleRanges(s string, base Style, ranges ...StyleRange) []Span {
	if s == "" {
		return nil
	}
	if len(ranges) == 0 {
		return []Span{{Text: s, Style: base}}
	}

	type clampedRange struct {
		start, end int
		style      Style
	}
	valid := make([]clampedRange, 0, len(ranges))
	sortedDisjoint := true
	prevEnd := 0
	for _, r := range ranges {
		if r.Start >= r.End {
			continue
		}
		st := clampInt(r.Start, 0, len(s))
		en := clampInt(r.End, 0, len(s))
		if st >= en {
			continue
		}
		for st > 0 && st < len(s) && !utf8.RuneStart(s[st]) {
			st--
		}
		for en > 0 && en < len(s) && !utf8.RuneStart(s[en]) {
			en++
		}
		if st < prevEnd {
			sortedDisjoint = false
		}
		prevEnd = en
		valid = append(valid, clampedRange{start: st, end: en, style: r.Style})
	}
	if len(valid) == 0 {
		return []Span{{Text: s, Style: base}}
	}

	var spans []Span
	var runStart, runEnd int
	var runStyle Style
	hasRun := false
	emit := func(a, b int, st Style) {
		if a >= b {
			return
		}
		if hasRun && runEnd == a && runStyle.Equal(st) {
			runEnd = b
			return
		}
		if hasRun {
			spans = append(spans, Span{Text: s[runStart:runEnd], Style: runStyle})
		}
		runStart, runEnd, runStyle, hasRun = a, b, st, true
	}

	if sortedDisjoint {
		pos := 0
		for _, r := range valid {
			if r.start > pos {
				emit(pos, r.start, base)
			}
			emit(r.start, r.end, base.Merge(r.style))
			pos = r.end
		}
		if pos < len(s) {
			emit(pos, len(s), base)
		}
	} else {
		pts := make([]int, 0, len(valid)*2+2)
		pts = append(pts, 0, len(s))
		for _, r := range valid {
			pts = append(pts, r.start, r.end)
		}
		slices.Sort(pts)
		pts = slices.Compact(pts)

		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			st := base
			for _, r := range valid {
				if r.start <= a && r.end >= b {
					st = st.Merge(r.style)
				}
			}
			emit(a, b, st)
		}
	}

	if hasRun {
		spans = append(spans, Span{Text: s[runStart:runEnd], Style: runStyle})
	}
	return spans
}

// FuzzyMatch matches query as a case-insensitive subsequence of candidate, returning a relevance
// score (favoring word-start and consecutive hits), the matched 0-based rune indices, and whether
// every rune in query matched.
func FuzzyMatch(query, candidate string) (score int, positions []int, ok bool) {
	if query == "" {
		return 1, nil, true
	}
	if isASCIIString(query) && isASCIIString(candidate) {
		var stackBuf [64]byte
		qLower := stackBuf[:0]
		if len(query) > len(stackBuf) {
			qLower = make([]byte, 0, len(query))
		}
		for i := range len(query) {
			qLower = append(qLower, lowerASCIIByte(query[i]))
		}
		return fuzzyMatchASCII(qLower, candidate, true)
	}
	return fuzzyMatchRunes([]rune(strings.ToLower(query)), candidate, true)
}

type fuzzyMatcher struct {
	empty  bool
	ascii  bool
	qASCII []byte
	qRunes []rune
}

func newFuzzyMatcher(query string) fuzzyMatcher {
	if query == "" {
		return fuzzyMatcher{empty: true}
	}
	if isASCIIString(query) {
		qa := make([]byte, len(query))
		qr := make([]rune, len(query))
		for i := range len(query) {
			b := lowerASCIIByte(query[i])
			qa[i], qr[i] = b, rune(b)
		}
		return fuzzyMatcher{ascii: true, qASCII: qa, qRunes: qr}
	}
	return fuzzyMatcher{qRunes: []rune(strings.ToLower(query))}
}

func (m fuzzyMatcher) match(candidate string) (score int, ok bool) {
	if m.empty {
		return 1, true
	}
	if m.ascii && isASCIIString(candidate) {
		score, _, ok = fuzzyMatchASCII(m.qASCII, candidate, false)
		return score, ok
	}
	score, _, ok = fuzzyMatchRunes(m.qRunes, candidate, false)
	return score, ok
}

func (m fuzzyMatcher) narrows(prev fuzzyMatcher) bool {
	if prev.empty || m.empty || len(prev.qRunes) > len(m.qRunes) {
		return false
	}
	pi := 0
	for _, r := range m.qRunes {
		if r == prev.qRunes[pi] {
			if pi++; pi == len(prev.qRunes) {
				return true
			}
		}
	}
	return false
}

func fuzzyMatchASCII(qLower []byte, candidate string, wantPos bool) (score int, positions []int, ok bool) {
	qn, cn := len(qLower), len(candidate)
	if cn < qn {
		return 0, nil, false
	}
	qi, prevMatch := 0, -2
	for ci := range cn {
		if lowerASCIIByte(candidate[ci]) == qLower[qi] {
			score += 10
			if ci == 0 || candidate[ci-1] == ' ' || candidate[ci-1] == ':' || candidate[ci-1] == '-' {
				score += 15
			}
			if ci == prevMatch+1 {
				score += 12
			}
			prevMatch = ci
			if qi++; qi == qn {
				ok = true
				break
			}
		}
	}
	if !ok || !wantPos {
		return score, nil, ok
	}
	positions = make([]int, qn)
	for ci, pi := 0, 0; ci < cn && pi < qn; ci++ {
		if lowerASCIIByte(candidate[ci]) == qLower[pi] {
			positions[pi] = ci
			pi++
		}
	}
	return score, positions, true
}

func fuzzyMatchRunes(qr []rune, candidate string, wantPos bool) (score int, positions []int, ok bool) {
	qn := len(qr)
	if qn == 0 {
		return 1, nil, true
	}
	qi, prevMatch, ci := 0, -2, 0
	var prevRune rune
	for _, r := range candidate {
		if unicode.ToLower(r) == qr[qi] {
			score += 10
			if ci == 0 || prevRune == ' ' || prevRune == ':' || prevRune == '-' {
				score += 15
			}
			if ci == prevMatch+1 {
				score += 12
			}
			prevMatch = ci
			if qi++; qi == qn {
				ok = true
				break
			}
		}
		prevRune = r
		ci++
	}
	if !ok || !wantPos {
		return score, nil, ok
	}
	positions = make([]int, qn)
	pi, ci := 0, 0
	for _, r := range candidate {
		if unicode.ToLower(r) == qr[pi] {
			positions[pi] = ci
			if pi++; pi == qn {
				break
			}
		}
		ci++
	}
	return score, positions, true
}

// styleRuneIndices splits s into minimal [Span] runs applying matched to grapheme clusters
// containing any 0-based rune position in runeIndices and unmatched to all other clusters,
// keeping combining marks attached to their base characters. Unsorted, duplicate, or
// out-of-range indices are handled safely.
func styleRuneIndices(s string, runeIndices []int, matched, unmatched Style) []Span {
	if s == "" {
		return nil
	}
	if len(runeIndices) == 0 || matched.Equal(unmatched) {
		return []Span{{Text: s, Style: unmatched}}
	}

	idx := runeIndices
	needsNorm := idx[0] < 0
	for i := 1; !needsNorm && i < len(idx); i++ {
		if idx[i] <= idx[i-1] {
			needsNorm = true
		}
	}
	if needsNorm {
		norm := make([]int, 0, len(idx))
		for _, p := range idx {
			if p >= 0 {
				norm = append(norm, p)
			}
		}
		if len(norm) == 0 {
			return []Span{{Text: s, Style: unmatched}}
		}
		slices.Sort(norm)
		idx = slices.Compact(norm)
	}

	var spans []Span
	runStart := 0
	curHit := false
	hasCluster := false
	posIdx := 0
	runeIdx := 0
	byteOff := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		clusterEndRune := runeIdx + utf8.RuneCountInString(cluster)
		hit := false
		for posIdx < len(idx) && idx[posIdx] < clusterEndRune {
			hit = true
			posIdx++
		}
		if hasCluster && hit != curHit {
			st := unmatched
			if curHit {
				st = matched
			}
			spans = append(spans, Span{Text: s[runStart:byteOff], Style: st})
			runStart = byteOff
		}
		curHit = hit
		hasCluster = true
		runeIdx = clusterEndRune
		byteOff += len(cluster)
	}
	st := unmatched
	if curHit {
		st = matched
	}
	spans = append(spans, Span{Text: s[runStart:], Style: st})
	return spans
}

type wordClass uint8

const (
	wordSpace  wordClass = iota
	wordIdent            // letters, numbers, underscores/connectors
	wordPunct            // non-connector punctuation
	wordSymbol           // symbols and emoji clusters
)

func classifyWordCluster(cluster string) wordClass {
	if cluster == "" {
		return wordSpace
	}
	// Detect multi-codepoint emoji clusters (ZWJ, VS16, keycaps, skin tones, flags) even when
	// their leading rune is a digit or symbol (such as "1️⃣").
	if len(cluster) > 1 {
		for _, r := range cluster {
			if r == '\u200D' || r == '\uFE0F' || r == '\u20E3' ||
				(r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0x1F1E6 && r <= 0x1F1FF) {
				return wordSymbol
			}
		}
	}
	r, _ := utf8.DecodeRuneInString(cluster)
	switch {
	case unicode.IsSpace(r):
		return wordSpace
	case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || unicode.Is(unicode.Pc, r):
		return wordIdent
	case unicode.IsSymbol(r) || (r >= 0x1F000 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF):
		return wordSymbol
	case unicode.IsPunct(r):
		return wordPunct
	case unicode.IsMark(r):
		return wordIdent
	default:
		return wordPunct
	}
}

// prevWordBoundary returns the grapheme cluster index of the previous UAX #29-style word
// boundary strictly before pos (or 0 if none), skipping preceding whitespace and stepping across
// one contiguous run of word characters, punctuation, or symbols/emoji.
func prevWordBoundary(clusters []string, pos int) int {
	pos = clampInt(pos, 0, len(clusters))
	if pos <= 0 {
		return 0
	}
	for pos > 0 && classifyWordCluster(clusters[pos-1]) == wordSpace {
		pos--
	}
	if pos == 0 {
		return 0
	}
	cls := classifyWordCluster(clusters[pos-1])
	for pos > 0 && classifyWordCluster(clusters[pos-1]) == cls {
		pos--
	}
	return pos
}

// nextWordBoundary returns the grapheme cluster index of the next UAX #29-style word boundary
// strictly after pos (or len(clusters) if none), skipping leading whitespace and stepping across
// one contiguous run of word characters, punctuation, or symbols/emoji.
func nextWordBoundary(clusters []string, pos int) int {
	n := len(clusters)
	pos = clampInt(pos, 0, n)
	if pos >= n {
		return n
	}
	for pos < n && classifyWordCluster(clusters[pos]) == wordSpace {
		pos++
	}
	if pos >= n {
		return n
	}
	cls := classifyWordCluster(clusters[pos])
	for pos < n && classifyWordCluster(clusters[pos]) == cls {
		pos++
	}
	return pos
}
