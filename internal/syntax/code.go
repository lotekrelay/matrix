package syntax

import "strings"

// lexState is what a lexer is in the middle of. It carries over from line to line.
type lexState uint8

const (
	lexNormal lexState = iota
	lexBlockComment
	lexBacktick
	lexTemplate
	lexTripleDouble
	lexTripleSingle
	lexRustRawStr
	lexRustAttr
)

func tripleQuoteState(quote byte) lexState {
	if quote == '\'' {
		return lexTripleSingle
	}
	return lexTripleDouble
}

// tripleQuote returns the quote character of lexTripleSingle or lexTripleDouble.
func (s lexState) tripleQuote() byte {
	if s == lexTripleSingle {
		return '\''
	}
	return '"'
}

// codeLexer reads the languages that differ only by their [langSpec].
type codeLexer struct {
	spec  *langSpec
	state lexState

	commentDepth int
	rawHashes    int   // The number of # that end the open raw string.
	braces       []int // For each open ${ of a template, the braces that are open inside of it.
	attr         rustAttrState

	out  lineBuilder
	line string
	i    int
}

func lexCode(lines []string, spec *langSpec) [][]token {
	out := make([][]token, len(lines))
	lx := codeLexer{spec: spec}
	for i, line := range lines {
		lx.out = lineBuilder{}
		lx.line, lx.i = line, 0
		for lx.i < len(line) {
			if lx.state == lexNormal {
				lx.token()
			} else {
				lx.resume()
			}
		}
		out[i] = lx.out.tokens
	}
	return out
}

// take makes a token of kind of what is up to end.
func (lx *codeLexer) take(end int, kind tokKind) {
	lx.out.add(lx.i, end, kind)
	lx.i = end
}

// takeOpen is take for a token that goes on in the next line, in the given state, unless it is closed.
func (lx *codeLexer) takeOpen(end int, closed bool, state lexState, kind tokKind) {
	lx.take(end, kind)
	lx.state = lexNormal
	if !closed {
		lx.state = state
	}
}

// at returns the byte n after the current one, or 0 if the line ends before it.
func (lx *codeLexer) at(n int) byte {
	if lx.i+n < len(lx.line) {
		return lx.line[lx.i+n]
	}
	return 0
}

// resume goes on with a token that began in a line before.
func (lx *codeLexer) resume() {
	switch lx.state {
	case lexBlockComment:
		end, closed := scanBlockComment(lx.line, lx.i, lx.spec.nestedBlocks, &lx.commentDepth)
		lx.takeOpen(end, closed, lexBlockComment, tokComment)
	case lexBacktick:
		end, closed := scanBacktick(lx.line, lx.i, lx.spec.backtickEscape)
		lx.takeOpen(end, closed, lexBacktick, tokStr)
	case lexTemplate:
		lx.template(lx.i)
	case lexTripleDouble, lexTripleSingle:
		end, closed := scanTripleQuote(lx.line, lx.i, lx.state.tripleQuote(), true)
		lx.takeOpen(end, closed, lx.state, tokStr)
	case lexRustRawStr:
		end, closed := scanRustRawStringBody(lx.line, lx.i, lx.rawHashes)
		lx.takeOpen(end, closed, lexRustRawStr, tokStr)
	case lexRustAttr:
		end, closed := scanRustAttr(lx.line, lx.i, &lx.attr)
		lx.takeOpen(end, closed, lexRustAttr, tokDecorator)
	}
}

func (lx *codeLexer) token() {
	switch {
	case lx.templateBrace():
	case lx.comment():
	case lx.annotation():
	case lx.spec.shellVars && lx.shellVar():
	case lx.stringLiteral():
	case isDigit(lx.line[lx.i]) && (lx.i == 0 || !isIdentPart(lx.line[lx.i-1])):
		lx.take(scanNumber(lx.line, lx.i), tokNumber)
	case isIdentStart(lx.line[lx.i]):
		lx.word()
	default:
		lx.take(lx.i+1, tokPlain)
	}
}

// template takes a part of a template literal, whose text goes on at body: up to its end, or into a ${.
func (lx *codeLexer) template(body int) {
	end, stop := scanTemplateSegment(lx.line, body)
	lx.takeOpen(end, stop != 0, lexTemplate, tokStr)
	if stop == '$' {
		lx.take(end+2, tokDecorator)
		lx.braces = append(lx.braces, 0)
	}
}

// templateBrace takes a brace inside of a ${}, which can be the one that ends it.
func (lx *codeLexer) templateBrace() bool {
	top := len(lx.braces) - 1
	if top < 0 {
		return false
	}
	switch lx.line[lx.i] {
	case '{':
		lx.braces[top]++
	case '}':
		if lx.braces[top] == 0 {
			lx.braces = lx.braces[:top]
			lx.take(lx.i+1, tokDecorator)
			lx.state = lexTemplate
			return true
		}
		lx.braces[top]--
	default:
		return false
	}
	lx.take(lx.i+1, tokPlain)
	return true
}

func (lx *codeLexer) comment() bool {
	rest, spec := lx.line[lx.i:], lx.spec
	switch {
	case spec.lineComment != "" && strings.HasPrefix(rest, spec.lineComment) &&
		(!spec.shellComment || isShellCommentStart(lx.line, lx.i)),
		spec.altLineComment != "" && strings.HasPrefix(rest, spec.altLineComment):
		lx.take(len(lx.line), tokComment)
	case spec.blockComments && strings.HasPrefix(rest, "/*"):
		lx.commentDepth = 1
		end, closed := scanBlockComment(lx.line, lx.i+2, spec.nestedBlocks, &lx.commentDepth)
		lx.takeOpen(end, closed, lexBlockComment, tokComment)
	default:
		return false
	}
	return true
}

// annotation takes a preprocessor directive, an attribute or a decorator.
func (lx *codeLexer) annotation() bool {
	rest := lx.line[lx.i:]
	switch {
	case lx.spec.hashDirective && rest[0] == '#' && skipSpaces(lx.line, 0) == lx.i:
		lx.take(scanIdent(lx.line, skipSpaces(lx.line, lx.i+1)), tokDecorator)
	case lx.spec.hashAttr && (strings.HasPrefix(rest, "#[") || strings.HasPrefix(rest, "#![")):
		lx.attr = rustAttrState{depth: 1}
		body := lx.i + strings.IndexByte(rest, '[') + 1
		end, closed := scanRustAttr(lx.line, body, &lx.attr)
		lx.takeOpen(end, closed, lexRustAttr, tokDecorator)
	case lx.spec.atDecorator && rest[0] == '@' && isIdentStart(lx.at(1)):
		end := lx.i + 1
		for end < len(lx.line) && (isIdentPart(lx.line[end]) || lx.line[end] == '.') {
			end++
		}
		lx.take(end, tokDecorator)
	default:
		return false
	}
	return true
}

func (lx *codeLexer) shellVar() bool {
	if lx.line[lx.i] != '$' {
		return false
	}
	switch next := lx.at(1); {
	case next == '{':
		end := lx.i + 2
		for depth := 1; end < len(lx.line) && depth > 0; end++ {
			switch lx.line[end] {
			case '\\':
				end++
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		lx.take(min(end, len(lx.line)), tokDecorator)
	case isIdentStart(next):
		lx.take(scanIdent(lx.line, lx.i+1), tokDecorator)
	case next != 0 && (isDigit(next) || strings.IndexByte("@*#?$!-", next) >= 0):
		lx.take(lx.i+2, tokDecorator)
	default:
		return false
	}
	return true
}

func (lx *codeLexer) stringLiteral() bool {
	spec, line := lx.spec, lx.line
	if spec.rustRawStr {
		if body, hashes, ok := matchRustRawStringStart(line, lx.i); ok {
			lx.rawHashes = hashes
			end, closed := scanRustRawStringBody(line, body, hashes)
			lx.takeOpen(end, closed, lexRustRawStr, tokStr)
			return true
		}
	}
	quote := lx.i
	if spec.tripleQuotes && isPyStringPrefix(line, lx.i) {
		for isPyPrefixChar(line[quote]) {
			quote++
		}
	}
	q := line[quote]
	triple := quote+2 < len(line) && line[quote+1] == q && line[quote+2] == q
	switch {
	case spec.tripleQuotes && (q == '"' || q == '\'') && triple:
		end, closed := scanTripleQuote(line, quote+3, q, true)
		lx.takeOpen(end, closed, tripleQuoteState(q), tokStr)
	case spec.templateStr && q == '`':
		lx.template(quote + 1)
	case spec.backtickStr && q == '`':
		end, closed := scanBacktick(line, quote+1, spec.backtickEscape)
		lx.takeOpen(end, closed, lexBacktick, tokStr)
	case q == '"':
		lx.take(scanQuotedString(line, quote, q, quoteEscBackslash), tokStr)
	case q == '\'' && spec.rustLifetimes:
		if end, ok := scanRustCharLiteral(line, quote); ok {
			lx.take(end, tokStr)
			return true
		}
		if !isIdentStart(lx.at(1)) {
			return false
		}
		lx.take(scanIdent(line, quote+1), tokDecorator)
	case q == '\'' && spec.singleQuoteStr:
		lx.take(scanQuotedString(line, quote, q, spec.singleQuoteEsc), tokStr)
	default:
		return false
	}
	return true
}

func (lx *codeLexer) word() {
	end := scanIdent(lx.line, lx.i)
	word := lx.line[lx.i:end]
	if lx.spec.caseFold {
		word = strings.ToLower(word)
	}
	kind := tokPlain
	switch {
	case lx.spec.rustLifetimes && strings.HasPrefix(lx.line[end:], "!") && !strings.HasPrefix(lx.line[end:], "!="):
		end++ // The name of a macro has a ! at its end.
		kind = tokDecorator
	case lx.spec.keywords.has(word):
		kind = tokKeyword
	case lx.spec.types.has(word):
		kind = tokType
	case lx.spec.builtins.has(word):
		kind = tokBuiltin
	}
	lx.take(end, kind)
}
