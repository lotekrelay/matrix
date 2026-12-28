package uni

import (
	"slices"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
)

// Embedding levels of bidirectional text, as of UAX #9. Text at an even level runs left to right, and at an odd one
// right to left. These are the levels of paragraphs.
const (
	LevelLTR uint8 = 0
	LevelRTL uint8 = 1
)

const bidiMaxDepth = 125

// HasRTL reports whether s has any right-to-left characters or controls for bidirectional text. Without them, a
// left-to-right paragraph is shown in the order that it is written in.
func HasRTL(s string) bool {
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if isRTLOrControl(r) {
			return true
		}
		i += size
	}
	return false
}

// BaseLevel returns the level of a paragraph whose direction is that of its first strong character (UAX #9 rules P2 and
// P3). It is LevelLTR if there is none.
func BaseLevel(s string) uint8 { return firstStrong(s, false) }

// firstStrong is [BaseLevel]. If isolated is true, s begins inside of an isolate, and only what comes before its end
// counts.
func firstStrong(s string, isolated bool) uint8 {
	depth := 0
	for i := 0; i < len(s); {
		if b := s[i]; b < utf8.RuneSelf {
			if depth == 0 && ((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')) {
				return LevelLTR
			}
			i++
			continue
		}
		p, size := bidi.LookupString(s[i:])
		i += max(size, 1)
		switch class := p.Class(); {
		case size == 0:
		case class == bidi.LRI || class == bidi.RLI || class == bidi.FSI:
			depth++
		case class == bidi.PDI:
			if isolated && depth == 0 {
				return LevelLTR
			}
			depth = max(0, depth-1)
		case depth > 0:
		case class == bidi.L:
			return LevelLTR
		case class == bidi.R || class == bidi.AL:
			return LevelRTL
		}
	}
	return LevelLTR
}

// Levels returns the embedding level of every byte of s, whose paragraphs have the level base. The bytes of one
// character have the same one, and a cluster has that of its first character.
func Levels(s string, base uint8) []uint8 {
	levels := make([]uint8, 0, len(s))
	for s != "" {
		end := 0
		for end < len(s) {
			r, size := utf8.DecodeRuneInString(s[end:])
			if IsParagraphSeparator(r) {
				break
			}
			end += size
		}
		runes := paragraphLevels(s[:end], base)
		i := 0
		for at := 0; at < end; i++ {
			_, size := utf8.DecodeRuneInString(s[at:end])
			for range size {
				levels = append(levels, runes[i])
			}
			at += size
		}
		_, size := utf8.DecodeRuneInString(s[end:])
		for range size {
			levels = append(levels, base)
		}
		s = s[end+size:]
	}
	return levels
}

// VisualOrder returns the n clusters of a line in the order that they are shown in, from left to right, by their index
// (UAX #9 rules L1 and L2). A paragraph has the level base, and at returns the first character of a cluster and the
// level it has in its whole paragraph, not in the line alone. A cluster at an odd level is shown as [Mirror] has it.
func VisualOrder(n int, base uint8, at func(i int) (first rune, level uint8)) []int {
	order, levels := make([]int, n), make([]uint8, n)
	for start := 0; start < n; {
		end := start
		for ; end < n; end++ {
			r, level := at(end)
			order[end], levels[end] = end, level
			if IsParagraphSeparator(r) {
				break
			}
		}
		for i := end - 1; i >= start; i-- {
			if r, _ := at(i); !isTrailing(r) {
				break
			}
			levels[i] = base
		}
		reorder(order[start:end], levels)
		start = end + 1
	}
	return order
}

// reorder reverses the runs of clusters at each odd level and above. The levels are by the index in part.
func reorder(part []int, levels []uint8) {
	highest, lowestOdd := uint8(0), uint8(bidiMaxDepth+2)
	for _, i := range part {
		highest = max(highest, levels[i])
		if levels[i]&1 != 0 {
			lowestOdd = min(lowestOdd, levels[i])
		}
	}
	for level := highest; level >= lowestOdd; level-- {
		for i := 0; i < len(part); i++ {
			from := i
			for i < len(part) && levels[part[i]] >= level {
				i++
			}
			slices.Reverse(part[from:i])
		}
	}
}

// isTrailing reports whether a cluster that starts with r gets the level of the paragraph at the end of a line, being
// white space or a control (UAX #9 rule L1).
func isTrailing(r rune) bool {
	p, _ := bidi.LookupRune(r)
	return isBidiSpace(p.Class())
}

func isRTLOrControl(r rune) bool {
	if r < 0x0590 {
		return false
	}
	if r >= 0x0900 && r < 0xFB1D && (r < 0x200F || r > 0x2069) {
		return false
	}
	p, _ := bidi.LookupRune(r)
	class := p.Class()
	return class == bidi.R || class == bidi.AL || isExplicitControl(class)
}

// IsParagraphSeparator reports whether r ends a paragraph of bidirectional text.
func IsParagraphSeparator(r rune) bool {
	switch r {
	case '\n', '\r', '\u001c', '\u001d', '\u001e', '\u0085', '\u2029':
		return true
	}
	return false
}

// paragraphLevels returns the embedding level of every character of a single paragraph.
func paragraphLevels(text string, base uint8) []uint8 {
	classes := make([]bidi.Class, 0, len(text))
	hasExplicit := false
	for i := 0; i < len(text); {
		r, sz := utf8.DecodeRuneInString(text[i:])
		p, _ := bidi.LookupRune(r)
		cls := p.Class()
		classes = append(classes, cls)
		if isExplicitControl(cls) {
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
		levels[i] = base
	}

	var para bidi.Paragraph
	marked := false // text has a mark before it that forces the level of the paragraph.
	if base == LevelRTL {
		_, _ = para.SetString(text, bidi.DefaultDirection(bidi.RightToLeft))
	} else if BaseLevel(text) == LevelRTL {
		// The default direction leaves the level to the first strong character, so that has to be a left-to-right
		// mark.
		marked = true
		_, _ = para.SetString("\u200e" + text)
	} else {
		_, _ = para.SetString(text)
	}
	order, err := para.Order()
	if err != nil || order.NumRuns() == 0 {
		return levels
	}

	var explicit []uint8
	if hasExplicit {
		explicit = explicitLevels(text, classes, base)
	}

	prevStrong := bidi.ON
	for i := range order.NumRuns() {
		run := order.Run(i)
		start, end := run.Pos()
		if marked {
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
			level := base
			if hasExplicit {
				level = explicit[i]
			}
			if level&1 != runParity {
				level++
			}
			levels[i] = level
		}

		// Numbers in right-to-left text have the level above it (UAX #9 rule I1), which package bidi drops where
		// they touch another run that is left-to-right.
		if runParity == 0 && start > 0 && levels[start-1]&1 == 1 && levels[start] < levels[start-1] {
			limit := runEnd
			if hasExplicit {
				first := explicit[start]
				for j := start + 1; j < runEnd; j++ {
					if explicit[j] != first {
						limit = j
						break
					}
				}
			}
			numeric := level2NumericPrefix(classes[start:limit], prevStrong == bidi.AL)
			for j := range numeric {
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
		applyRuleL1(levels, classes, base)
	}
	return levels
}

func isExplicitControl(c bidi.Class) bool {
	switch c {
	case bidi.LRE, bidi.RLE, bidi.LRO, bidi.RLO, bidi.PDF,
		bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
		return true
	}
	return false
}

func explicitLevels(text string, classes []bidi.Class, base uint8) []uint8 {
	type status struct {
		level   uint8
		isolate bool
	}
	exp := make([]uint8, len(classes))
	stack := make([]status, 1, 8)
	stack[0] = status{level: base}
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
			rtl := cls == bidi.RLI || (cls == bidi.FSI && firstStrong(text[at+utf8.RuneLen(r):], true) == LevelRTL)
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

	// Signs such as $ and % before a number are part of it (UAX #9 rule W5), but not after Arabic letters.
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
	return c == bidi.WS || c == bidi.BN || isExplicitControl(c)
}

// applyRuleL1 gives tabs and the white space before them the base level.
func applyRuleL1(levels []uint8, classes []bidi.Class, base uint8) {
	for i, c := range classes {
		if c == bidi.S {
			levels[i] = base
			for j := i - 1; j >= 0 && isBidiSpace(classes[j]); j-- {
				levels[j] = base
			}
		}
	}
}

// Mirror returns cluster as it is shown in right-to-left text, where brackets face the other way.
func Mirror(cluster string) string {
	r, size := utf8.DecodeRuneInString(cluster)
	mirrored := mirrorRune(r)
	if mirrored == r {
		return cluster
	}
	return string(mirrored) + cluster[size:]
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
