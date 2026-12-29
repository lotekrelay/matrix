package markdown

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
)

// Document is a parsed Markdown document. It is immutable and safe to share across goroutines.
type Document struct {
	Blocks []*Block // Top-level blocks in document order.

	source    string
	streaming bool
	segments  []segment
	links     map[string]*Link // Link definitions keyed by normalized label.
}

// segment represents a top-level block (or link-definition-only slice) in the source.
type segment struct {
	start  int          // Source byte offset of the segment's first line.
	sealed int          // Source offset that must remain unchanged for parsing to resume safely at start.
	block  *Block       // Parsed block, or nil if the segment only defines links.
	defs   []definition // Link definitions declared in this segment.
	uses   map[string]*Link
}

// Parse parses Markdown content into a [Document].
// When streaming is true, incomplete constructs at the end of content (such as
// unclosed code fences, tables, links, or emphasis) are closed speculatively.
// Escape sequences and control characters are stripped from content.
func Parse(content string, streaming bool) *Document {
	return (*Document)(nil).Update(content, streaming)
}

// Update incrementally parses a new version of content, producing the same tree as [Parse].
// It reparses only the suffix after the shared prefix and reuses unchanged [Block] pointers
// at every depth so callers can detect changes by pointer equality.
// Update returns d unchanged if neither content nor streaming changed. A nil receiver acts as an empty document.
func (d *Document) Update(content string, streaming bool) *Document {
	if streaming {
		content = trimPartialRune(content)
	}
	source := ansi.StripLines(normalizeNewlines(content))
	if d == nil {
		d = &Document{}
	}
	if source == d.source && streaming == d.streaming {
		return d
	}

	// A segment is final once a following segment starts after it and the bytes that opened that segment are unchanged.
	keep := 0
	prefix := commonPrefix(d.source, source)
	for i := len(d.segments) - 1; i > 0; i-- {
		if d.segments[i].sealed <= prefix {
			keep = i
			break
		}
	}
	resume := 0
	if keep > 0 {
		resume = d.segments[keep].start
	}

	next := &Document{source: source, streaming: streaming}
	nodes := parseBlocks(source[resume:], streaming)
	next.segments = make([]segment, keep, keep+len(nodes))
	copy(next.segments, d.segments)
	for _, n := range nodes {
		seg := segment{start: resume + n.start, sealed: addOffset(resume, n.sealed), defs: n.defs}
		next.segments = append(next.segments, seg)
	}
	next.links = collectLinks(next.segments)

	changed := len(next.segments) != len(d.segments)
	for i := range next.segments {
		seg := &next.segments[i]
		var n *node
		switch {
		case i >= keep:
			n = nodes[i-keep]
		case !seg.usesChanged(next.links):
			continue
		default:
			// A changed link definition elsewhere alters this segment's inlines without changing block boundaries.
			end := len(source)
			if i+1 < len(next.segments) {
				end = next.segments[i+1].start
			}
			n = parseBlocks(source[seg.start:end], false)[0]
		}
		b := builder{links: next.links}
		seg.block = b.block(n)
		seg.uses = b.uses
		var old *Block
		if i < len(d.segments) {
			old = d.segments[i].block
		}
		if seg.block != nil {
			seg.block = seg.block.reuse(old)
		}
		changed = changed || seg.block != old
	}
	if !changed {
		next.Blocks = d.Blocks
		return next
	}
	for _, seg := range next.segments {
		if seg.block != nil {
			next.Blocks = append(next.Blocks, seg.block)
		}
	}
	return next
}

// usesChanged reports whether any link label referenced by s now resolves differently in links.
func (s *segment) usesChanged(links map[string]*Link) bool {
	for label, was := range s.uses {
		now := links[label]
		if (now == nil) != (was == nil) || now != nil && *now != *was {
			return true
		}
	}
	return false
}

// collectLinks merges link definitions across segments, keeping the first definition for each label.
func collectLinks(segments []segment) map[string]*Link {
	var links map[string]*Link
	for _, seg := range segments {
		for _, def := range seg.defs {
			if links == nil {
				links = make(map[string]*Link)
			}
			if links[def.label] == nil {
				links[def.label] = def.link
			}
		}
	}
	return links
}

// trimPartialRune strips any incomplete trailing UTF-8 sequence from s.
func trimPartialRune(s string) string {
	for i := len(s) - 1; i >= max(0, len(s)-utf8.UTFMax); i-- {
		if utf8.RuneStart(s[i]) {
			if !utf8.FullRuneInString(s[i:]) {
				return s[:i]
			}
			break
		}
	}
	return s
}

func normalizeNewlines(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// commonPrefix returns the byte length of the longest common prefix of a and b.
func commonPrefix(a, b string) int {
	n := min(len(a), len(b))
	if a[:n] == b[:n] {
		return n
	}
	i := 0
	for a[i] == b[i] {
		i++
	}
	return i
}

// addOffset returns a+b, preserving [math.MaxInt] as a sentinel value.
func addOffset(a, b int) int {
	if b == math.MaxInt {
		return b
	}
	return a + b
}
