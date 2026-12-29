package syntax

import (
	"path/filepath"
	"strings"
	"sync"
)

// Language returns the canonical language name inferred from filename, or "" if unrecognized.
func Language(filename string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(filename)))
	switch base {
	case "makefile", "gnumakefile", "dockerfile", ".bashrc", ".zshrc", ".profile", ".bash_profile":
		return "shell"
	case "cargo.lock":
		return "toml"
	}
	return languageByName(strings.TrimPrefix(filepath.Ext(base), "."))
}

// canonicalLanguage resolves a language name, alias, extension, or filename to
// its canonical highlighter name, or "" if unrecognized.
func canonicalLanguage(language string) string {
	key := strings.ToLower(strings.TrimSpace(language))
	if name := languageByName(key); name != "" {
		return name
	}
	return Language(key)
}

// languageByName maps a lowercase language name, alias, or extension to its canonical name.
func languageByName(key string) string {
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
	keywords       words
	types          words
	builtins       words
}

type words map[string]struct{}

func wordSet(list ...string) words {
	set := make(words, len(list))
	for _, word := range list {
		set[word] = struct{}{}
	}
	return set
}

func (w words) has(word string) bool {
	_, ok := w[word]
	return ok
}

// langSpecs maps canonical language names to configurations for [codeLexer].
var langSpecs = sync.OnceValue(func() map[string]*langSpec {
	return map[string]*langSpec{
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
})
