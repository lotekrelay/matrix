package markdown

import (
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/nickheyer/matrix"
)

func lookupLangAlias(key string) string {
	switch key {
	case "go", "golang":
		return "go"
	case "rust", "rs":
		return "rust"
	case "typescript", "ts", "tsx", "mts", "cts":
		return "typescript"
	case "javascript", "js", "jsx", "mjs", "cjs":
		return "javascript"
	case "python", "py", "pyi", "pyw":
		return "python"
	case "c", "h":
		return "c"
	case "cpp", "c++", "cc", "cxx", "hpp", "hh", "hxx", "h++":
		return "cpp"
	case "shell", "sh", "bash", "zsh", "fish", "ksh":
		return "shell"
	case "sql", "psql", "postgres", "postgresql", "sqlite", "mysql":
		return "sql"
	case "json", "jsonc", "jsonl", "ndjson":
		return "json"
	case "yaml", "yml":
		return "yaml"
	case "toml":
		return "toml"
	case "markdown", "md", "mdx":
		return "markdown"
	case "diff", "patch":
		return "diff"
	default:
		return ""
	}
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
	case "cargo.lock":
		return "toml"
	}
	ext := strings.TrimPrefix(filepath.Ext(base), ".")
	if ext == "" {
		return ""
	}
	return lookupLangAlias(ext)
}

func normalizeLanguage(lang string) string {
	key := strings.ToLower(strings.TrimSpace(lang))
	if key == "" {
		return ""
	}
	if canon := lookupLangAlias(key); canon != "" {
		return canon
	}
	return DetectLanguage(key)
}

type tokKind uint8

const (
	tokPlain tokKind = iota
	tokComment
	tokKeyword
	tokType
	tokBuiltin
	tokStr
	tokNumber
	tokDecorator
	tokKey
	tokAdded
	tokRemoved
	tokHunk
	tokHeader
	tokLink
	tokFence
	tokBoldNum
	tokKindCount
)

type syntaxPalette struct {
	styles [tokKindCount]matrix.Style
}

func resolveTheme(th matrix.Theme) matrix.Theme {
	if !th.FG.IsSet() && !th.BG.IsSet() && !th.Primary.IsSet() {
		return matrix.DefaultDarkTheme()
	}
	return th
}

func newSyntaxPalette(th matrix.Theme) syntaxPalette {
	th = resolveTheme(th)
	info := matrix.Mix(th.Primary, th.Success, 0.45)
	kw := matrix.NewStyle().FGColor(th.Secondary).Bold()
	num := matrix.NewStyle().FGColor(th.Warning)
	var pal syntaxPalette
	pal.styles[tokPlain] = matrix.NewStyle().FGColor(th.FG)
	pal.styles[tokComment] = matrix.NewStyle().FGColor(th.FGSecondary).Italic()
	pal.styles[tokKeyword] = kw
	pal.styles[tokType] = matrix.NewStyle().FGColor(info)
	pal.styles[tokBuiltin] = matrix.NewStyle().FGColor(th.Primary)
	pal.styles[tokStr] = matrix.NewStyle().FGColor(th.Success)
	pal.styles[tokNumber] = num
	pal.styles[tokDecorator] = matrix.NewStyle().FGColor(th.Error)
	pal.styles[tokKey] = matrix.NewStyle().FGColor(th.Primary).Bold()
	pal.styles[tokAdded] = matrix.NewStyle().FGColor(th.Success)
	pal.styles[tokRemoved] = matrix.NewStyle().FGColor(th.Error)
	pal.styles[tokHunk] = matrix.NewStyle().FGColor(th.Primary).Bold()
	pal.styles[tokHeader] = kw
	pal.styles[tokLink] = matrix.NewStyle().FGColor(th.Primary).Underline()
	pal.styles[tokFence] = kw.Dim()
	pal.styles[tokBoldNum] = num.Bold()
	return pal
}

type quoteEscape uint8

const (
	quoteEscNone quoteEscape = iota
	quoteEscBackslash
	quoteEscDoubled
)

type langSpec struct {
	lineComment    string
	altLineComment string
	blockComments  bool
	nestedBlocks   bool
	backtickStr    bool
	backtickEscape bool
	templateStr    bool
	tripleQuotes   bool
	singleQuoteStr bool
	singleQuoteEsc quoteEscape
	rustLifetimes  bool
	rustRawStr     bool
	hashDirective  bool
	hashAttr       bool
	atDecorator    bool
	shellVars      bool
	shellComment   bool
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

var (
	codeSpecsOnce sync.Once
	codeSpecsMap  map[string]langSpec
)

func initCodeSpecs() {
	codeSpecsMap = map[string]langSpec{
		"go": {
			lineComment:    "//",
			blockComments:  true,
			backtickStr:    true,
			singleQuoteStr: true,
			singleQuoteEsc: quoteEscBackslash,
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
			rustRawStr:     true,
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
			templateStr:    true,
			singleQuoteStr: true,
			singleQuoteEsc: quoteEscBackslash,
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
			templateStr:    true,
			singleQuoteStr: true,
			singleQuoteEsc: quoteEscBackslash,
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
			singleQuoteEsc: quoteEscBackslash,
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
			singleQuoteEsc: quoteEscBackslash,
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
			singleQuoteEsc: quoteEscBackslash,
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
			backtickEscape: true,
			singleQuoteStr: true,
			singleQuoteEsc: quoteEscNone,
			shellVars:      true,
			shellComment:   true,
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
			singleQuoteEsc: quoteEscDoubled,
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
}

func getCodeSpec(canon string) (langSpec, bool) {
	codeSpecsOnce.Do(initCodeSpecs)
	spec, ok := codeSpecsMap[canon]
	return spec, ok
}

// Highlight tokenizes code for lang and returns one styled [matrix.Span] slice
// per line using perceptual colors derived from th. Both Dark and Light OKLCH
// themes are supported automatically, and a zero-value [matrix.Theme] falls back
// to [matrix.DefaultDarkTheme]. Unrecognized languages return plain theme-colored spans.
func Highlight(code, lang string, th matrix.Theme) [][]matrix.Span {
	pal := newSyntaxPalette(th)
	norm := normalizeNewlines(code)
	lines := strings.Split(norm, "\n")
	canon := normalizeLanguage(lang)

	switch canon {
	case "json":
		return highlightJSON(lines, &pal)
	case "yaml":
		return highlightYAML(lines, &pal)
	case "toml":
		return highlightTOML(lines, &pal)
	case "diff":
		return highlightDiff(lines, &pal)
	case "markdown":
		return highlightMarkdownCode(lines, &pal)
	}
	if spec, ok := getCodeSpec(canon); ok {
		return highlightCode(lines, spec, &pal)
	}
	out := make([][]matrix.Span, len(lines))
	plain := pal.styles[tokPlain]
	for i, line := range lines {
		if line != "" {
			out[i] = []matrix.Span{{Text: line, Style: plain}}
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

// spanBuilder coalesces adjacent contiguous byte ranges of equal tokKind in O(1)
// per token with zero string copies and zero per-byte Style comparisons.
type spanBuilder struct {
	line     string
	pal      *syntaxPalette
	spans    []matrix.Span
	kind     tokKind
	runStart int
	runEnd   int
	pending  bool
}

func newSpanBuilder(line string, pal *syntaxPalette) spanBuilder {
	return spanBuilder{line: line, pal: pal}
}

func (b *spanBuilder) add(start, end int, kind tokKind) {
	if start >= end {
		return
	}
	if b.pending && b.kind == kind && b.runEnd == start {
		b.runEnd = end
		return
	}
	b.flush()
	b.kind = kind
	b.runStart = start
	b.runEnd = end
	b.pending = true
}

func (b *spanBuilder) flush() {
	if !b.pending {
		return
	}
	b.spans = append(b.spans, matrix.Span{
		Text:  b.line[b.runStart:b.runEnd],
		Style: b.pal.styles[b.kind],
	})
	b.pending = false
}

func (b *spanBuilder) finish() []matrix.Span {
	b.flush()
	return b.spans
}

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

func scanBacktick(line string, i int, allowEscape bool) (int, bool) {
	if !allowEscape {
		if idx := strings.IndexByte(line[i:], '`'); idx >= 0 {
			return i + idx + 1, true
		}
		return len(line), false
	}
	n := len(line)
	for i < n {
		if line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if line[i] == '`' {
			return i + 1, true
		}
		i++
	}
	return n, false
}

// scanTemplateSegment scans inside a JS/TS template literal starting at bodyStart.
// It returns the next index and stop kind: '`' (closed), '$' (started "${"), or 0 (EOL).
func scanTemplateSegment(line string, bodyStart int) (end int, stop byte) {
	n := len(line)
	for i := bodyStart; i < n; {
		if line[i] == '\\' {
			if i+1 < n {
				i += 2
			} else {
				i++
			}
			continue
		}
		if line[i] == '`' {
			return i + 1, '`'
		}
		if line[i] == '$' && i+1 < n && line[i+1] == '{' {
			return i, '$'
		}
		i++
	}
	return n, 0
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

func matchRustRawStringStart(line string, i int) (bodyStart, hashes int, ok bool) {
	if i > 0 && isIdentPart(line[i-1]) {
		return 0, 0, false
	}
	n := len(line)
	j := i
	if j < n && (line[j] == 'b' || line[j] == 'c') {
		j++
	}
	if j >= n || line[j] != 'r' {
		return 0, 0, false
	}
	j++
	hStart := j
	for j < n && line[j] == '#' {
		j++
	}
	if j >= n || line[j] != '"' {
		return 0, 0, false
	}
	return j + 1, j - hStart, true
}

func scanRustRawStringBody(line string, i, hashes int) (int, bool) {
	n := len(line)
	for i < n {
		if line[i] == '"' {
			if i+1+hashes <= n {
				matched := true
				for k := 0; k < hashes; k++ {
					if line[i+1+k] != '#' {
						matched = false
						break
					}
				}
				if matched {
					return i + 1 + hashes, true
				}
			}
		}
		i++
	}
	return n, false
}

type rustAttrState struct {
	depth        int
	commentDepth int
	inRawStr     bool
	rawHashes    int
}

// scanRustAttr scans the remainder of a Rust #[...] or #![...] attribute while
// ignoring brackets inside string literals, raw strings (including multi-line),
// char literals, and nested block comments (including multi-line).
func scanRustAttr(line string, i int, st *rustAttrState) (int, bool) {
	n := len(line)
	for i < n {
		if st.inRawStr {
			var closed bool
			i, closed = scanRustRawStringBody(line, i, st.rawHashes)
			if !closed {
				return n, false
			}
			st.inRawStr = false
			continue
		}
		if st.commentDepth > 0 {
			var closed bool
			i, closed = scanBlockComment(line, i, true, &st.commentDepth)
			if !closed {
				return n, false
			}
			continue
		}

		ch := line[i]
		if ch == '/' && i+1 < n && line[i+1] == '/' {
			return n, false
		}
		if ch == '/' && i+1 < n && line[i+1] == '*' {
			st.commentDepth = 1
			var closed bool
			i, closed = scanBlockComment(line, i+2, true, &st.commentDepth)
			if !closed {
				return n, false
			}
			continue
		}
		if bodyStart, hashes, ok := matchRustRawStringStart(line, i); ok {
			var closed bool
			i, closed = scanRustRawStringBody(line, bodyStart, hashes)
			if !closed {
				st.inRawStr = true
				st.rawHashes = hashes
				return n, false
			}
			continue
		}
		if ch == '"' {
			i = scanQuotedString(line, i, '"', quoteEscBackslash)
			continue
		}
		if ch == '\'' {
			if end, ok := scanRustCharLiteral(line, i); ok {
				i = end
				continue
			}
			i++
			continue
		}
		if ch == '[' {
			st.depth++
		} else if ch == ']' {
			st.depth--
			if st.depth <= 0 {
				*st = rustAttrState{}
				return i + 1, true
			}
		}
		i++
	}
	return n, false
}

func isShellCommentStart(line string, i int) bool {
	if i == 0 {
		return true
	}
	switch line[i-1] {
	case ' ', '\t', ';', '&', '|', '(', ')':
		return true
	}
	return false
}

func highlightCode(lines []string, spec langSpec, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
	state := lexNormal
	blockDepth := 0
	rawHashes := 0
	var attrState rustAttrState
	var tplBraceDepths []int

	for li, line := range lines {
		if line == "" {
			continue
		}
		sb := newSpanBuilder(line, pal)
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
				sb.add(start, i, tokComment)
				continue

			case lexBacktick:
				start := i
				var closed bool
				i, closed = scanBacktick(line, i, spec.backtickEscape)
				if closed {
					state = lexNormal
				}
				sb.add(start, i, tokStr)
				continue

			case lexTemplate:
				start := i
				end, stop := scanTemplateSegment(line, i)
				sb.add(start, end, tokStr)
				switch stop {
				case '`':
					state = lexNormal
					i = end
				case '$':
					sb.add(end, end+2, tokDecorator)
					tplBraceDepths = append(tplBraceDepths, 0)
					state = lexNormal
					i = end + 2
				default:
					i = end
				}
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
				sb.add(start, i, tokStr)
				continue

			case lexRustRawStr:
				start := i
				var closed bool
				i, closed = scanRustRawStringBody(line, i, rawHashes)
				if closed {
					state = lexNormal
				}
				sb.add(start, i, tokStr)
				continue

			case lexRustAttr:
				start := i
				var closed bool
				i, closed = scanRustAttr(line, i, &attrState)
				if closed {
					state = lexNormal
				}
				sb.add(start, i, tokDecorator)
				continue
			}

			ch := line[i]

			// Track nested braces inside JS/TS template literal ${...} interpolations.
			if len(tplBraceDepths) > 0 {
				if ch == '{' {
					tplBraceDepths[len(tplBraceDepths)-1]++
					sb.add(i, i+1, tokPlain)
					i++
					continue
				}
				if ch == '}' {
					top := len(tplBraceDepths) - 1
					if tplBraceDepths[top] > 0 {
						tplBraceDepths[top]--
						sb.add(i, i+1, tokPlain)
					} else {
						tplBraceDepths = tplBraceDepths[:top]
						sb.add(i, i+1, tokDecorator)
						state = lexTemplate
					}
					i++
					continue
				}
			}

			// Line comments.
			if spec.lineComment != "" && strings.HasPrefix(line[i:], spec.lineComment) &&
				(!spec.shellComment || isShellCommentStart(line, i)) {
				sb.add(i, n, tokComment)
				break
			}
			if spec.altLineComment != "" && strings.HasPrefix(line[i:], spec.altLineComment) {
				sb.add(i, n, tokComment)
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
				sb.add(start, i, tokComment)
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
				sb.add(start, i, tokDecorator)
				continue
			}

			// Rust attributes (#[...] or #![...]).
			if spec.hashAttr && ch == '#' && ((i+1 < n && line[i+1] == '[') || (i+2 < n && line[i+1] == '!' && line[i+2] == '[')) {
				start := i
				body := i + 2
				if line[i+1] == '!' {
					body = i + 3
				}
				attrState = rustAttrState{depth: 1}
				var closed bool
				i, closed = scanRustAttr(line, body, &attrState)
				if !closed {
					state = lexRustAttr
				}
				sb.add(start, i, tokDecorator)
				continue
			}

			// Decorators (@decorator).
			if spec.atDecorator && ch == '@' && i+1 < n && isIdentStart(line[i+1]) {
				start := i
				i++
				for i < n && (isIdentPart(line[i]) || line[i] == '.') {
					i++
				}
				sb.add(start, i, tokDecorator)
				continue
			}

			// Shell variables ($VAR, ${VAR}, $1, $@, etc.).
			if spec.shellVars && ch == '$' && i+1 < n {
				start := i
				if line[i+1] == '{' {
					i += 2
					depth := 1
					for i < n && depth > 0 {
						if line[i] == '\\' && i+1 < n {
							i += 2
							continue
						}
						if line[i] == '{' {
							depth++
						} else if line[i] == '}' {
							depth--
						}
						i++
					}
					sb.add(start, i, tokDecorator)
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
					sb.add(start, i, tokDecorator)
					continue
				}
			}

			// Rust raw strings (r"...", r#"..."#, br#"..."#, cr#"..."#).
			if spec.rustRawStr {
				if bodyStart, hashes, ok := matchRustRawStringStart(line, i); ok {
					start := i
					var closed bool
					i, closed = scanRustRawStringBody(line, bodyStart, hashes)
					if !closed {
						state = lexRustRawStr
						rawHashes = hashes
					}
					sb.add(start, i, tokStr)
					continue
				}
			}

			// Python string prefixes (r"...", f'...', b"""...""", fr"...").
			if spec.tripleQuotes && isPyStringPrefix(line, i) {
				start := i
				for i < n && isPyPrefixChar(line[i]) {
					i++
				}
				if i < n {
					q := line[i]
					if i+2 < n && line[i+1] == q && line[i+2] == q {
						var closed bool
						i, closed = scanTripleQuote(line, i+3, q, true)
						if !closed {
							state = tripleQuoteState(q)
						}
					} else {
						i = scanQuotedString(line, i, q, quoteEscBackslash)
					}
				}
				sb.add(start, i, tokStr)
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
				sb.add(start, i, tokStr)
				continue
			}

			// JS/TS template literals (`...` with backslash escapes and ${...} interpolation).
			if spec.templateStr && ch == '`' {
				start := i
				end, stop := scanTemplateSegment(line, i+1)
				sb.add(start, end, tokStr)
				switch stop {
				case '`':
					i = end
				case '$':
					sb.add(end, end+2, tokDecorator)
					tplBraceDepths = append(tplBraceDepths, 0)
					i = end + 2
				default:
					state = lexTemplate
					i = end
				}
				continue
			}

			// Backtick raw/command strings (Go raw strings, shell backticks).
			if spec.backtickStr && ch == '`' {
				start := i
				var closed bool
				i, closed = scanBacktick(line, i+1, spec.backtickEscape)
				if !closed {
					state = lexBacktick
				}
				sb.add(start, i, tokStr)
				continue
			}

			// Double-quoted strings.
			if ch == '"' {
				start := i
				i = scanQuotedString(line, i, '"', quoteEscBackslash)
				sb.add(start, i, tokStr)
				continue
			}

			// Single-quoted strings / Rust lifetimes & char literals.
			if spec.singleQuoteStr && ch == '\'' {
				if spec.rustLifetimes {
					if end, ok := scanRustCharLiteral(line, i); ok {
						sb.add(i, end, tokStr)
						i = end
						continue
					}
					if i+1 < n && isIdentStart(line[i+1]) {
						start := i
						i++
						for i < n && isIdentPart(line[i]) {
							i++
						}
						sb.add(start, i, tokDecorator)
						continue
					}
				} else {
					start := i
					i = scanQuotedString(line, i, '\'', spec.singleQuoteEsc)
					sb.add(start, i, tokStr)
					continue
				}
			}

			// Numbers.
			if isDigit(ch) && (i == 0 || !isIdentPart(line[i-1])) {
				start := i
				i = scanNumber(line, i)
				sb.add(start, i, tokNumber)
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
				case spec.rustLifetimes && i < n && line[i] == '!' && !(i+1 < n && line[i+1] == '='):
					i++
					sb.add(start, i, tokDecorator)
				case hasWord(spec.keywords, lookup):
					sb.add(start, i, tokKeyword)
				case hasWord(spec.types, lookup):
					sb.add(start, i, tokType)
				case hasWord(spec.builtins, lookup):
					sb.add(start, i, tokBuiltin)
				default:
					sb.add(start, i, tokPlain)
				}
				continue
			}

			// Plain character.
			sb.add(i, i+1, tokPlain)
			i++
		}
		out[li] = sb.finish()
	}
	return out
}

func highlightJSON(lines []string, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
	blockDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		sb := newSpanBuilder(line, pal)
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
		out[li] = sb.finish()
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

func highlightYAML(lines []string, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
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
				out[li] = []matrix.Span{{Text: line, Style: pal.styles[tokStr]}}
				continue
			}
			blockMinIndent = -1
		}

		if trimmed == "---" || trimmed == "..." {
			out[li] = []matrix.Span{{Text: line, Style: pal.styles[tokKeyword]}}
			continue
		}

		sb := newSpanBuilder(line, pal)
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
		out[li] = sb.finish()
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

func highlightTOML(lines []string, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
	state := lexNormal
	arrayDepth := 0
	braceDepth := 0

	for li, line := range lines {
		if line == "" {
			continue
		}
		sb := newSpanBuilder(line, pal)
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
					out[li] = sb.finish()
					continue
				}
			}
		}

		seenEq := false
		bareKeyFailEnd := 0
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
		out[li] = sb.finish()
	}
	return out
}

func highlightDiff(lines []string, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
	for i, line := range lines {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "),
			strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			out[i] = []matrix.Span{{Text: line, Style: pal.styles[tokHeader]}}
		case strings.HasPrefix(line, "@@"):
			if end := strings.Index(line[2:], "@@"); end >= 0 {
				split := end + 4
				spans := []matrix.Span{{Text: line[:split], Style: pal.styles[tokHunk]}}
				if split < len(line) {
					spans = append(spans, matrix.Span{Text: line[split:], Style: pal.styles[tokComment]})
				}
				out[i] = spans
			} else {
				out[i] = []matrix.Span{{Text: line, Style: pal.styles[tokHunk]}}
			}
		case strings.HasPrefix(line, "+"):
			out[i] = []matrix.Span{{Text: line, Style: pal.styles[tokAdded]}}
		case strings.HasPrefix(line, "-"):
			out[i] = []matrix.Span{{Text: line, Style: pal.styles[tokRemoved]}}
		default:
			out[i] = []matrix.Span{{Text: line, Style: pal.styles[tokPlain]}}
		}
	}
	return out
}

func highlightMarkdownCode(lines []string, pal *syntaxPalette) [][]matrix.Span {
	out := make([][]matrix.Span, len(lines))
	for li, line := range lines {
		if line == "" {
			continue
		}
		trimmed := strings.TrimLeft(line, " \t")
		lead := len(line) - len(trimmed)
		switch {
		case strings.HasPrefix(trimmed, "#"):
			out[li] = []matrix.Span{{Text: line, Style: pal.styles[tokKey]}}
			continue
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			out[li] = []matrix.Span{{Text: line, Style: pal.styles[tokFence]}}
			continue
		case strings.HasPrefix(trimmed, ">"):
			out[li] = []matrix.Span{{Text: line, Style: pal.styles[tokComment]}}
			continue
		}

		sb := newSpanBuilder(line, pal)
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
					sb.add(i, stop, tokBoldNum)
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
		out[li] = sb.finish()
	}
	return out
}

func scanQuotedString(line string, start int, quote byte, esc quoteEscape) int {
	n := len(line)
	i := start + 1
	for i < n {
		if esc == quoteEscBackslash && line[i] == '\\' && i+1 < n {
			i += 2
			continue
		}
		if line[i] == quote {
			if esc == quoteEscDoubled && i+1 < n && line[i+1] == quote {
				// Doubled quote escape (e.g. SQL/YAML '' inside '...').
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
				i += 2
				for i < n && (isHexDigit(line[i]) || line[i] == '_') {
					i++
				}
				if i < n && line[i] == '}' {
					i++
				} else {
					return 0, false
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
	if line[i] == '\'' {
		return 0, false
	}
	_, sz := utf8.DecodeRuneInString(line[i:])
	if sz > 0 && i+sz < n && line[i+sz] == '\'' {
		return i + sz + 1, true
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
