package matrix

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

var langAliases = map[string]string{
	"go":         "go",
	"golang":     "go",
	"rust":       "rust",
	"rs":         "rust",
	"typescript": "typescript",
	"ts":         "typescript",
	"tsx":        "typescript",
	"mts":        "typescript",
	"cts":        "typescript",
	"javascript": "javascript",
	"js":         "javascript",
	"jsx":        "javascript",
	"mjs":        "javascript",
	"cjs":        "javascript",
	"python":     "python",
	"py":         "python",
	"pyi":        "python",
	"pyw":        "python",
	"c":          "c",
	"h":          "c",
	"cpp":        "cpp",
	"c++":        "cpp",
	"cc":         "cpp",
	"cxx":        "cpp",
	"hpp":        "cpp",
	"hh":         "cpp",
	"hxx":        "cpp",
	"h++":        "cpp",
	"shell":      "shell",
	"sh":         "shell",
	"bash":       "shell",
	"zsh":        "shell",
	"fish":       "shell",
	"ksh":        "shell",
	"sql":        "sql",
	"psql":       "sql",
	"postgres":   "sql",
	"postgresql": "sql",
	"sqlite":     "sql",
	"mysql":      "sql",
	"json":       "json",
	"jsonc":      "json",
	"jsonl":      "json",
	"ndjson":     "json",
	"yaml":       "yaml",
	"yml":        "yaml",
	"toml":       "toml",
	"markdown":   "markdown",
	"md":         "markdown",
	"mdx":        "markdown",
	"diff":       "diff",
	"patch":      "diff",
}

// DetectLanguage infers a canonical language identifier from a file path, filename,
// or extension (e.g. "go", "rust", "typescript", "javascript", "python", "c", "cpp",
// "shell", "sql", "json", "yaml", "toml", "markdown", "diff"). Returns "" if unknown.
func DetectLanguage(filename string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(filename)))
	if base == "" || base == "." || base == "/" {
		return ""
	}
	switch base {
	case "makefile", "gnumakefile", "dockerfile", ".bashrc", ".zshrc", ".profile", ".bash_profile":
		return "shell"
	case "go.mod", "go.sum", "cargo.lock":
		return "toml"
	}
	ext := strings.TrimPrefix(filepath.Ext(base), ".")
	if ext == "" {
		return ""
	}
	return langAliases[ext]
}

func normalizeLanguage(lang string) string {
	key := strings.ToLower(strings.TrimSpace(lang))
	if key == "" {
		return ""
	}
	if canon, ok := langAliases[key]; ok {
		return canon
	}
	return DetectLanguage(key)
}

type syntaxPalette struct {
	plain     Style
	comment   Style
	keyword   Style
	typeName  Style
	builtin   Style
	str       Style
	number    Style
	decorator Style
	key       Style
	added     Style
	removed   Style
	hunk      Style
	header    Style
	link      Style
}

func newSyntaxPalette(th Theme) syntaxPalette {
	if !th.initialized {
		th = DefaultDarkTheme()
	}
	info := Mix(th.Primary, th.Success, 0.45)
	return syntaxPalette{
		plain:     NewStyle().FGColor(th.FG),
		comment:   NewStyle().FGColor(th.FGSecondary).Italic(),
		keyword:   NewStyle().FGColor(th.Secondary).Bold(),
		typeName:  NewStyle().FGColor(info),
		builtin:   NewStyle().FGColor(th.Primary),
		str:       NewStyle().FGColor(th.Success),
		number:    NewStyle().FGColor(th.Warning),
		decorator: NewStyle().FGColor(th.Error),
		key:       NewStyle().FGColor(th.Primary).Bold(),
		added:     NewStyle().FGColor(th.Success),
		removed:   NewStyle().FGColor(th.Error),
		hunk:      NewStyle().FGColor(th.Primary).Bold(),
		header:    NewStyle().FGColor(th.Secondary).Bold(),
		link:      NewStyle().FGColor(th.Primary).Underline(),
	}
}

type langSpec struct {
	lineComment    string
	altLineComment string
	blockComments  bool
	nestedBlocks   bool
	backtickStr    bool
	tripleQuotes   bool
	singleQuoteStr bool
	rustLifetimes  bool
	hashDirective  bool
	hashAttr       bool
	atDecorator    bool
	shellVars      bool
	caseFold       bool
	keywords       map[string]struct{}
	types          map[string]struct{}
	builtins       map[string]struct{}
}

func wordSet(words ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(words))
	for _, w := range words {
		m[w] = struct{}{}
	}
	return m
}

var codeSpecs = map[string]langSpec{
	"go": {
		lineComment:    "//",
		blockComments:  true,
		backtickStr:    true,
		singleQuoteStr: true,
		keywords: wordSet(
			"break", "case", "chan", "const", "continue", "default", "defer",
			"else", "fallthrough", "for", "func", "go", "goto", "if", "import",
			"interface", "map", "package", "range", "return", "select", "struct",
			"switch", "type", "var",
		),
		types: wordSet(
			"any", "bool", "byte", "comparable", "complex64", "complex128",
			"error", "float32", "float64", "int", "int8", "int16", "int32",
			"int64", "rune", "string", "uint", "uint8", "uint16", "uint32",
			"uint64", "uintptr",
		),
		builtins: wordSet(
			"append", "cap", "clear", "close", "complex", "copy", "delete",
			"false", "imag", "iota", "len", "make", "max", "min", "new", "nil",
			"panic", "print", "println", "real", "recover", "true",
		),
	},
	"rust": {
		lineComment:    "//",
		blockComments:  true,
		nestedBlocks:   true,
		singleQuoteStr: true,
		rustLifetimes:  true,
		hashAttr:       true,
		keywords: wordSet(
			"as", "async", "await", "break", "const", "continue", "crate", "dyn",
			"else", "enum", "extern", "fn", "for", "if", "impl", "in", "let",
			"loop", "match", "mod", "move", "mut", "pub", "ref", "return", "self",
			"Self", "static", "struct", "super", "trait", "type", "unsafe", "use",
			"where", "while",
		),
		types: wordSet(
			"bool", "char", "str", "u8", "u16", "u32", "u64", "u128", "usize",
			"i8", "i16", "i32", "i64", "i128", "isize", "f32", "f64",
			"Box", "Option", "Result", "String", "Vec", "Arc", "Rc", "HashMap", "HashSet",
		),
		builtins: wordSet(
			"true", "false", "Some", "None", "Ok", "Err", "Send", "Sync", "Copy", "Clone",
			"Default", "Drop", "Iterator", "Into", "From", "Debug", "Display",
		),
	},
	"typescript": {
		lineComment:    "//",
		blockComments:  true,
		backtickStr:    true,
		singleQuoteStr: true,
		atDecorator:    true,
		keywords: wordSet(
			"abstract", "as", "async", "await", "break", "case", "catch", "class",
			"const", "continue", "debugger", "declare", "default", "delete", "do",
			"else", "enum", "export", "extends", "finally", "for", "from", "function",
			"get", "if", "implements", "import", "in", "infer", "instanceof", "interface",
			"is", "keyof", "let", "module", "namespace", "new", "of", "override",
			"private", "protected", "public", "readonly", "return", "satisfies", "set",
			"static", "super", "switch", "this", "throw", "try", "type", "typeof",
			"var", "void", "while", "with", "yield",
		),
		types: wordSet(
			"any", "bigint", "boolean", "never", "number", "object", "string",
			"symbol", "unknown", "Array", "Date", "Error", "Map", "Promise",
			"Readonly", "Record", "RegExp", "Set", "Partial", "Pick", "Omit",
		),
		builtins: wordSet(
			"true", "false", "null", "undefined", "NaN", "Infinity",
			"console", "Math", "JSON", "Object", "Number", "String", "Boolean",
			"parseInt", "parseFloat", "setTimeout", "fetch",
		),
	},
	"javascript": {
		lineComment:    "//",
		blockComments:  true,
		backtickStr:    true,
		singleQuoteStr: true,
		atDecorator:    true,
		keywords: wordSet(
			"async", "await", "break", "case", "catch", "class", "const", "continue",
			"debugger", "default", "delete", "do", "else", "export", "extends",
			"finally", "for", "from", "function", "get", "if", "import", "in",
			"instanceof", "let", "new", "of", "return", "set", "static", "super",
			"switch", "this", "throw", "try", "typeof", "var", "void", "while",
			"with", "yield",
		),
		types: wordSet(
			"Array", "BigInt", "Date", "Error", "Map", "Promise", "Proxy",
			"RegExp", "Set", "Symbol", "Uint8Array", "WeakMap", "WeakSet",
		),
		builtins: wordSet(
			"true", "false", "null", "undefined", "NaN", "Infinity",
			"console", "Math", "JSON", "Object", "Number", "String", "Boolean",
			"parseInt", "parseFloat", "setTimeout", "fetch",
		),
	},
	"python": {
		lineComment:    "#",
		tripleQuotes:   true,
		singleQuoteStr: true,
		atDecorator:    true,
		keywords: wordSet(
			"and", "as", "assert", "async", "await", "break", "case", "class",
			"continue", "def", "del", "elif", "else", "except", "finally", "for",
			"from", "global", "if", "import", "in", "is", "lambda", "match",
			"nonlocal", "not", "or", "pass", "raise", "return", "try", "while",
			"with", "yield",
		),
		types: wordSet(
			"bool", "bytearray", "bytes", "complex", "dict", "float", "frozenset",
			"int", "list", "object", "set", "str", "tuple", "type", "Any", "Callable",
			"Dict", "List", "Optional", "Sequence", "Set", "Tuple", "Union",
		),
		builtins: wordSet(
			"True", "False", "None", "self", "cls", "abs", "all", "any", "chr",
			"enumerate", "filter", "getattr", "hasattr", "id", "isinstance",
			"issubclass", "iter", "len", "map", "max", "min", "next", "open",
			"ord", "print", "range", "repr", "reversed", "round", "setattr",
			"sorted", "sum", "super", "zip",
		),
	},
	"c": {
		lineComment:    "//",
		blockComments:  true,
		singleQuoteStr: true,
		hashDirective:  true,
		keywords: wordSet(
			"auto", "break", "case", "const", "continue", "default", "do", "else",
			"enum", "extern", "for", "goto", "if", "inline", "register", "restrict",
			"return", "sizeof", "static", "struct", "switch", "typedef", "union",
			"volatile", "while", "_Atomic", "_Generic", "_Noreturn", "_Static_assert",
		),
		types: wordSet(
			"bool", "char", "double", "float", "int", "long", "short", "signed",
			"unsigned", "void", "size_t", "ssize_t", "ptrdiff_t", "uintptr_t",
			"int8_t", "int16_t", "int32_t", "int64_t",
			"uint8_t", "uint16_t", "uint32_t", "uint64_t", "FILE",
		),
		builtins: wordSet(
			"true", "false", "NULL", "EOF", "stdin", "stdout", "stderr",
			"printf", "fprintf", "snprintf", "malloc", "calloc", "realloc", "free",
			"memcpy", "memset", "strlen", "strcmp",
		),
	},
	"cpp": {
		lineComment:    "//",
		blockComments:  true,
		singleQuoteStr: true,
		hashDirective:  true,
		keywords: wordSet(
			"alignas", "alignof", "auto", "break", "case", "catch", "class",
			"co_await", "co_return", "co_yield", "concept", "const", "consteval",
			"constexpr", "constinit", "const_cast", "continue", "decltype", "default",
			"delete", "do", "dynamic_cast", "else", "enum", "explicit", "export",
			"extern", "final", "for", "friend", "goto", "if", "inline", "mutable",
			"namespace", "new", "noexcept", "operator", "override", "private",
			"protected", "public", "register", "reinterpret_cast", "requires",
			"return", "sizeof", "static", "static_assert", "static_cast", "struct",
			"switch", "template", "this", "thread_local", "throw", "try", "typedef",
			"typeid", "typename", "union", "using", "virtual", "volatile", "while",
		),
		types: wordSet(
			"bool", "char", "char8_t", "char16_t", "char32_t", "double", "float",
			"int", "long", "short", "signed", "unsigned", "void", "wchar_t",
			"size_t", "int8_t", "int16_t", "int32_t", "int64_t",
			"uint8_t", "uint16_t", "uint32_t", "uint64_t",
			"string", "string_view", "vector", "map", "unordered_map", "set",
			"optional", "variant", "unique_ptr", "shared_ptr", "span",
		),
		builtins: wordSet(
			"true", "false", "nullptr", "NULL", "std", "cout", "cerr", "cin", "endl",
			"move", "forward", "make_unique", "make_shared",
		),
	},
	"shell": {
		lineComment:    "#",
		backtickStr:    true,
		singleQuoteStr: true,
		shellVars:      true,
		keywords: wordSet(
			"case", "do", "done", "elif", "else", "esac", "export", "fi", "for",
			"function", "if", "in", "local", "readonly", "return", "select",
			"set", "shift", "source", "then", "time", "trap", "typeset", "unset",
			"until", "while",
		),
		builtins: wordSet(
			"awk", "cat", "cd", "chmod", "cp", "curl", "cut", "echo", "env", "eval",
			"exec", "exit", "false", "find", "git", "go", "grep", "head", "ls",
			"make", "mkdir", "mv", "printf", "pwd", "read", "rm", "sed", "sort",
			"tail", "test", "touch", "tr", "true", "uniq", "wc", "xargs",
		),
	},
	"sql": {
		lineComment:    "--",
		altLineComment: "#",
		blockComments:  true,
		singleQuoteStr: true,
		caseFold:       true,
		keywords: wordSet(
			"add", "all", "alter", "and", "as", "asc", "between", "by", "case",
			"check", "column", "commit", "constraint", "create", "cross", "default",
			"delete", "desc", "distinct", "drop", "else", "end", "except", "exists",
			"foreign", "from", "full", "group", "having", "in", "index", "inner",
			"insert", "intersect", "into", "is", "join", "key", "left", "like",
			"limit", "not", "null", "offset", "on", "or", "order", "outer",
			"primary", "references", "returning", "right", "rollback", "select",
			"set", "table", "then", "transaction", "union", "unique", "update",
			"using", "values", "view", "when", "where", "with",
		),
		types: wordSet(
			"bigint", "blob", "bool", "boolean", "bytea", "char", "date",
			"datetime", "decimal", "double", "float", "int", "integer", "json",
			"jsonb", "numeric", "real", "serial", "smallint", "text", "time",
			"timestamp", "timestamptz", "uuid", "varchar",
		),
		builtins: wordSet(
			"avg", "coalesce", "count", "current_date", "current_timestamp",
			"false", "lower", "max", "min", "now", "nullif", "row_number",
			"sum", "true", "upper",
		),
	},
}

// SyntaxHighlight tokenizes code for lang and returns one styled [Span] slice per
// line using perceptual colors derived from th. Both Dark and Light OKLCH themes
// are supported automatically. Unrecognized languages return plain theme-colored spans.
func SyntaxHighlight(code, lang string, th Theme) [][]Span {
	pal := newSyntaxPalette(th)
	norm := normalizeNewlines(code)
	lines := strings.Split(norm, "\n")
	canon := normalizeLanguage(lang)

	switch canon {
	case "json":
		return highlightJSON(lines, pal)
	case "yaml":
		return highlightYAML(lines, pal)
	case "toml":
		return highlightTOML(lines, pal)
	case "diff":
		return highlightDiff(lines, pal)
	case "markdown":
		return highlightMarkdownCode(lines, pal)
	}
	if spec, ok := codeSpecs[canon]; ok {
		return highlightCode(lines, spec, pal)
	}
	out := make([][]Span, len(lines))
	for i, line := range lines {
		if line != "" {
			out[i] = []Span{{Text: line, Style: pal.plain}}
		}
	}
	return out
}

func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func appendStyledSpan(dst []Span, text string, st Style) []Span {
	if text == "" {
		return dst
	}
	if n := len(dst); n > 0 && dst[n-1].Style.Equal(st) {
		dst[n-1].Text += text
		return dst
	}
	return append(dst, Span{Text: text, Style: st})
}

type lexState uint8

const (
	lexNormal lexState = iota
	lexBlockComment
	lexBacktick
	lexTripleDouble
	lexTripleSingle
)

func scanBlockComment(line string, i int, nested bool, depth *int) (int, bool) {
	n := len(line)
	for i < n {
		if nested && i+1 < n && line[i] == '/' && line[i+1] == '*' {
			*depth++
			i += 2
			continue
		}
		if i+1 < n && line[i] == '*' && line[i+1] == '/' {
			i += 2
			*depth--
			if *depth <= 0 {
				*depth = 0
				return i, true
			}
			continue
		}
		i++
	}
	return i, false
}

func scanBacktick(line string, i int) (int, bool) {
	if idx := strings.IndexByte(line[i:], '`'); idx >= 0 {
		return i + idx + 1, true
	}
	return len(line), false
}

func scanTripleQuote(line string, i int, quote byte, allowEscape bool) (int, bool) {
	n := len(line)
	for i < n {
		if allowEscape && line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if i+2 < n && line[i] == quote && line[i+1] == quote && line[i+2] == quote {
			return i + 3, true
		}
		i++
	}
	return i, false
}

func tripleQuoteState(quote byte) lexState {
	if quote == '\'' {
		return lexTripleSingle
	}
	return lexTripleDouble
}

func highlightCode(lines []string, spec langSpec, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	state := lexNormal
	blockDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		var spans []Span
		n := len(line)
		i := 0

		for i < n {
			switch state {
			case lexBlockComment:
				start := i
				var closed bool
				i, closed = scanBlockComment(line, i, spec.nestedBlocks, &blockDepth)
				if closed {
					state = lexNormal
				}
				spans = appendStyledSpan(spans, line[start:i], pal.comment)
				continue

			case lexBacktick:
				start := i
				var closed bool
				i, closed = scanBacktick(line, i)
				if closed {
					state = lexNormal
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue

			case lexTripleDouble, lexTripleSingle:
				quote := byte('"')
				if state == lexTripleSingle {
					quote = '\''
				}
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i, quote, true)
				if closed {
					state = lexNormal
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			ch := line[i]

			// Line comments.
			if spec.lineComment != "" && strings.HasPrefix(line[i:], spec.lineComment) {
				spans = appendStyledSpan(spans, line[i:], pal.comment)
				break
			}
			if spec.altLineComment != "" && strings.HasPrefix(line[i:], spec.altLineComment) {
				spans = appendStyledSpan(spans, line[i:], pal.comment)
				break
			}

			// Block comment start.
			if spec.blockComments && i+1 < n && ch == '/' && line[i+1] == '*' {
				start := i
				blockDepth = 1
				var closed bool
				i, closed = scanBlockComment(line, i+2, spec.nestedBlocks, &blockDepth)
				if !closed {
					state = lexBlockComment
				}
				spans = appendStyledSpan(spans, line[start:i], pal.comment)
				continue
			}

			// C/C++ preprocessor directives (#include, #define, ...).
			if spec.hashDirective && ch == '#' && isLineIndentOnly(line[:i]) {
				start := i
				i++
				for i < n && (line[i] == ' ' || line[i] == '\t') {
					i++
				}
				for i < n && isIdentPart(line[i]) {
					i++
				}
				spans = appendStyledSpan(spans, line[start:i], pal.decorator)
				continue
			}

			// Rust attributes (#[...] or #![...]).
			if spec.hashAttr && ch == '#' && ((i+1 < n && line[i+1] == '[') || (i+2 < n && line[i+1] == '!' && line[i+2] == '[')) {
				start := i
				depth := 0
				for i < n {
					if line[i] == '[' {
						depth++
					} else if line[i] == ']' {
						depth--
						if depth <= 0 {
							i++
							break
						}
					}
					i++
				}
				spans = appendStyledSpan(spans, line[start:i], pal.decorator)
				continue
			}

			// Decorators (@decorator).
			if spec.atDecorator && ch == '@' && i+1 < n && isIdentStart(line[i+1]) {
				start := i
				i++
				for i < n && (isIdentPart(line[i]) || line[i] == '.') {
					i++
				}
				spans = appendStyledSpan(spans, line[start:i], pal.decorator)
				continue
			}

			// Shell variables ($VAR, ${VAR}, $1, $@, etc.).
			if spec.shellVars && ch == '$' && i+1 < n {
				start := i
				if line[i+1] == '{' {
					i += 2
					for i < n && line[i] != '}' {
						i++
					}
					if i < n {
						i++
					}
					spans = appendStyledSpan(spans, line[start:i], pal.decorator)
					continue
				}
				if isIdentStart(line[i+1]) || isDigit(line[i+1]) || strings.ContainsRune("@*#?$!-", rune(line[i+1])) {
					i++
					if isIdentStart(line[i]) {
						for i < n && isIdentPart(line[i]) {
							i++
						}
					} else {
						i++
					}
					spans = appendStyledSpan(spans, line[start:i], pal.decorator)
					continue
				}
			}

			// Python string prefixes (r"...", f'...', b"""...""", fr"...").
			if spec.tripleQuotes && isPyStringPrefix(line, i) {
				start := i
				for i < n && isPyPrefixChar(line[i]) {
					i++
				}
				q := line[i]
				if i+2 < n && line[i+1] == q && line[i+2] == q {
					var closed bool
					i, closed = scanTripleQuote(line, i+3, q, true)
					if !closed {
						state = tripleQuoteState(q)
					}
				} else {
					i = scanQuotedString(line, i, q, true)
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			// Triple-quoted strings ("""...""" / '''...''').
			if spec.tripleQuotes && (ch == '"' || ch == '\'') && i+2 < n && line[i+1] == ch && line[i+2] == ch {
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i+3, ch, true)
				if !closed {
					state = tripleQuoteState(ch)
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			// Backtick raw/template strings (multi-line).
			if spec.backtickStr && ch == '`' {
				start := i
				var closed bool
				i, closed = scanBacktick(line, i+1)
				if !closed {
					state = lexBacktick
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			// Double-quoted strings.
			if ch == '"' {
				start := i
				i = scanQuotedString(line, i, '"', true)
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			// Single-quoted strings / Rust lifetimes & char literals.
			if spec.singleQuoteStr && ch == '\'' {
				if spec.rustLifetimes {
					if end, ok := scanRustCharLiteral(line, i); ok {
						spans = appendStyledSpan(spans, line[i:end], pal.str)
						i = end
						continue
					}
					if i+1 < n && isIdentStart(line[i+1]) {
						start := i
						i++
						for i < n && isIdentPart(line[i]) {
							i++
						}
						spans = appendStyledSpan(spans, line[start:i], pal.decorator)
						continue
					}
				} else {
					start := i
					i = scanQuotedString(line, i, '\'', !spec.caseFold)
					spans = appendStyledSpan(spans, line[start:i], pal.str)
					continue
				}
			}

			// Numbers.
			if isDigit(ch) && (i == 0 || !isIdentPart(line[i-1])) {
				start := i
				i = scanNumber(line, i)
				spans = appendStyledSpan(spans, line[start:i], pal.number)
				continue
			}

			// Identifiers, keywords, types, builtins, Rust macros (ident!).
			if isIdentStart(ch) {
				start := i
				for i < n && isIdentPart(line[i]) {
					i++
				}
				word := line[start:i]
				lookup := word
				if spec.caseFold {
					lookup = strings.ToLower(word)
				}
				switch {
				case spec.rustLifetimes && i < n && line[i] == '!':
					i++
					spans = appendStyledSpan(spans, line[start:i], pal.decorator)
				case hasWord(spec.keywords, lookup):
					spans = appendStyledSpan(spans, word, pal.keyword)
				case hasWord(spec.types, lookup):
					spans = appendStyledSpan(spans, word, pal.typeName)
				case hasWord(spec.builtins, lookup):
					spans = appendStyledSpan(spans, word, pal.builtin)
				default:
					spans = appendStyledSpan(spans, word, pal.plain)
				}
				continue
			}

			// Plain character.
			spans = appendStyledSpan(spans, line[i:i+1], pal.plain)
			i++
		}
		out[li] = spans
	}
	return out
}

func highlightJSON(lines []string, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	blockDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		var spans []Span
		n := len(line)
		for i := 0; i < n; {
			if blockDepth > 0 {
				start := i
				i, _ = scanBlockComment(line, i, false, &blockDepth)
				spans = appendStyledSpan(spans, line[start:i], pal.comment)
				continue
			}
			ch := line[i]
			if i+1 < n && ch == '/' && line[i+1] == '/' {
				spans = appendStyledSpan(spans, line[i:], pal.comment)
				break
			}
			if i+1 < n && ch == '/' && line[i+1] == '*' {
				start := i
				blockDepth = 1
				i, _ = scanBlockComment(line, i+2, false, &blockDepth)
				spans = appendStyledSpan(spans, line[start:i], pal.comment)
				continue
			}
			if ch == '"' {
				start := i
				i = scanQuotedString(line, i, '"', true)
				j := skipSpaces(line, i)
				if j < n && line[j] == ':' {
					spans = appendStyledSpan(spans, line[start:i], pal.key)
				} else {
					spans = appendStyledSpan(spans, line[start:i], pal.str)
				}
				continue
			}
			if (ch == '-' && i+1 < n && isDigit(line[i+1])) || isDigit(ch) {
				start := i
				if ch == '-' {
					i++
				}
				i = scanNumber(line, i)
				spans = appendStyledSpan(spans, line[start:i], pal.number)
				continue
			}
			if isIdentStart(ch) {
				start := i
				for i < n && isIdentPart(line[i]) {
					i++
				}
				word := line[start:i]
				if word == "true" || word == "false" || word == "null" {
					spans = appendStyledSpan(spans, word, pal.keyword)
				} else {
					spans = appendStyledSpan(spans, word, pal.plain)
				}
				continue
			}
			spans = appendStyledSpan(spans, line[i:i+1], pal.plain)
			i++
		}
		out[li] = spans
	}
	return out
}

func highlightYAML(lines []string, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	blockIndent := -1

	for li, line := range lines {
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)

		// Continuation of a multi-line block scalar (| or >).
		if blockIndent >= 0 {
			if trimmed == "" || indent > blockIndent {
				out[li] = []Span{{Text: line, Style: pal.str}}
				continue
			}
			blockIndent = -1
		}

		if trimmed == "---" || trimmed == "..." {
			out[li] = []Span{{Text: line, Style: pal.keyword}}
			continue
		}

		var spans []Span
		n := len(line)
		seenColon := false
		for i := 0; i < n; {
			ch := line[i]
			if ch == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
				spans = appendStyledSpan(spans, line[i:], pal.comment)
				break
			}
			if ch == '"' || ch == '\'' {
				start := i
				i = scanQuotedString(line, i, ch, ch == '"')
				if !seenColon && i < n && line[i] == ':' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
					spans = appendStyledSpan(spans, line[start:i], pal.key)
				} else {
					spans = appendStyledSpan(spans, line[start:i], pal.str)
				}
				continue
			}
			if (ch == '&' || ch == '*' || ch == '!') && i+1 < n && line[i+1] != ' ' && line[i+1] != '\t' {
				start := i
				i++
				for i < n && line[i] != ' ' && line[i] != '\t' && line[i] != ',' && line[i] != ']' && line[i] != '}' {
					i++
				}
				spans = appendStyledSpan(spans, line[start:i], pal.decorator)
				continue
			}
			if ch == '-' && (i == indent || line[i-1] == ' ') && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
				spans = appendStyledSpan(spans, "-", pal.keyword)
				i++
				continue
			}
			if ch == ':' && (i+1 == n || line[i+1] == ' ' || line[i+1] == '\t') {
				seenColon = true
				spans = appendStyledSpan(spans, ":", pal.plain)
				i++
				rest := strings.TrimSpace(line[i:])
				if rest == "|" || rest == ">" || rest == "|-" || rest == ">-" || rest == "|+" || rest == ">+" {
					blockIndent = indent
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
					spans = appendStyledSpan(spans, word, pal.key)
				case word == "true" || word == "false" || word == "null" || word == "yes" || word == "no":
					spans = appendStyledSpan(spans, word, pal.keyword)
				default:
					spans = appendStyledSpan(spans, word, pal.plain)
				}
				continue
			}
			if (ch == '-' && i+1 < n && isDigit(line[i+1])) || (isDigit(ch) && (i == 0 || !isIdentPart(line[i-1]))) {
				start := i
				if ch == '-' {
					i++
				}
				i = scanNumber(line, i)
				spans = appendStyledSpan(spans, line[start:i], pal.number)
				continue
			}
			if ch == '~' && seenColon {
				spans = appendStyledSpan(spans, "~", pal.keyword)
				i++
				continue
			}
			spans = appendStyledSpan(spans, line[i:i+1], pal.plain)
			i++
		}
		out[li] = spans
	}
	return out
}

func highlightTOML(lines []string, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	state := lexNormal

	for li, line := range lines {
		if line == "" {
			continue
		}
		var spans []Span
		n := len(line)
		i := 0

		if state == lexNormal {
			trimmed := strings.TrimLeft(line, " \t")
			lead := len(line) - len(trimmed)
			if strings.HasPrefix(trimmed, "[") {
				if lead > 0 {
					spans = appendStyledSpan(spans, line[:lead], pal.plain)
				}
				closeIdx := strings.LastIndexByte(trimmed, ']')
				if closeIdx >= 0 {
					end := lead + closeIdx + 1
					spans = appendStyledSpan(spans, line[lead:end], pal.keyword)
					if end < n {
						rest := line[end:]
						if hash := strings.IndexByte(rest, '#'); hash >= 0 {
							spans = appendStyledSpan(spans, rest[:hash], pal.plain)
							spans = appendStyledSpan(spans, rest[hash:], pal.comment)
						} else {
							spans = appendStyledSpan(spans, rest, pal.plain)
						}
					}
					out[li] = spans
					continue
				}
			}
		}

		seenEq := false
		for i < n {
			if state == lexTripleDouble || state == lexTripleSingle {
				quote := byte('"')
				if state == lexTripleSingle {
					quote = '\''
				}
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i, quote, quote == '"')
				if closed {
					state = lexNormal
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}

			ch := line[i]
			if ch == '#' {
				spans = appendStyledSpan(spans, line[i:], pal.comment)
				break
			}
			if (ch == '"' || ch == '\'') && i+2 < n && line[i+1] == ch && line[i+2] == ch {
				start := i
				var closed bool
				i, closed = scanTripleQuote(line, i+3, ch, ch == '"')
				if !closed {
					state = tripleQuoteState(ch)
				}
				spans = appendStyledSpan(spans, line[start:i], pal.str)
				continue
			}
			if ch == '"' || ch == '\'' {
				start := i
				i = scanQuotedString(line, i, ch, ch == '"')
				j := skipSpaces(line, i)
				if !seenEq && j < n && (line[j] == '=' || line[j] == '.') {
					spans = appendStyledSpan(spans, line[start:i], pal.key)
				} else {
					spans = appendStyledSpan(spans, line[start:i], pal.str)
				}
				continue
			}
			if ch == '=' {
				seenEq = true
				spans = appendStyledSpan(spans, "=", pal.plain)
				i++
				continue
			}
			if isIdentStart(ch) {
				start := i
				for i < n && (isIdentPart(line[i]) || line[i] == '-' || line[i] == '.') {
					i++
				}
				word := line[start:i]
				j := skipSpaces(line, i)
				switch {
				case !seenEq && j < n && line[j] == '=':
					spans = appendStyledSpan(spans, word, pal.key)
				case word == "true" || word == "false" || word == "inf" || word == "nan":
					spans = appendStyledSpan(spans, word, pal.keyword)
				default:
					spans = appendStyledSpan(spans, word, pal.plain)
				}
				continue
			}
			if (ch == '-' || ch == '+') && i+1 < n && isDigit(line[i+1]) || isDigit(ch) {
				start := i
				if ch == '-' || ch == '+' {
					i++
				}
				for i < n && (isDigit(line[i]) || line[i] == '.' || line[i] == '_' ||
					line[i] == '-' || line[i] == ':' || line[i] == 'T' || line[i] == 'Z' ||
					line[i] == 'x' || line[i] == 'o' || line[i] == 'b' ||
					(line[i] >= 'a' && line[i] <= 'f') || (line[i] >= 'A' && line[i] <= 'F')) {
					i++
				}
				spans = appendStyledSpan(spans, line[start:i], pal.number)
				continue
			}
			spans = appendStyledSpan(spans, line[i:i+1], pal.plain)
			i++
		}
		out[li] = spans
	}
	return out
}

func highlightDiff(lines []string, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	for i, line := range lines {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "),
			strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			out[i] = []Span{{Text: line, Style: pal.header}}
		case strings.HasPrefix(line, "@@"):
			if end := strings.Index(line[2:], "@@"); end >= 0 {
				split := end + 4
				spans := []Span{{Text: line[:split], Style: pal.hunk}}
				if split < len(line) {
					spans = append(spans, Span{Text: line[split:], Style: pal.comment})
				}
				out[i] = spans
			} else {
				out[i] = []Span{{Text: line, Style: pal.hunk}}
			}
		case strings.HasPrefix(line, "+"):
			out[i] = []Span{{Text: line, Style: pal.added}}
		case strings.HasPrefix(line, "-"):
			out[i] = []Span{{Text: line, Style: pal.removed}}
		default:
			out[i] = []Span{{Text: line, Style: pal.plain}}
		}
	}
	return out
}

func highlightMarkdownCode(lines []string, pal syntaxPalette) [][]Span {
	out := make([][]Span, len(lines))
	for li, line := range lines {
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		lead := len(line) - len(trimmed)
		switch {
		case strings.HasPrefix(trimmed, "#"):
			out[li] = []Span{{Text: line, Style: pal.key}}
			continue
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			out[li] = []Span{{Text: line, Style: pal.keyword.Dim()}}
			continue
		case strings.HasPrefix(trimmed, ">"):
			out[li] = []Span{{Text: line, Style: pal.comment}}
			continue
		}

		var spans []Span
		i := 0
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
			if lead > 0 {
				spans = appendStyledSpan(spans, line[:lead], pal.plain)
			}
			spans = appendStyledSpan(spans, line[lead:lead+1], pal.keyword)
			i = lead + 1
		}
		n := len(line)
		for i < n {
			if line[i] == '`' {
				if end := strings.IndexByte(line[i+1:], '`'); end >= 0 {
					stop := i + 1 + end + 1
					spans = appendStyledSpan(spans, line[i:stop], pal.str)
					i = stop
					continue
				}
			}
			if i+1 < n && line[i] == '*' && line[i+1] == '*' {
				if end := strings.Index(line[i+2:], "**"); end >= 0 {
					stop := i + 2 + end + 2
					spans = appendStyledSpan(spans, line[i:stop], pal.number.Bold())
					i = stop
					continue
				}
			}
			if line[i] == '[' {
				if closeBr := strings.IndexByte(line[i+1:], ']'); closeBr >= 0 {
					after := i + 1 + closeBr + 1
					if after < n && line[after] == '(' {
						if closeParen := strings.IndexByte(line[after+1:], ')'); closeParen >= 0 {
							stop := after + 1 + closeParen + 1
							spans = appendStyledSpan(spans, line[i:stop], pal.link)
							i = stop
							continue
						}
					}
				}
			}
			spans = appendStyledSpan(spans, line[i:i+1], pal.plain)
			i++
		}
		out[li] = spans
	}
	return out
}

func scanQuotedString(line string, start int, quote byte, allowEscape bool) int {
	n := len(line)
	i := start + 1
	for i < n {
		if allowEscape && line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if line[i] == quote {
			if !allowEscape && i+1 < n && line[i+1] == quote {
				// SQL doubled single-quote escape ('').
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return n
}

func scanRustCharLiteral(line string, start int) (int, bool) {
	n := len(line)
	i := start + 1
	if i >= n {
		return 0, false
	}
	if line[i] == '\\' {
		i++
		if i >= n {
			return 0, false
		}
		switch line[i] {
		case 'x':
			i += 3
		case 'u':
			if i+1 < n && line[i+1] == '{' {
				for i < n && line[i] != '}' {
					i++
				}
				if i < n {
					i++
				}
			} else {
				i++
			}
		default:
			i++
		}
		if i < n && line[i] == '\'' {
			return i + 1, true
		}
		return 0, false
	}
	// Single UTF-8 rune followed immediately by closing quote.
	if line[i] == '\'' {
		return 0, false
	}
	for step := 1; step <= 4 && i+step < n; step++ {
		if line[i+step] == '\'' {
			return i + step + 1, true
		}
		if line[i+step] < 0x80 {
			break
		}
	}
	return 0, false
}

func scanNumber(line string, start int) int {
	n := len(line)
	i := start
	if line[i] == '0' && i+1 < n {
		switch line[i+1] {
		case 'x', 'X':
			i += 2
			for i < n && (isHexDigit(line[i]) || line[i] == '_') {
				i++
			}
			return scanNumSuffix(line, i)
		case 'b', 'B':
			i += 2
			for i < n && (line[i] == '0' || line[i] == '1' || line[i] == '_') {
				i++
			}
			return scanNumSuffix(line, i)
		case 'o', 'O':
			i += 2
			for i < n && ((line[i] >= '0' && line[i] <= '7') || line[i] == '_') {
				i++
			}
			return scanNumSuffix(line, i)
		}
	}
	for i < n && (isDigit(line[i]) || line[i] == '_') {
		i++
	}
	if i+1 < n && line[i] == '.' && isDigit(line[i+1]) {
		i++
		for i < n && (isDigit(line[i]) || line[i] == '_') {
			i++
		}
	}
	if i < n && (line[i] == 'e' || line[i] == 'E') {
		j := i + 1
		if j < n && (line[j] == '+' || line[j] == '-') {
			j++
		}
		if j < n && isDigit(line[j]) {
			i = j
			for i < n && (isDigit(line[i]) || line[i] == '_') {
				i++
			}
		}
	}
	return scanNumSuffix(line, i)
}

func scanNumSuffix(line string, i int) int {
	n := len(line)
	for i < n && isIdentPart(line[i]) {
		i++
	}
	return i
}

func isPyPrefixChar(b byte) bool {
	return b == 'r' || b == 'R' || b == 'f' || b == 'F' || b == 'b' || b == 'B' || b == 'u' || b == 'U'
}

func isPyStringPrefix(line string, i int) bool {
	if i > 0 && isIdentPart(line[i-1]) {
		return false
	}
	n := len(line)
	j := i
	for j < n && j-i < 2 && isPyPrefixChar(line[j]) {
		j++
	}
	return j > i && j < n && (line[j] == '"' || line[j] == '\'')
}

func isLineIndentOnly(prefix string) bool {
	for i := 0; i < len(prefix); i++ {
		if prefix[i] != ' ' && prefix[i] != '\t' {
			return false
		}
	}
	return true
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func hasWord(set map[string]struct{}, w string) bool {
	_, ok := set[w]
	return ok
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
func isHexDigit(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}
func isASCIIAlpha(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isIdentStart(b byte) bool { return isASCIIAlpha(b) || b == '_' }
func isIdentPart(b byte) bool  { return isIdentStart(b) || isDigit(b) }

func expandLineSpanTabs(spans []Span) []Span {
	hasTab := false
	for _, sp := range spans {
		if strings.IndexByte(sp.Text, '\t') >= 0 {
			hasTab = true
			break
		}
	}
	if !hasTab {
		return spans
	}
	out := make([]Span, len(spans))
	col := 0
	for i, sp := range spans {
		if strings.IndexByte(sp.Text, '\t') < 0 {
			out[i] = sp
			col += StringWidth(sp.Text)
			continue
		}
		var sb strings.Builder
		sb.Grow(len(sp.Text) + 4)
		s := sp.Text
		for len(s) > 0 {
			idx := strings.IndexByte(s, '\t')
			if idx < 0 {
				sb.WriteString(s)
				col += StringWidth(s)
				break
			}
			sb.WriteString(s[:idx])
			col += StringWidth(s[:idx])
			pad := textTabWidth - col%textTabWidth
			for range pad {
				sb.WriteByte(' ')
			}
			col += pad
			s = s[idx+1:]
		}
		out[i] = Span{Text: sb.String(), Style: sp.Style}
	}
	return out
}

func renderCodeBlock(code, lang string, showLineNumbers bool, th Theme, extra Style) Node {
	trimmed := strings.TrimSuffix(normalizeNewlines(code), "\n")
	highlighted := SyntaxHighlight(trimmed, lang, th)

	children := make([]Node, 0, len(highlighted)+1)
	label := strings.TrimSpace(lang)
	if label != "" {
		children = append(children, Text(label, NewStyle().FGColor(th.Primary).Dim().NoWrapText()).Key("lang"))
	}

	gutterW := len(strconv.Itoa(len(highlighted)))
	gutterStyle := NewStyle().FGColor(th.FGSecondary).Dim()
	lineStyle := NewStyle().WPct(100).NoWrapText()

	for i, spans := range highlighted {
		spans = expandLineSpanTabs(spans)
		if showLineNumbers {
			gutter := Span{Text: fmt.Sprintf("%*d │ ", gutterW, i+1), Style: gutterStyle}
			withGutter := make([]Span, 0, len(spans)+1)
			withGutter = append(withGutter, gutter)
			withGutter = append(withGutter, spans...)
			spans = withGutter
		}
		children = append(children, RichText(Props{Key: strconv.Itoa(i), Style: lineStyle}, spans...))
	}

	st := NewStyle().WPct(100).Col().PadXY(1, 0).Clip().Merge(extra)
	if extra.Border != BorderNone {
		if !st.BG.IsSet() {
			st.BG = th.BGInset
		}
		if !st.BorderColor.IsSet() {
			st.BorderColor = th.Border.BlendOver(th.BG)
		}
		return Box(Props{Style: st}, children...)
	}
	return Surface(SurfaceProps{
		Elevation: -1,
		Rounded:   RadiusMD,
		Style:     st,
	}, children...)
}

type codeBlockProps struct {
	code  string
	lang  string
	style Style
}

var codeBlockComp = Memo(func(c *Ctx, p codeBlockProps) Node {
	th := UseTheme(c)
	return UseMemo(c, func() Node {
		return renderCodeBlock(p.code, p.lang, false, th, p.style)
	}, p.code, p.lang, th, p.style)
})

// CodeBlock renders syntax-highlighted source code inside a theme-reactive inset [Surface].
// An optional [Style] overrides layout, padding, background, or border properties.
func CodeBlock(code, lang string, opts ...Style) *Element {
	var st Style
	if len(opts) > 0 {
		st = opts[0]
	}
	return codeBlockComp(codeBlockProps{code: code, lang: lang, style: st})
}
