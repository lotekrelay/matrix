package matrix

import (
	"cmp"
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
// each [StyleRange] in order. A range that begins or ends inside a grapheme cluster takes in the
// whole cluster. Out-of-bounds offsets are clamped, empty or inverted ranges are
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
	// cluster returns the ends of the grapheme cluster around offset i, or i twice if one begins there.
	from, to, state := 0, 0, -1
	cluster := func(i int) (int, int) {
		if i == 0 || i == len(s) || s[i-1] < utf8.RuneSelf && s[i] < utf8.RuneSelf && s[i] != '\n' {
			return i, i
		}
		if i < from {
			from, to, state = 0, 0, -1
		}
		for to <= i {
			var text string
			text, _, _, _, state = nextCluster(s[to:], state)
			from, to = to, to+len(text)
		}
		if i == from {
			return i, i
		}
		return from, to
	}
	valid := make([]clampedRange, 0, len(ranges))
	sortedDisjoint := true
	prevEnd := 0
	for _, r := range ranges {
		if r.Start >= r.End {
			continue
		}
		st := clamp(r.Start, 0, len(s))
		en := clamp(r.End, 0, len(s))
		if st >= en {
			continue
		}
		st, _ = cluster(st)
		_, en = cluster(en)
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
		if hasRun && runEnd == a && sameStyle(&runStyle, &st) {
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
// every rune in query matched. Of all the ways to match it takes the one with the highest score, and
// of those the leftmost.
func FuzzyMatch(query, candidate string) (score int, positions []int, ok bool) {
	q := foldQuery(query)
	if len(q) == 0 {
		return 1, nil, true
	}
	if !q.match(candidate) {
		return 0, nil, false
	}
	var few [64]rune
	text := few[:0]
	for _, r := range candidate {
		text = append(text, r)
	}
	n := len(text)
	// best[i*n+j] is the highest score of the first i+1 runes of the query with the last of them at
	// text[j], or 0 if it cannot be there.
	var small [512]int
	best := small[:]
	if len(q)*n > len(best) {
		best = make([]int, len(q)*n)
	}
	hit := func(j int) int {
		if j == 0 || text[j-1] == ' ' || text[j-1] == ':' || text[j-1] == '-' {
			return fuzzyHit + fuzzyWordStart
		}
		return fuzzyHit
	}
	last := 0
	for i, r := range q {
		before := 0 // The best of the row above, up to the column before the last.
		for j := i; j < n; j++ {
			run := 0
			if i > 0 && j > 0 {
				run = best[(i-1)*n+j-1]
				before = max(before, run)
			}
			if foldRune(text[j]) != r || i > 0 && before == 0 {
				continue
			}
			if run > 0 {
				run += fuzzyRun
			}
			best[i*n+j] = hit(j) + max(before, run)
			if i == len(q)-1 && best[i*n+j] > score {
				score, last = best[i*n+j], j
			}
		}
	}
	positions = make([]int, len(q))
	left := score
	for i := len(q) - 1; ; i-- {
		positions[i] = last
		if i == 0 {
			return score, positions, true
		}
		left -= hit(last)
		row := best[(i-1)*n:][:last]
		if last--; row[last] > 0 && row[last]+fuzzyRun == left {
			left = row[last]
		} else {
			last = slices.Index(row, left)
		}
	}
}

// What a matched rune adds to a score, and what it adds more at the start of a word and right behind the
// match before it.
const (
	fuzzyHit       = 10
	fuzzyWordStart = 15
	fuzzyRun       = 12
)

func foldRune(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}
	return unicode.ToLower(r)
}

// rankedText is what a query finds an option of a list or a command by.
type rankedText struct {
	title, group, description string
	keywords                  []string
}

// rankedMatch is an item that a query found, and the runes of its title that match.
type rankedMatch struct {
	index       int
	rank, score int
	positions   []int
}

// Ranks of a match, best last: the description, a keyword or the group, the title, the start of the title or
// of a keyword, and the whole title or a whole keyword.
const (
	rankDescription = iota
	rankKeyword
	rankTitle
	rankPrefix
	rankExact
)

// rankMatches returns the items that match query, best first, or without a query all of them as they are.
// What the user typed in full, or the start of it, outranks letters that only appear in order somewhere in a
// title, so typing the name of an item always finds it first.
func rankMatches(items int, query string, text func(i int) rankedText) []rankedMatch {
	out := make([]rankedMatch, 0, items)
	for i := range items {
		if query == "" {
			out = append(out, rankedMatch{index: i})
		} else if m, ok := text(i).match(query); ok {
			m.index = i
			out = append(out, m)
		}
	}
	if query != "" {
		slices.SortStableFunc(out, func(a, b rankedMatch) int {
			return cmp.Or(cmp.Compare(b.rank, a.rank), cmp.Compare(b.score, a.score))
		})
	}
	return out
}

func (t rankedText) match(query string) (best rankedMatch, ok bool) {
	take := func(rank, score int) {
		if !ok || rank > best.rank || rank == best.rank && score > best.score {
			best.rank, best.score, ok = rank, score, true
		}
	}
	fuzzy := func(rank int, text string) (positions []int) {
		score, positions, matched := FuzzyMatch(query, text)
		if matched {
			take(rank, score)
		}
		return positions
	}
	folded, title := strings.ToLower(query), strings.ToLower(StripANSI(t.title))
	titleBonus := 0
	if title == folded {
		titleBonus = 2
	} else if strings.Contains(title, folded) {
		titleBonus = 1
	}
	// named ranks a name by how much of it the query spells from its start.
	named := func(name string) {
		switch {
		case name == folded:
			take(rankExact, titleBonus)
		case strings.HasPrefix(name, folded):
			// A shorter name that starts with the query is the closer one; ties prefer a title match.
			take(rankPrefix, titleBonus-len(name)*4)
		}
	}
	named(title)
	// Whatever ranks the item, the title shows which of its letters match.
	best.positions = fuzzy(rankTitle, StripANSI(t.title))
	for _, keyword := range t.keywords {
		named(strings.ToLower(keyword))
		fuzzy(rankKeyword, keyword)
	}
	if t.group != "" {
		fuzzy(rankKeyword, StripANSI(t.group)+" "+StripANSI(t.title))
	}
	fuzzy(rankDescription, StripANSI(t.description))
	return best, ok
}

// foldedQuery is what a user searches for, with its case folded.
type foldedQuery []rune

func foldQuery(query string) foldedQuery {
	m := make(foldedQuery, 0, len(query))
	for _, r := range query {
		m = append(m, foldRune(r))
	}
	return m
}

// in returns where s contains the query at or after byte from, or -1.
func (m foldedQuery) in(s string, from int) (start, end int) {
	for i := from; i < len(s) && len(m) > 0; {
		n, at := 0, i
		for n < len(m) && at < len(s) {
			r, size := utf8.DecodeRuneInString(s[at:])
			if foldRune(r) != m[n] {
				break
			}
			at += size
			n++
		}
		if n == len(m) {
			return i, at
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return -1, -1
}

// match reports whether candidate contains the query as a subsequence. Lists and tables keep
// the order of their source, so they filter by it and have no use for a score.
func (m foldedQuery) match(candidate string) bool {
	if len(m) == 0 {
		return true
	}
	i := 0
	for _, r := range candidate {
		if foldRune(r) == m[i] {
			if i++; i == len(m) {
				return true
			}
		}
	}
	return false
}

// styleRuneIndices splits s into minimal [Span] runs applying matched to grapheme clusters
// containing any 0-based rune position in runeIndices and unmatched to all other clusters,
// keeping combining marks attached to their base characters. Unsorted, duplicate, or
// out-of-range indices are handled safely.
func styleRuneIndices(s string, runeIndices []int, matched, unmatched Style) []Span {
	if s == "" {
		return nil
	}
	if len(runeIndices) == 0 || sameStyle(&matched, &unmatched) {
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
	pos = clamp(pos, 0, len(clusters))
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
	pos = clamp(pos, 0, n)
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
