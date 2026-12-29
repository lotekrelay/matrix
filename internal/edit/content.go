package edit

import (
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// content holds an editor's text along with grapheme, word, and line boundary helpers.
// Offset arguments are byte offsets and must lie on grapheme cluster boundaries (see snap).
type content struct {
	value    string
	single   bool // Treats value as a single line regardless of embedded line breaks.
	returns  bool // Reports whether value contains '\r'.
	length   int  // Cached grapheme cluster count when measured is true.
	measured bool // Reports whether length is valid.
}

func newContent(value string, single bool) content {
	return content{value: value, single: single, returns: strings.IndexByte(value, '\r') >= 0}
}

// lineStart returns the starting byte offset of the logical line containing at.
func (c *content) lineStart(at int) int {
	switch {
	case c.single:
		return 0
	case c.returns:
		return strings.LastIndexAny(c.value[:at], "\r\n") + 1
	}
	return strings.LastIndexByte(c.value[:at], '\n') + 1
}

// lineEnd returns the byte offset of the end of the line containing at, excluding its line break.
func (c *content) lineEnd(at int) int {
	end := -1
	switch {
	case c.single:
	case c.returns:
		end = strings.IndexAny(c.value[at:], "\r\n")
	default:
		end = strings.IndexByte(c.value[at:], '\n')
	}
	if end < 0 {
		return len(c.value)
	}
	return at + end
}

// afterBreak returns the starting byte offset of the line after end, or end if at EOF.
func (c *content) afterBreak(end int) int {
	if strings.HasPrefix(c.value[end:], "\r\n") {
		return end + 2
	}
	return min(end+1, len(c.value))
}

// next returns the byte offset of the next grapheme cluster or line break after at.
func (c *content) next(at int) int {
	start, end := c.lineStart(at), c.lineEnd(at)
	if at == end {
		return c.afterBreak(end)
	}
	return start + uni.NextClusterOffset(c.value[start:end], at-start)
}

// prev returns the byte offset of the previous grapheme cluster or line break before at.
func (c *content) prev(at int) int {
	start := c.lineStart(at)
	if at > start {
		return start + uni.PrevCluster(c.value[start:c.lineEnd(at)], at-start)
	}
	if strings.HasSuffix(c.value[:at], "\r\n") {
		return at - 2
	}
	return max(0, at-1)
}

// snap clamps at to [0, len(c.value)] and rounds interior offsets up to the next cluster or CRLF boundary.
func (c *content) snap(at int) int {
	at = min(max(at, 0), len(c.value))
	if at > 0 && at < len(c.value) && c.value[at-1] == '\r' && c.value[at] == '\n' {
		return at + 1
	}
	start := c.lineStart(at)
	from, to := uni.ClusterAt(c.value[start:c.lineEnd(at)], at-start)
	if start+from == at {
		return at
	}
	return start + to
}

// word returns the [from, to) byte range of the word or whitespace run containing at.
// At a line end, it selects the line's final run.
func (c *content) word(at int) (from, to int) {
	start, end := c.lineStart(at), c.lineEnd(at)
	line := c.value[start:end]
	if line == "" {
		return at, at
	}
	from, to = uni.ClusterAt(line, min(at-start, len(line)-1))
	class := uni.ClassOf(line[from:to])
	for from > 0 {
		before := uni.PrevCluster(line, from)
		if uni.ClassOf(line[before:from]) != class {
			break
		}
		from = before
	}
	for to < len(line) {
		after := uni.NextClusterOffset(line, to)
		if uni.ClassOf(line[to:after]) != class {
			break
		}
		to = after
	}
	return start + from, start + to
}

// measure computes and caches the grapheme cluster count of c.value.
func (c *content) measure() int {
	if !c.measured {
		c.length, c.measured = count(c.value), true
	}
	return c.length
}

// splice returns a copy of c with byte range [from, to) replaced by text.
func (c *content) splice(from, to int, text string) content {
	next := newContent(c.value[:from]+text+c.value[to:], c.single)
	if c.measured {
		next.length, next.measured = c.length+c.growth(next.value, from, to), true
	}
	return next
}

// growth returns the net change in grapheme cluster count between c.value and value,
// assuming they differ only within [from, to). It scans only the edited region plus adjacent
// clusters because boundary edits can merge or split neighboring grapheme clusters.
func (c *content) growth(value string, from, to int) int {
	start := c.prev(from)
	same := len(c.value) - to // Unchanged trailing byte count shared by both strings.
	n := 0
	before, after := c.value[start:], value[start:]
	stateBefore, stateAfter := -1, -1
	for len(before) != len(after) || len(before) > same {
		if len(before) >= len(after) {
			_, before, _, stateBefore = uni.NextCluster(before, stateBefore)
			n--
		} else {
			_, after, _, stateAfter = uni.NextCluster(after, stateAfter)
			n++
		}
	}
	return n
}

// limit truncates text to the longest prefix allowed by rules when replacing [from, to).
func (c *content) limit(rules Rules, from, to int, text string) string {
	if rules.MaxLines > 0 && !c.single && strings.IndexByte(text, '\n') >= 0 {
		kept := strings.Count(c.value[:from], "\n") + strings.Count(c.value[to:], "\n")
		text = firstLines(text, max(1, rules.MaxLines-kept))
	}
	if rules.MaxLength > 0 && text != "" {
		room := rules.MaxLength - c.measure() + count(c.value[from:to])
		// Over-fetch slightly because inserted clusters may merge with neighbors, then trim to exact MaxLength.
		text = firstClusters(text, room+3)
		for text != "" {
			value := c.value[:from] + text + c.value[to:]
			if c.length+c.growth(value, from, to) <= rules.MaxLength {
				break
			}
			text = text[:uni.PrevCluster(text, len(text))]
		}
	}
	return text
}

// count returns the number of grapheme clusters in s.
func count(s string) int {
	if n, ok := uni.NarrowWidth(s); ok {
		return n
	}
	n := 0
	for state := -1; s != ""; n++ {
		_, s, _, state = uni.NextCluster(s, state)
	}
	return n
}

// firstClusters returns the prefix of s containing at most n grapheme clusters.
func firstClusters(s string, n int) string {
	rest := s
	for state := -1; n > 0 && rest != ""; n-- {
		_, rest, _, state = uni.NextCluster(rest, state)
	}
	return s[:len(s)-len(rest)]
}

// firstLines returns the prefix of s containing at most n LF-delimited lines.
func firstLines(s string, n int) string {
	at := 0
	for ; n > 0; n-- {
		end := strings.IndexByte(s[at:], '\n')
		if end < 0 {
			return s
		}
		at += end + 1
	}
	return s[:max(0, at-1)]
}

// common returns the lengths of the common prefix and non-overlapping common suffix of a and b,
// backed off to valid UTF-8 rune boundaries.
func common(a, b string) (prefix, suffix int) {
	const block = 1 << 10 // Compare 1 KiB chunks before byte-by-byte scanning.
	n := min(len(a), len(b))
	for prefix+block <= n && a[prefix:prefix+block] == b[prefix:prefix+block] {
		prefix += block
	}
	for prefix < n && a[prefix] == b[prefix] {
		prefix++
	}
	for prefix > 0 && !(runeStart(a, prefix) && runeStart(b, prefix)) {
		prefix--
	}
	a, b = a[prefix:], b[prefix:]
	n -= prefix
	for suffix+block <= n && a[len(a)-suffix-block:len(a)-suffix] == b[len(b)-suffix-block:len(b)-suffix] {
		suffix += block
	}
	for suffix < n && a[len(a)-suffix-1] == b[len(b)-suffix-1] {
		suffix++
	}
	for suffix > 0 && !utf8.RuneStart(a[len(a)-suffix]) {
		suffix--
	}
	return prefix, suffix
}

func runeStart(s string, at int) bool {
	return at == len(s) || utf8.RuneStart(s[at])
}

// unixBreaks normalizes CRLF and CR line endings in s to LF.
func unixBreaks(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// oneLine trims leading and trailing line breaks from s and replaces internal line breaks with spaces.
func oneLine(s string) string {
	return strings.ReplaceAll(strings.Trim(unixBreaks(s), "\n"), "\n", " ")
}
