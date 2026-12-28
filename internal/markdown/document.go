package markdown

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
)

// Document is a document that was read. It is never modified, so it can be shared.
type Document struct {
	Blocks []*Block // The blocks at the top level, in order.

	source    string
	streaming bool
	segments  []segment
	links     map[string]*Link // Link definitions by their label.
}

// segment is a part of the source that stands for a block at the top level, or only for link definitions.
type segment struct {
	start  int          // Offset of its first line.
	sealed int          // Offset that the source has to be the same up to for a block to start here.
	block  *Block       // Nil if there is nothing to show.
	defs   []definition // Link definitions in it.
	uses   map[string]*Link
}

// Parse reads a document. If streaming is set, the content is still being written: what is unfinished at its end, such
// as a code block, a table, a link or emphasis, is read as if the rest of it were there. Escape sequences and control
// characters in content are left out.
func Parse(content string, streaming bool) *Document {
	return (*Document)(nil).Update(content, streaming)
}

// Update returns the document for another version of the content, as [Parse] would. It reads only what comes after the
// part that both versions start with. A block that is the same as in d, at any depth, is the same pointer, so a pointer
// tells whether a block has changed. If nothing has changed, Update returns d. A nil d is an empty document.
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

	// A block is final once another one has started after it, unless what made that one start has changed.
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
			// A link definition elsewhere has changed what the text means, but not what the blocks are.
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

// usesChanged reports whether any of the labels that the segment looked up now leads elsewhere.
func (s *segment) usesChanged(links map[string]*Link) bool {
	for label, was := range s.uses {
		now := links[label]
		if (now == nil) != (was == nil) || now != nil && *now != *was {
			return true
		}
	}
	return false
}

// collectLinks returns the link definitions of the segments. The first one for a label wins.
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

// trimPartialRune returns s without the start of a character at its end that has not been written in full.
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

// commonPrefix returns the number of bytes that a and b have in common at the start.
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

// addOffset returns a+b, where b can be [math.MaxInt].
func addOffset(a, b int) int {
	if b == math.MaxInt {
		return b
	}
	return a + b
}
