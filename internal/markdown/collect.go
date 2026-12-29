package markdown

import (
	"sort"
	"strings"
)

// collector merges adjacent inline pieces with identical styling into single runs.
type collector struct {
	content Content
	run     Inline // Current run being accumulated; its text is buffered in text.
	text    strings.Builder
}

func (c *collector) add(in Inline) {
	text := in.Text
	in.Text = ""
	if in.Kind != Text || in != c.run {
		c.flush()
		c.run = in
	}
	c.text.WriteString(text)
	if in.Kind != Text {
		c.flush()
	}
}

func (c *collector) flush() {
	run := c.run
	run.Text = c.text.String()
	c.run = Inline{}
	c.text.Reset()
	if run.Kind == Text {
		if run.Link == nil {
			run = c.splitMail(run)
		}
		if run.Text == "" {
			return
		}
	}
	c.content = append(c.content, run)
}

// splitMail turns bare email addresses in run into mailto links and returns the trailing text run.
func (c *collector) splitMail(run Inline) Inline {
	for {
		start, end := scanMail(run.Text)
		if end == 0 {
			return run
		}
		before, mail := run, run
		before.Text, mail.Text = run.Text[:start], run.Text[start:end]
		mail.Link = &Link{URL: "mailto:" + mail.Text}
		if start > 0 {
			c.content = append(c.content, before)
		}
		c.content = append(c.content, mail)
		run.Text = run.Text[end:]
	}
}

// collect converts parsed pieces into merged inline runs.
func (p *inlineParser) collect() Content {
	var c collector
	var styles [styleCount]int32
	var link *Link
	linkEnd := 0
	for i := 0; i < len(p.pieces); i++ {
		part := &p.pieces[i]
		if link != nil && i == linkEnd {
			link = nil
		}
		for s, n := range part.closes {
			styles[s] -= n
		}
		in := Inline{
			Kind: part.kind, Text: part.text, Link: link,
			Emphasis: styles[emphasis] > 0, Strong: styles[strong] > 0, Strikethrough: styles[strikethrough] > 0,
		}
		switch {
		case part.kind == Image:
			in.Text = p.description(i+1, part.end)
			in.Source, in.Title = part.link.URL, part.link.Title
			i = part.end
		case part.link != nil && link == nil:
			link, linkEnd = part.link, part.end
		}
		if in.Text != "" || in.Kind != Text {
			c.add(in)
		}
		for s, n := range part.opens {
			styles[s] += n
		}
	}
	c.flush()
	content := c.content
	for len(content) > 0 && (content[len(content)-1].Kind == SoftBreak || content[len(content)-1].Kind == HardBreak) {
		content = content[:len(content)-1]
	}
	return content
}

// description concatenates the plain text of pieces[start:end] into a single line for an image alt description.
func (p *inlineParser) description(start, end int) string {
	var sb strings.Builder
	for _, part := range p.pieces[start:end] {
		if part.kind == HardBreak {
			sb.WriteByte(' ')
		} else {
			sb.WriteString(part.text)
		}
	}
	return sb.String()
}

// tickIndex indexes backtick runs in text by length for fast closing-delimiter lookup.
type tickIndex struct {
	text string
	runs map[int][]int // Sorted start offsets keyed by run length; lazily populated.
}

// find returns the offset of the first run of exactly length backticks at or after from, or -1.
func (t *tickIndex) find(from, length int) int {
	if t.runs == nil {
		t.runs = make(map[int][]int)
		for i := strings.IndexByte(t.text, '`'); i >= 0 && i < len(t.text); {
			n := runLength(t.text[i:])
			t.runs[n] = append(t.runs[n], i)
			i += n
			next := strings.IndexByte(t.text[i:], '`')
			if next < 0 {
				break
			}
			i += next
		}
	}
	runs := t.runs[length]
	if k := sort.SearchInts(runs, from); k < len(runs) {
		return runs[k]
	}
	return -1
}
