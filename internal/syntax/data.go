package syntax

import "strings"

func lexJSON(lines []string) [][]token {
	out := make([][]token, len(lines))
	blockDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		var sb lineBuilder
		n := len(line)
		for i := 0; i < n; {
			if blockDepth > 0 {
				start := i
				i, _ = scanBlockComment(line, i, false, &blockDepth)
				sb.add(start, i, tokComment)
				continue
			}
			ch := line[i]
			if i+1 < n && ch == '/' && line[i+1] == '/' {
				sb.add(i, n, tokComment)
				break
			}
			if i+1 < n && ch == '/' && line[i+1] == '*' {
				start := i
				blockDepth = 1
				i, _ = scanBlockComment(line, i+2, false, &blockDepth)
				sb.add(start, i, tokComment)
				continue
			}
			if ch == '"' {
				start := i
				i = scanQuotedString(line, i, '"', quoteEscBackslash)
				j := skipSpaces(line, i)
				if j < n && line[j] == ':' {
					sb.add(start, i, tokKey)
				} else {
					sb.add(start, i, tokStr)
				}
				continue
			}
			if (ch == '-' && i+1 < n && isDigit(line[i+1])) || isDigit(ch) {
				start := i
				if ch == '-' {
					i++
				}
				i = scanNumber(line, i)
				sb.add(start, i, tokNumber)
				continue
			}
			if isIdentStart(ch) {
				start := i
				for i < n && isIdentPart(line[i]) {
					i++
				}
				word := line[start:i]
				if word == "true" || word == "false" || word == "null" {
					sb.add(start, i, tokKeyword)
				} else {
					sb.add(start, i, tokPlain)
				}
				continue
			}
			sb.add(i, i+1, tokPlain)
			i++
		}
		out[li] = sb.tokens
	}
	return out
}

// matchYAMLBlockScalarHeader reports whether s starts (after optional leading spaces/tabs)
// with a valid YAML 1.2 block scalar header such as |, >, |-, |+, |2, >2, |-2, |+2, |2-,
// >2+, followed only by end-of-line or whitespace (and an optional # comment).
// Returns the byte offset of the header token [hdrStart, hdrEnd) relative to s and any
// explicit indentation indicator (1..9, or 0 if omitted).
func matchYAMLBlockScalarHeader(s string) (hdrStart, hdrEnd, explicitIndent int, ok bool) {
	i := skipSpaces(s, 0)
	if i >= len(s) || (s[i] != '|' && s[i] != '>') {
		return 0, 0, 0, false
	}
	hdrStart = i
	i++
	seenChomp := false
	seenIndent := false
	for i < len(s) {
		c := s[i]
		if (c == '-' || c == '+') && !seenChomp {
			seenChomp = true
			i++
			continue
		}
		if c >= '1' && c <= '9' && !seenIndent {
			seenIndent = true
			explicitIndent = int(c - '0')
			i++
			continue
		}
		break
	}
	hdrEnd = i
	if i == len(s) {
		return hdrStart, hdrEnd, explicitIndent, true
	}
	if s[i] != ' ' && s[i] != '\t' {
		return 0, 0, 0, false
	}
	rest := skipSpaces(s, i)
	if rest == len(s) || s[rest] == '#' {
		return hdrStart, hdrEnd, explicitIndent, true
	}
	return 0, 0, 0, false
}

func yamlBlockScalarMinIndent(ownerIndent, explicitIndent int) int {
	if explicitIndent > 0 {
		return ownerIndent + explicitIndent
	}
	return ownerIndent + 1
}

func lexYAML(lines []string) [][]token {
	out := make([][]token, len(lines))
	blockMinIndent := -1

	for li, line := range lines {
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)

		// Continuation of a multi-line block scalar (| or >).
		if blockMinIndent >= 0 {
			if trimmed == "" || indent >= blockMinIndent {
				out[li] = whole(line, tokStr)
				continue
			}
			blockMinIndent = -1
		}

		if trimmed == "---" || trimmed == "..." {
			out[li] = whole(line, tokKeyword)
			continue
		}

		var sb lineBuilder
		n := len(line)
		seenColon := false
		inSeqPrefix := true
		ownerIndent := indent
		for i := 0; i < n; {
			ch := line[i]
			if ch == ' ' || ch == '\t' {
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ch == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
				sb.add(i, n, tokComment)
				break
			}
			if inSeqPrefix && ch == '-' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
				dashCol := i
				sb.add(i, i+1, tokKeyword)
				i++
				if hs, he, expIndent, ok := matchYAMLBlockScalarHeader(line[i:]); ok {
					blockMinIndent = yamlBlockScalarMinIndent(dashCol, expIndent)
					sb.add(i, i+hs, tokPlain)
					sb.add(i+hs, i+he, tokKeyword)
					i += he
					inSeqPrefix = false
				} else {
					ownerIndent = skipSpaces(line, i)
				}
				continue
			}
			inSeqPrefix = false
			if ch == '"' || ch == '\'' {
				start := i
				esc := quoteEscDoubled
				if ch == '"' {
					esc = quoteEscBackslash
				}
				i = scanQuotedString(line, i, ch, esc)
				if !seenColon && i < n && line[i] == ':' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
					sb.add(start, i, tokKey)
				} else {
					sb.add(start, i, tokStr)
				}
				continue
			}
			if (ch == '&' || ch == '*' || ch == '!') && i+1 < n && line[i+1] != ' ' && line[i+1] != '\t' {
				start := i
				i++
				for i < n && line[i] != ' ' && line[i] != '\t' && line[i] != ',' && line[i] != ']' && line[i] != '}' {
					i++
				}
				sb.add(start, i, tokDecorator)
				continue
			}
			if ch == ':' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
				seenColon = true
				sb.add(i, i+1, tokPlain)
				i++
				if hs, he, expIndent, ok := matchYAMLBlockScalarHeader(line[i:]); ok {
					blockMinIndent = yamlBlockScalarMinIndent(ownerIndent, expIndent)
					sb.add(i, i+hs, tokPlain)
					sb.add(i+hs, i+he, tokKeyword)
					i += he
				}
				continue
			}
			if isIdentStart(ch) {
				start := i
				for i < n && (isIdentPart(line[i]) || line[i] == '-' || line[i] == '.' || line[i] == '/') {
					i++
				}
				word := line[start:i]
				switch {
				case !seenColon && i < n && line[i] == ':' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t'):
					sb.add(start, i, tokKey)
				case word == "true" || word == "false" || word == "null" || word == "yes" || word == "no":
					sb.add(start, i, tokKeyword)
				default:
					sb.add(start, i, tokPlain)
				}
				continue
			}
			if (ch == '-' && i+1 < n && isDigit(line[i+1])) || (isDigit(ch) && (i == 0 || !isIdentPart(line[i-1]))) {
				start := i
				if ch == '-' {
					i++
				}
				i = scanNumber(line, i)
				sb.add(start, i, tokNumber)
				continue
			}
			if ch == '~' && seenColon {
				sb.add(i, i+1, tokKeyword)
				i++
				continue
			}
			sb.add(i, i+1, tokPlain)
			i++
		}
		out[li] = sb.tokens
	}
	return out
}

// scanTOMLTableHeader parses a line-leading TOML [table] or [[array_of_tables]] header
// starting at line[lead] == '['. It rejects array syntax (commas, trailing tokens after ']')
// and correctly handles quoted keys containing ']'.
func scanTOMLTableHeader(line string, lead int) (int, bool) {
	n := len(line)
	if lead >= n || line[lead] != '[' {
		return 0, false
	}
	double := lead+1 < n && line[lead+1] == '['
	i := lead + 1
	if double {
		i++
	}
	hasKey := false
	end := 0
	for i < n {
		ch := line[i]
		if ch == '"' {
			i = scanQuotedString(line, i, '"', quoteEscBackslash)
			hasKey = true
			continue
		}
		if ch == '\'' {
			i = scanQuotedString(line, i, '\'', quoteEscNone)
			hasKey = true
			continue
		}
		if ch == ']' {
			if double {
				if i+1 < n && line[i+1] == ']' {
					end = i + 2
					break
				}
				return 0, false
			}
			end = i + 1
			break
		}
		if ch == ' ' || ch == '\t' || ch == '.' {
			i++
			continue
		}
		if isIdentPart(ch) || ch == '-' {
			hasKey = true
			i++
			continue
		}
		return 0, false
	}
	if !hasKey || end == 0 {
		return 0, false
	}
	rest := skipSpaces(line, end)
	if rest < n && line[rest] != '#' {
		return 0, false
	}
	return end, true
}

// scanTOMLBareKeyEnd scans a TOML 1.0 bare or dotted bare key ([A-Za-z0-9_-]+)
// starting at start and reports its end offset and true when followed (after
// optional spaces/tabs) by '=' or '.'. When false, it returns the end offset of
// the scanned contiguous bare-key candidate run so callers do not rescan it.
func scanTOMLBareKeyEnd(line string, start int) (int, bool) {
	n := len(line)
	if start >= n || !(isIdentPart(line[start]) || line[start] == '-') {
		return start, false
	}
	i := start
	for i < n && (isIdentPart(line[i]) || line[i] == '-') {
		i++
	}
	for i < n && line[i] == '.' {
		k := i + 1
		if k >= n || !(isIdentPart(line[k]) || line[k] == '-') {
			break
		}
		for k < n && (isIdentPart(line[k]) || line[k] == '-') {
			k++
		}
		i = k
	}
	j := skipSpaces(line, i)
	if j < n && (line[j] == '=' || line[j] == '.') {
		return i, true
	}
	return i, false
}

func lexTOML(lines []string) [][]token {
	out := make([][]token, len(lines))
	state := lexNormal
	arrayDepth := 0
	braceDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		var sb lineBuilder
		n := len(line)
		i := 0

		// Only line-leading [section] / [[array_of_tables]] outside multi-line strings,
		// arrays, and inline tables are TOML table headers.
		if state == lexNormal && arrayDepth == 0 && braceDepth == 0 {
			lead := skipSpaces(line, 0)
			if lead < n && line[lead] == '[' {
				if end, ok := scanTOMLTableHeader(line, lead); ok {
					sb.add(0, lead, tokPlain)
					sb.add(lead, end, tokKeyword)
					if end < n {
						if hash := strings.IndexByte(line[end:], '#'); hash >= 0 {
							sb.add(end, end+hash, tokPlain)
							sb.add(end+hash, n, tokComment)
						} else {
							sb.add(end, n, tokPlain)
						}
					}
					out[li] = sb.tokens
					continue
				}
			}
		}

		seenEq := false
		bareKeyFailEnd := 0
		for i < n {
			if state == lexTripleDouble || state == lexTripleSingle {
				quote := state.tripleQuote()
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i, quote, quote == '"')
				if closed {
					state = lexNormal
				}
				sb.add(start, i, tokStr)
				continue
			}

			ch := line[i]
			if ch == '#' {
				sb.add(i, n, tokComment)
				break
			}
			if (ch == '"' || ch == '\'') && i+2 < n && line[i+1] == ch && line[i+2] == ch {
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i+3, ch, ch == '"')
				if !closed {
					state = tripleQuoteState(ch)
				}
				sb.add(start, i, tokStr)
				continue
			}
			if ch == '"' || ch == '\'' {
				start := i
				esc := quoteEscNone
				if ch == '"' {
					esc = quoteEscBackslash
				}
				i = scanQuotedString(line, i, ch, esc)
				j := skipSpaces(line, i)
				if (!seenEq || braceDepth > 0) && j < n && (line[j] == '=' || line[j] == '.') {
					sb.add(start, i, tokKey)
				} else {
					sb.add(start, i, tokStr)
				}
				continue
			}
			if ch == '[' {
				arrayDepth++
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ch == ']' {
				if arrayDepth > 0 {
					arrayDepth--
				}
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ch == '{' {
				braceDepth++
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ch == '}' {
				if braceDepth > 0 {
					braceDepth--
				}
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ch == '=' {
				seenEq = true
				sb.add(i, i+1, tokPlain)
				i++
				continue
			}
			if ((!seenEq && arrayDepth == 0) || braceDepth > 0) && i >= bareKeyFailEnd && (isIdentPart(ch) || ch == '-') {
				end, ok := scanTOMLBareKeyEnd(line, i)
				if ok {
					sb.add(i, end, tokKey)
					i = end
					continue
				}
				bareKeyFailEnd = end
			}
			if isIdentStart(ch) {
				start := i
				for i < n && (isIdentPart(line[i]) || line[i] == '-' || line[i] == '.') {
					i++
				}
				word := line[start:i]
				if word == "true" || word == "false" || word == "inf" || word == "nan" {
					sb.add(start, i, tokKeyword)
				} else {
					sb.add(start, i, tokPlain)
				}
				continue
			}
			if ((ch == '-' || ch == '+') && i+1 < n && isDigit(line[i+1])) || isDigit(ch) {
				start := i
				if ch == '-' || ch == '+' {
					i++
				}
				for i < n && (isDigit(line[i]) || line[i] == '.' || line[i] == '_' ||
					line[i] == '-' || line[i] == '+' || line[i] == ':' || line[i] == 'T' || line[i] == 'Z' ||
					line[i] == 'x' || line[i] == 'o' || line[i] == 'b' ||
					(line[i] >= 'a' && line[i] <= 'f') || (line[i] >= 'A' && line[i] <= 'F')) {
					i++
				}
				sb.add(start, i, tokNumber)
				continue
			}
			sb.add(i, i+1, tokPlain)
			i++
		}
		out[li] = sb.tokens
	}
	return out
}

func lexDiff(lines []string) [][]token {
	out := make([][]token, len(lines))
	for i, line := range lines {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "),
			strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			out[i] = whole(line, tokHeader)
		case strings.HasPrefix(line, "@@"):
			if end := strings.Index(line[2:], "@@"); end >= 0 {
				split := end + 4
				out[i] = []token{{0, split, tokHunk}}
				if split < len(line) {
					out[i] = append(out[i], token{split, len(line), tokComment})
				}
			} else {
				out[i] = whole(line, tokHunk)
			}
		case strings.HasPrefix(line, "+"):
			out[i] = whole(line, tokAdded)
		case strings.HasPrefix(line, "-"):
			out[i] = whole(line, tokRemoved)
		default:
			out[i] = whole(line, tokPlain)
		}
	}
	return out
}

func lexMarkdown(lines []string) [][]token {
	out := make([][]token, len(lines))
	for li, line := range lines {
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		lead := len(line) - len(trimmed)
		switch {
		case strings.HasPrefix(trimmed, "#"):
			out[li] = whole(line, tokKey)
			continue
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			out[li] = whole(line, tokFence)
			continue
		case strings.HasPrefix(trimmed, ">"):
			out[li] = whole(line, tokComment)
			continue
		}

		var sb lineBuilder
		i := 0
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
			sb.add(0, lead, tokPlain)
			sb.add(lead, lead+1, tokKeyword)
			i = lead + 1
		}
		n := len(line)
		noCloseTick := false
		noCloseBold := false
		nextCloseBracket := -1
		noCloseParen := false
		for i < n {
			if line[i] == '`' && !noCloseTick {
				if end := strings.IndexByte(line[i+1:], '`'); end >= 0 {
					stop := i + 1 + end + 1
					sb.add(i, stop, tokStr)
					i = stop
					continue
				}
				noCloseTick = true
			}
			if i+1 < n && line[i] == '*' && line[i+1] == '*' && !noCloseBold {
				if end := strings.Index(line[i+2:], "**"); end >= 0 {
					stop := i + 2 + end + 2
					sb.add(i, stop, tokStrong)
					i = stop
					continue
				}
				noCloseBold = true
			}
			if line[i] == '[' && nextCloseBracket != -2 && !noCloseParen {
				if nextCloseBracket <= i {
					if closeBr := strings.IndexByte(line[i+1:], ']'); closeBr < 0 {
						nextCloseBracket = -2
					} else {
						nextCloseBracket = i + 1 + closeBr
					}
				}
				if nextCloseBracket > i {
					after := nextCloseBracket + 1
					if after < n && line[after] == '(' {
						closeParen := strings.IndexByte(line[after+1:], ')')
						if closeParen < 0 {
							noCloseParen = true
						} else {
							stop := after + 1 + closeParen + 1
							sb.add(i, stop, tokLink)
							i = stop
							continue
						}
					}
				}
			}
			sb.add(i, i+1, tokPlain)
			i++
		}
		out[li] = sb.tokens
	}
	return out
}
