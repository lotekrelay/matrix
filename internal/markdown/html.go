package markdown

import (
	"strings"
)

// htmlKind classifies CommonMark HTML block types (types 1-7, in specification order),
// determining how each block terminates.
type htmlKind uint8

const (
	notHTML         htmlKind = iota
	htmlVerbatim             // Type 1: raw-text element (<script>, <pre>, <style>, <textarea>) ending at its closing tag.
	htmlComment              // Type 2: comment ending at "-->".
	htmlInstruction          // Type 3: processing instruction ending at "?>".
	htmlDeclaration          // Type 4: declaration ending at ">".
	htmlCDATA                // Type 5: CDATA section ending at "]]>".
	htmlElement              // Type 6: block-level element tag ending at a blank line.
	htmlAnyTag               // Type 7: standalone open or close tag ending at a blank line.
)

func (k htmlKind) endsAtBlank() bool { return k >= htmlElement }

// endsIn reports whether line contains the closing condition for HTML block kind k.
func (k htmlKind) endsIn(line string) bool {
	switch k {
	case htmlVerbatim:
		for {
			i := strings.Index(line, "</")
			if i < 0 {
				return false
			}
			line = line[i+2:]
			if end := strings.IndexByte(line, '>'); end >= 0 && isVerbatimElement(line[:end]) {
				return true
			}
		}
	case htmlComment:
		return strings.Contains(line, "-->")
	case htmlInstruction:
		return strings.Contains(line, "?>")
	case htmlDeclaration:
		return strings.IndexByte(line, '>') >= 0
	case htmlCDATA:
		return strings.Contains(line, "]]>")
	}
	return false
}

func isVerbatimElement(name string) bool {
	switch strings.ToLower(name) {
	case "script", "pre", "style", "textarea":
		return true
	}
	return false
}

var blockElements = func() map[string]bool {
	names := map[string]bool{}
	for name := range strings.FieldsSeq(`address article aside base basefont blockquote body caption center col colgroup
		dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head
		header hr html iframe legend li link main menu menuitem nav noframes ol optgroup option p param search section
		summary table tbody td tfoot th thead title tr track ul`) {
		names[name] = true
	}
	return names
}()

// parseHTMLStart returns the HTML block kind opened by s (which must start with '<'), or notHTML.
func parseHTMLStart(s string, inParagraph bool) htmlKind {
	switch {
	case strings.HasPrefix(s, "<!--"):
		return htmlComment
	case strings.HasPrefix(s, "<?"):
		return htmlInstruction
	case strings.HasPrefix(s, "<![CDATA["):
		return htmlCDATA
	case len(s) > 2 && s[1] == '!' && isLetter(s[2]):
		return htmlDeclaration
	}
	nameStart := 1
	if len(s) > 1 && s[1] == '/' {
		nameStart = 2
	}
	end := nameStart
	for end < len(s) && (isLetter(s[end]) || isDigit(s[end])) {
		end++
	}
	name, after := s[nameStart:end], s[end:]
	atEnd := after == "" || isSpaceOrTab(after[0]) || after[0] == '>'
	if nameStart == 1 && atEnd && isVerbatimElement(name) {
		return htmlVerbatim
	}
	if (atEnd || strings.HasPrefix(after, "/>")) && blockElements[strings.ToLower(name)] {
		return htmlElement
	}
	if !inParagraph {
		if end := scanTag(s); end > 0 && strings.Trim(s[end:], " \t") == "" {
			return htmlAnyTag
		}
	}
	return notHTML
}

// scanTag returns the byte length of the HTML open or close tag at the start of s, or 0.
func scanTag(s string) int {
	i := 1
	isEnd := i < len(s) && s[i] == '/'
	if isEnd {
		i++
	}
	if i >= len(s) || !isLetter(s[i]) {
		return 0
	}
	for i < len(s) && (isLetter(s[i]) || isDigit(s[i]) || s[i] == '-') {
		i++
	}
	for !isEnd {
		next := skipSpace(s, i)
		if next == i || next == len(s) || !isLetter(s[next]) && s[next] != '_' && s[next] != ':' {
			break
		}
		if i = scanAttribute(s, next); i == 0 {
			return 0
		}
	}
	i = skipSpace(s, i)
	if !isEnd && i < len(s) && s[i] == '/' {
		i++
	}
	if i < len(s) && s[i] == '>' {
		return i + 1
	}
	return 0
}

// scanAttribute scans an HTML tag attribute starting at s[i] and returns its end offset, or 0 if malformed.
func scanAttribute(s string, i int) int {
	for i < len(s) && (isLetter(s[i]) || isDigit(s[i]) || strings.IndexByte("_:.-", s[i]) >= 0) {
		i++
	}
	value := skipSpace(s, i)
	if value == len(s) || s[value] != '=' {
		return i
	}
	value = skipSpace(s, value+1)
	if value == len(s) {
		return 0
	}
	if quote := s[value]; quote == '"' || quote == '\'' {
		end := strings.IndexByte(s[value+1:], quote)
		if end < 0 {
			return 0
		}
		return value + 1 + end + 1
	}
	end := value
	for end < len(s) && !isSpace(s[end]) && strings.IndexByte("\"'=<>`", s[end]) < 0 {
		end++
	}
	if end == value {
		return 0
	}
	return end
}

func isLetter(b byte) bool { return b|0x20 >= 'a' && b|0x20 <= 'z' }

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' }

// skipSpace returns the index of the first byte at or after i that is not a space, tab, or newline.
func skipSpace(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	return i
}
