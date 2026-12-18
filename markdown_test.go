package matrix_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func joinLineSpans(spans []matrix.Span) string {
	var sb strings.Builder
	for _, sp := range spans {
		sb.WriteString(sp.Text)
	}
	return sb.String()
}

func findSpan(lines [][]matrix.Span, substr string) (matrix.Span, bool) {
	for _, line := range lines {
		for _, sp := range line {
			if strings.Contains(sp.Text, substr) {
				return sp, true
			}
		}
	}
	return matrix.Span{}, false
}

func findExactSpan(lines [][]matrix.Span, text string) (matrix.Span, bool) {
	for _, line := range lines {
		for _, sp := range line {
			if sp.Text == text {
				return sp, true
			}
		}
	}
	return matrix.Span{}, false
}

func assertLossless(t *testing.T, code string, lines [][]matrix.Span) {
	t.Helper()
	rawLines := strings.Split(code, "\n")
	if len(lines) != len(rawLines) {
		t.Fatalf("got %d highlighted lines, want %d", len(lines), len(rawLines))
	}
	for i, wantLine := range rawLines {
		if got := joinLineSpans(lines[i]); got != wantLine {
			t.Fatalf("line %d lossless roundtrip mismatch: got %q, want %q", i, got, wantLine)
		}
	}
}

func findVTCell(vt *matrixtest.VT, substr string) (x, y int, ok bool) {
	for row := 0; row < vt.H; row++ {
		text := vt.RowText(row)
		if idx := strings.Index(text, substr); idx >= 0 {
			return matrix.StringWidth(text[:idx]), row, true
		}
	}
	return 0, 0, false
}

func TestDetectLanguage(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"main.go", "go"},
		{"/src/app/server.GO", "go"},
		{"lib.rs", "rust"},
		{"index.ts", "typescript"},
		{"App.tsx", "typescript"},
		{"script.js", "javascript"},
		{"mod.mjs", "javascript"},
		{"train.py", "python"},
		{"defs.pyi", "python"},
		{"kernel.c", "c"},
		{"header.h", "c"},
		{"engine.cpp", "cpp"},
		{"engine.cc", "cpp"},
		{"engine.hpp", "cpp"},
		{"deploy.sh", "shell"},
		{"init.zsh", "shell"},
		{"Makefile", "shell"},
		{"/repo/GNUmakefile", "shell"},
		{"Dockerfile", "shell"},
		{".bashrc", "shell"},
		{"schema.sql", "sql"},
		{"config.json", "json"},
		{"tsconfig.jsonc", "json"},
		{"ci.yaml", "yaml"},
		{"docker-compose.yml", "yaml"},
		{"Cargo.toml", "toml"},
		{"Cargo.lock", "toml"},
		{"go.mod", ""},
		{"/repo/go.mod", ""},
		{"go.sum", ""},
		{"/repo/go.sum", ""},
		{"README.md", "markdown"},
		{"guide.mdx", "markdown"},
		{"changes.diff", "diff"},
		{"fix.patch", "diff"},
		{"README", ""},
		{"unknown.xyz", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := matrix.DetectLanguage(tc.input); got != tc.want {
			t.Errorf("DetectLanguage(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestHighlightLanguages(t *testing.T) {
	th := matrix.DefaultDarkTheme()
	infoColor := matrix.Mix(th.Primary, th.Success, 0.45)

	samples := []struct {
		name   string
		lang   string
		code   string
		checks []struct {
			tok   string
			fg    matrix.Color
			attrs matrix.TextAttr
		}
	}{
		{
			name: "go",
			lang: "go",
			code: strings.Join([]string{
				"package main",
				"/* multi-line",
				"   block comment */",
				`func greet(name string) int {`,
				`	msg := "hello \"go\""`,
				"	raw := `line1",
				"line2`",
				"	return len(msg) + 0xff + len(raw) // end",
				"}",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"package", th.Secondary, matrix.AttrBold},
				{"block comment */", th.FGSecondary, matrix.AttrItalic},
				{"func", th.Secondary, matrix.AttrBold},
				{"string", infoColor, 0},
				{"int", infoColor, 0},
				{`"hello \"go\""`, th.Success, 0},
				{"line2`", th.Success, 0},
				{"len", th.Primary, 0},
				{"0xff", th.Warning, 0},
				{"// end", th.FGSecondary, matrix.AttrItalic},
			},
		},
		{
			name: "rust",
			lang: "rs",
			code: strings.Join([]string{
				"#[derive(Debug)]",
				"/* outer /* nested */ still comment */",
				"pub fn first<'a>(v: &'a Vec<u32>) -> Option<char> {",
				`    println!("hi {}", 'x');`,
				"    Some('\\n')",
				"}",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"#[derive(Debug)]", th.Error, 0},
				{"still comment */", th.FGSecondary, matrix.AttrItalic},
				{"pub", th.Secondary, matrix.AttrBold},
				{"'a", th.Error, 0},
				{"Vec", infoColor, 0},
				{"u32", infoColor, 0},
				{"println!", th.Error, 0},
				{"'x'", th.Success, 0},
				{`'\n'`, th.Success, 0},
				{"Some", th.Primary, 0},
			},
		},
		{
			name: "python",
			lang: "py",
			code: strings.Join([]string{
				"@dataclass",
				"def compute(n: int) -> str:",
				`    """multi-line`,
				`    docstring"""`,
				`    msg = f"count={n}"`,
				"    return str(len(msg)) # done",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"@dataclass", th.Error, 0},
				{"def", th.Secondary, matrix.AttrBold},
				{"int", infoColor, 0},
				{"docstring\"\"\"", th.Success, 0},
				{`f"count={n}"`, th.Success, 0},
				{"len", th.Primary, 0},
				{"# done", th.FGSecondary, matrix.AttrItalic},
			},
		},
		{
			name: "typescript",
			lang: "ts",
			code: strings.Join([]string{
				"@Injectable",
				"export interface User { id: number; name: string }",
				"const tpl = `hello",
				"world`;",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"@Injectable", th.Error, 0},
				{"interface", th.Secondary, matrix.AttrBold},
				{"number", infoColor, 0},
				{"world`", th.Success, 0},
			},
		},
		{
			name: "javascript",
			lang: "js",
			code: "const total = items.length + 3.14;\n// done\nexport default true;",
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"const", th.Secondary, matrix.AttrBold},
				{"3.14", th.Warning, 0},
				{"// done", th.FGSecondary, matrix.AttrItalic},
				{"true", th.Primary, 0},
			},
		},
		{
			name: "c",
			lang: "c",
			code: "#define MAX 16\nstatic size_t count(const char *s) { return s == NULL ? 0 : 1; }",
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"#define", th.Error, 0},
				{"static", th.Secondary, matrix.AttrBold},
				{"size_t", infoColor, 0},
				{"NULL", th.Primary, 0},
				{"16", th.Warning, 0},
			},
		},
		{
			name: "cpp",
			lang: "cpp",
			code: strings.Join([]string{
				"#include <vector>",
				"constexpr uint64_t limit = 1024;",
				"auto p = nullptr;",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"#include", th.Error, 0},
				{"constexpr", th.Secondary, matrix.AttrBold},
				{"uint64_t", infoColor, 0},
				{"1024", th.Warning, 0},
				{"nullptr", th.Primary, 0},
			},
		},
		{
			name: "shell",
			lang: "bash",
			code: strings.Join([]string{
				"# build script",
				`if [ -n $HOME ]; then echo ${USER}; fi`,
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"# build script", th.FGSecondary, matrix.AttrItalic},
				{"if", th.Secondary, matrix.AttrBold},
				{"$HOME", th.Error, 0},
				{"echo", th.Primary, 0},
				{"${USER}", th.Error, 0},
				{"fi", th.Secondary, matrix.AttrBold},
			},
		},
		{
			name: "sql",
			lang: "sql",
			code: strings.Join([]string{
				"-- top users",
				"SELECT count(id) FROM users WHERE bio = 'it''s ok' LIMIT 10;",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"-- top users", th.FGSecondary, matrix.AttrItalic},
				{"SELECT", th.Secondary, matrix.AttrBold},
				{"count", th.Primary, 0},
				{"'it''s ok'", th.Success, 0},
				{"10", th.Warning, 0},
			},
		},
		{
			name: "json",
			lang: "json",
			code: "{\n  \"host\": \"localhost\",\n  \"port\": 8080,\n  \"tls\": true,\n  \"err\": null\n}",
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{`"host"`, th.Primary, matrix.AttrBold},
				{`"localhost"`, th.Success, 0},
				{"8080", th.Warning, 0},
				{"true", th.Secondary, matrix.AttrBold},
				{"null", th.Secondary, matrix.AttrBold},
			},
		},
		{
			name: "yaml",
			lang: "yml",
			code: strings.Join([]string{
				"---",
				"# deployment",
				"name: \"matrix\"",
				"replicas: 3",
				"enabled: true",
				"notes: |",
				"  block text here",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"---", th.Secondary, matrix.AttrBold},
				{"# deployment", th.FGSecondary, matrix.AttrItalic},
				{"name", th.Primary, matrix.AttrBold},
				{`"matrix"`, th.Success, 0},
				{"3", th.Warning, 0},
				{"true", th.Secondary, matrix.AttrBold},
				{"  block text here", th.Success, 0},
			},
		},
		{
			name: "toml",
			lang: "toml",
			code: strings.Join([]string{
				"[package]",
				`name = "matrix"`,
				"port = 9000",
				"release = true",
				`desc = """`,
				`multi-line toml"""`,
				"# comment",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"[package]", th.Secondary, matrix.AttrBold},
				{"name", th.Primary, matrix.AttrBold},
				{`"matrix"`, th.Success, 0},
				{"9000", th.Warning, 0},
				{"true", th.Secondary, matrix.AttrBold},
				{`multi-line toml"""`, th.Success, 0},
				{"# comment", th.FGSecondary, matrix.AttrItalic},
			},
		},
		{
			name: "markdown",
			lang: "md",
			code: strings.Join([]string{
				"# Heading",
				"> quoted",
				"- item with `code` and [link](https://go.dev)",
				"```go",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"# Heading", th.Primary, matrix.AttrBold},
				{"> quoted", th.FGSecondary, matrix.AttrItalic},
				{"`code`", th.Success, 0},
				{"[link](https://go.dev)", th.Primary, matrix.AttrUnderline},
				{"```go", th.Secondary, matrix.AttrDim},
			},
		},
		{
			name: "diff",
			lang: "diff",
			code: strings.Join([]string{
				"diff --git a/a.go b/a.go",
				"--- a/a.go",
				"+++ b/a.go",
				"@@ -1,2 +1,2 @@ func main()",
				"-old := 1",
				"+new := 2",
				" keep := 3",
			}, "\n"),
			checks: []struct {
				tok   string
				fg    matrix.Color
				attrs matrix.TextAttr
			}{
				{"diff --git", th.Secondary, matrix.AttrBold},
				{"@@ -1,2 +1,2 @@", th.Primary, matrix.AttrBold},
				{"-old := 1", th.Error, 0},
				{"+new := 2", th.Success, 0},
				{" keep := 3", th.FG, 0},
			},
		},
	}

	for _, tc := range samples {
		t.Run(tc.name, func(t *testing.T) {
			lines := matrix.Highlight(tc.code, tc.lang, th)
			assertLossless(t, tc.code, lines)
			for _, ck := range tc.checks {
				sp, ok := findSpan(lines, ck.tok)
				if !ok {
					t.Errorf("token %q not found in highlighted spans", ck.tok)
					continue
				}
				if sp.Style.FG != ck.fg {
					t.Errorf("token %q FG = %+v, want %+v", ck.tok, sp.Style.FG, ck.fg)
				}
				if ck.attrs != 0 && !sp.Style.Attrs.Has(ck.attrs) {
					t.Errorf("token %q Attrs = %v, want %v", ck.tok, sp.Style.Attrs, ck.attrs)
				}
			}
		})
	}
}

func TestHighlightDarkAndLightThemes(t *testing.T) {
	code := "func main() {\n\t/* block\n\t   comment */\n\treturn \"ok\"\n}"
	dark := matrix.DefaultDarkTheme()
	light := matrix.DefaultLightTheme()

	darkLines := matrix.Highlight(code, "go", dark)
	lightLines := matrix.Highlight(code, "go", light)

	darkKW, ok1 := findSpan(darkLines, "func")
	lightKW, ok2 := findSpan(lightLines, "func")
	if !ok1 || !ok2 {
		t.Fatalf("missing keyword span in dark/light output")
	}
	if darkKW.Style.FG == lightKW.Style.FG {
		t.Fatalf("expected dark and light keyword colors to differ, both were %+v", darkKW.Style.FG)
	}
	if darkKW.Style.FG != dark.Secondary || lightKW.Style.FG != light.Secondary {
		t.Fatalf("expected keyword FG to track theme.Secondary")
	}

	// Zero-value Theme safely falls back to DefaultDarkTheme.
	zeroLines := matrix.Highlight("x := 1", "go", matrix.Theme{})
	numSp, ok := findSpan(zeroLines, "1")
	if !ok || !numSp.Style.FG.IsSet() {
		t.Fatalf("expected zero Theme to produce set foreground color, got %+v", numSp)
	}
}

func TestHighlightConcurrentLazyInit(t *testing.T) {
	th := matrix.DefaultDarkTheme()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines := matrix.Highlight("func main() { return }", "go", th)
			if len(lines) != 1 || joinLineSpans(lines[0]) != "func main() { return }" {
				t.Errorf("unexpected concurrent Highlight output: %+v", lines)
			}
		}()
	}
	wg.Wait()
}

func TestHighlightJSTemplateLiterals(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	t.Run("escaped backticks do not terminate", func(t *testing.T) {
		code := "const s = `hello \\`world\\``;\nconst n = 42;"
		for _, lang := range []string{"js", "ts"} {
			lines := matrix.Highlight(code, lang, th)
			assertLossless(t, code, lines)

			tpl, ok := findExactSpan(lines, "`hello \\`world\\``")
			if !ok {
				t.Fatalf("[%s] expected single template literal span with escaped backticks, got %+v", lang, lines[0])
			}
			if tpl.Style.FG != th.Success {
				t.Fatalf("[%s] expected template literal FG=Success, got %+v", lang, tpl.Style.FG)
			}
			num, ok := findExactSpan(lines, "42")
			if !ok || num.Style.FG != th.Warning {
				t.Fatalf("[%s] expected number 42 highlighted after template literal, got %+v", lang, num)
			}
		}
	})

	t.Run("escaped backslash before closing backtick terminates", func(t *testing.T) {
		code := "const s = `path \\\\`; const x = 7;"
		lines := matrix.Highlight(code, "js", th)
		assertLossless(t, code, lines)

		tpl, ok := findExactSpan(lines, "`path \\\\`")
		if !ok || tpl.Style.FG != th.Success {
			t.Fatalf("expected template literal ending after escaped backslash, got %+v", lines[0])
		}
		num, ok := findExactSpan(lines, "7")
		if !ok || num.Style.FG != th.Warning {
			t.Fatalf("expected 7 outside template literal to be highlighted as number, got %+v", lines[0])
		}
	})

	t.Run("interpolation with nested braces, strings, and nested template", func(t *testing.T) {
		code := "const s = `a ${ { k: \"}\" } } b ${`in \\`${1 + 2}\\``} end`;"
		lines := matrix.Highlight(code, "ts", th)
		assertLossless(t, code, lines)

		braceStr, ok := findExactSpan(lines, `"}"`)
		if !ok || braceStr.Style.FG != th.Success {
			t.Fatalf("expected string literal \"}\" inside interpolation, got %+v", lines[0])
		}
		tail, ok := findExactSpan(lines, " end`")
		if !ok || tail.Style.FG != th.Success {
			t.Fatalf("expected template tail \" end`\" highlighted as string, got %+v", lines[0])
		}
		for _, numTok := range []string{"1", "2"} {
			sp, ok := findExactSpan(lines, numTok)
			if !ok || sp.Style.FG != th.Warning {
				t.Fatalf("expected nested interpolated number %q highlighted, got %+v", numTok, lines[0])
			}
		}
	})

	t.Run("escaped interpolation stays string", func(t *testing.T) {
		code := "const s = `\\${notExpr}`;"
		lines := matrix.Highlight(code, "js", th)
		assertLossless(t, code, lines)
		sp, ok := findExactSpan(lines, "`\\${notExpr}`")
		if !ok || sp.Style.FG != th.Success {
			t.Fatalf("expected escaped interpolation to remain single string span, got %+v", lines[0])
		}
	})

	t.Run("go raw string still treats backslash literally", func(t *testing.T) {
		code := "s := `C:\\` + \"ok\""
		lines := matrix.Highlight(code, "go", th)
		assertLossless(t, code, lines)
		raw, ok := findExactSpan(lines, "`C:\\`")
		if !ok || raw.Style.FG != th.Success {
			t.Fatalf("expected Go raw string `C:\\` to terminate at second backtick, got %+v", lines[0])
		}
		str, ok := findExactSpan(lines, `"ok"`)
		if !ok || str.Style.FG != th.Success {
			t.Fatalf("expected subsequent Go string literal \"ok\", got %+v", lines[0])
		}
	})
}

func TestHighlightShellSingleQuotes(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`'C:\' echo hi`,
		`echo '' && echo "a\"b\\c"`,
	}, "\n")
	lines := matrix.Highlight(code, "sh", th)
	assertLossless(t, code, lines)

	// In POSIX shell, backslash is literal inside single quotes so 'C:\' ends at the second '.
	sq, ok := findExactSpan(lines, `'C:\'`)
	if !ok || sq.Style.FG != th.Success {
		t.Fatalf("expected shell single-quoted 'C:\\' as its own string span, got %+v", lines[0])
	}
	echoSp, ok := findExactSpan(lines[:1], "echo")
	if !ok || echoSp.Style.FG != th.Primary {
		t.Fatalf("expected 'echo' after 'C:\\' to be highlighted as shell builtin, got %+v", lines[0])
	}

	// Empty single-quoted string '' ends immediately (does NOT use SQL '' escaping).
	emptySQ, ok := findExactSpan(lines[1:], `''`)
	if !ok || emptySQ.Style.FG != th.Success {
		t.Fatalf("expected empty single-quoted string '' on line 2, got %+v", lines[1])
	}
	// Double quotes DO interpret \" and \\.
	dq, ok := findExactSpan(lines[1:], `"a\"b\\c"`)
	if !ok || dq.Style.FG != th.Success {
		t.Fatalf("expected double-quoted string with escapes on line 2, got %+v", lines[1])
	}
}

func TestHighlightRustAttributes(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`#[doc="a]b"] pub fn f() {}`,
		`#![cfg(feature = "x]y")]`,
		`#[doc = "escaped \"] still"]`,
		`#[doc = r#"raw ] str"#]`,
		`#[delim = ']']`,
	}, "\n")
	lines := matrix.Highlight(code, "rust", th)
	assertLossless(t, code, lines)

	wantAttrs := []string{
		`#[doc="a]b"]`,
		`#![cfg(feature = "x]y")]`,
		`#[doc = "escaped \"] still"]`,
		`#[doc = r#"raw ] str"#]`,
		`#[delim = ']']`,
	}
	for i, want := range wantAttrs {
		sp, ok := findExactSpan(lines[i:i+1], want)
		if !ok || sp.Style.FG != th.Error {
			t.Fatalf("line %d: expected full Rust attribute %q as decorator, got %+v", i, want, lines[i])
		}
	}
	pubSp, ok := findExactSpan(lines[:1], "pub")
	if !ok || pubSp.Style.FG != th.Secondary {
		t.Fatalf("expected 'pub' keyword after #[doc=\"a]b\"], got %+v", lines[0])
	}
}

func TestHighlightYAMLBlockScalars(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		"a: |2",
		"  lit two",
		"b: >2",
		"  fold two",
		"c: |-2",
		"  strip two",
		"d: |+2",
		"  keep two",
		"e: |2-",
		"  two strip",
		"f: >2+ # trailing comment",
		"  two keep",
		"list:",
		"  - |2-",
		"    item scalar",
		"after: 99",
	}, "\n")
	lines := matrix.Highlight(code, "yaml", th)
	assertLossless(t, code, lines)

	scalarLines := []int{1, 3, 5, 7, 9, 11, 14}
	for _, li := range scalarLines {
		if len(lines[li]) != 1 || lines[li][0].Style.FG != th.Success {
			t.Fatalf("line %d (%q): expected block scalar body highlighted as string, got %+v", li, joinLineSpans(lines[li]), lines[li])
		}
	}
	commentSp, ok := findSpan(lines[10:11], "# trailing comment")
	if !ok || commentSp.Style.FG != th.FGSecondary {
		t.Fatalf("expected comment after YAML block scalar header, got %+v", lines[10])
	}
	afterKey, ok := findExactSpan(lines[15:16], "after")
	if !ok || afterKey.Style.FG != th.Primary {
		t.Fatalf("expected key 'after' after block scalar ends, got %+v", lines[15])
	}
	afterNum, ok := findExactSpan(lines[15:16], "99")
	if !ok || afterNum.Style.FG != th.Warning {
		t.Fatalf("expected number '99' after block scalar ends, got %+v", lines[15])
	}
}

func TestHighlightTOMLArraysVsTableHeaders(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`arr = [1, 2]`,
		`matrix = [`,
		`  [10, 20],`,
		`  [30],`,
		`]`,
		`[section]`,
		`[[array_of_tables]] # comment with ]`,
		`[quoted."a]b"]`,
		`empty = '' # comment after empty literal`,
	}, "\n")
	lines := matrix.Highlight(code, "toml", th)
	assertLossless(t, code, lines)

	// Inline array on RHS of '=': numbers are highlighted, NOT tokenized as a table header.
	for _, numTok := range []string{"1", "2"} {
		sp, ok := findExactSpan(lines[0:1], numTok)
		if !ok || sp.Style.FG != th.Warning {
			t.Fatalf("line 0: expected array element %q as number, got %+v", numTok, lines[0])
		}
	}
	if sp, ok := findSpan(lines[0:1], "[1, 2]"); ok && sp.Style.FG == th.Secondary {
		t.Fatalf("line 0: inline array [1, 2] must not be tokenized as table header: %+v", lines[0])
	}

	// Multi-line nested arrays must not be tokenized as table headers.
	for _, check := range []struct {
		line int
		tok  string
	}{{2, "10"}, {2, "20"}, {3, "30"}} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.tok)
		if !ok || sp.Style.FG != th.Warning {
			t.Fatalf("line %d: expected nested array element %q as number, got %+v", check.line, check.tok, lines[check.line])
		}
	}

	// Line-leading table headers ARE tokenized as keyword.
	for _, check := range []struct {
		line int
		hdr  string
	}{
		{5, `[section]`},
		{6, `[[array_of_tables]]`},
		{7, `[quoted."a]b"]`},
	} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.hdr)
		if !ok || sp.Style.FG != th.Secondary || !sp.Style.Attrs.Has(matrix.AttrBold) {
			t.Fatalf("line %d: expected TOML table header %q as bold keyword, got %+v", check.line, check.hdr, lines[check.line])
		}
	}
	cmt, ok := findSpan(lines[6:7], "# comment with ]")
	if !ok || cmt.Style.FG != th.FGSecondary {
		t.Fatalf("line 6: expected trailing comment not swallowed by header, got %+v", lines[6])
	}

	// Empty single-quoted literal string '' does not eat trailing comment.
	lit, ok := findExactSpan(lines[8:9], `''`)
	if !ok || lit.Style.FG != th.Success {
		t.Fatalf("line 8: expected empty literal string '', got %+v", lines[8])
	}
	cmt2, ok := findSpan(lines[8:9], "# comment after empty literal")
	if !ok || cmt2.Style.FG != th.FGSecondary {
		t.Fatalf("line 8: expected comment after '', got %+v", lines[8])
	}
}

func TestCodeBlockStandalone(t *testing.T) {
	el := matrix.CodeBlock(matrix.CodeBlockProps{
		Code: "package main\nfunc main() {}\n",
		Lang: "go",
	})
	out := matrix.RenderString(el, matrix.WithWindowSize(50, 0), matrix.WithColorProfile(matrix.ProfileTrueColor))
	for _, want := range []string{"go", "package", "main", "func"} {
		if !strings.Contains(out, want) {
			t.Fatalf("CodeBlock output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "38;2;") {
		t.Fatalf("expected TrueColor syntax highlighting in CodeBlock output:\n%q", out)
	}

	// Custom border override + line numbers + ID via CodeBlockProps.
	bordered := matrix.RenderString(
		matrix.CodeBlock(matrix.CodeBlockProps{
			Code:            "x = 42\ny = 7",
			Lang:            "python",
			ShowLineNumbers: true,
			ID:              "py-snippet",
			Style:           matrix.NewStyle().WithBorder(matrix.BorderSingle),
		}),
		matrix.WithWindowSize(30, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	for _, want := range []string{"┌", "1 │ x = 42", "2 │ y = 7"} {
		if !strings.Contains(bordered, want) {
			t.Fatalf("expected %q in bordered CodeBlock:\n%s", want, bordered)
		}
	}
}

func TestMarkdownHeadingsInlineAndOSC8Links(t *testing.T) {
	md := strings.Join([]string{
		"# Title Heading",
		"",
		"## Section Heading",
		"",
		"### Subsection",
		"",
		"#### Level Four",
		"##### Level Five",
		"###### Level Six",
		"",
		"Setext H1",
		"=========",
		"",
		"Plain **bold** *italic* _under_ ***both*** ~~strike~~ `inline` `` `code` ``.",
		"Intraword snake_case_ident and escaped \\*stars\\* \\[raw\\].",
		"Nested ***bold** italic* and ***ital* bold**.",
		"Links: [**Matrix** Docs](docs/guide.md) and <https://go.dev> and https://example.com/wiki/Go_(lang). Also www.example.org/docs.",
	}, "\n")

	h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
		Content: md,
		BaseURL: "https://matrix.dev/v1/",
		ID:      "doc-root",
	}), matrixtest.WithSize(90, 38))

	vt := matrixtest.NewVT(90, 38)
	vt.Feed(h.Terminal().TakeOutput())

	// Headings + accent rules below H1/H2.
	tx, ty, ok := findVTCell(vt, "Title Heading")
	if !ok {
		t.Fatalf("missing H1:\n%s", vt.Text())
	}
	if !vt.At(tx, ty).Attrs.Has(matrix.AttrBold) {
		t.Fatalf("expected H1 to be bold")
	}
	if !strings.Contains(vt.RowText(ty+1), "━") {
		t.Fatalf("expected heavy accent rule below H1, got row %q", vt.RowText(ty+1))
	}

	_, sy, ok := findVTCell(vt, "Section Heading")
	if !ok {
		t.Fatalf("missing H2:\n%s", vt.Text())
	}
	if !strings.Contains(vt.RowText(sy+1), "─") {
		t.Fatalf("expected subtle underline rule below H2, got row %q", vt.RowText(sy+1))
	}
	if _, _, ok := findVTCell(vt, "Setext H1"); !ok {
		t.Fatalf("missing Setext H1:\n%s", vt.Text())
	}
	for _, lvl := range []string{"Subsection", "Level Four", "Level Five", "Level Six"} {
		if x, y, ok := findVTCell(vt, lvl); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrBold) {
			t.Fatalf("expected bold heading %q:\n%s", lvl, vt.Text())
		}
	}
	if x, y, ok := findVTCell(vt, "Level Six"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrItalic) {
		t.Fatalf("expected H6 to be italic as well as bold")
	}

	// Inline attributes.
	if x, y, ok := findVTCell(vt, "bold"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrBold) {
		t.Fatalf("expected bold attr on 'bold'")
	}
	if x, y, ok := findVTCell(vt, "italic"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrItalic) {
		t.Fatalf("expected italic attr on 'italic'")
	}
	if x, y, ok := findVTCell(vt, "under"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrItalic) {
		t.Fatalf("expected italic attr on '_under_'")
	}
	if x, y, ok := findVTCell(vt, "both"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrBold|matrix.AttrItalic) {
		t.Fatalf("expected bold+italic on '***both***', got attrs=%v", vt.At(x, y).Attrs)
	}
	if x, y, ok := findVTCell(vt, "strike"); !ok || !vt.At(x, y).Attrs.Has(matrix.AttrStrikethrough) {
		t.Fatalf("expected strikethrough on '~~strike~~'")
	}

	// Intraword underscore & escapes stay literal (not italic, no raw backslashes).
	if x, y, ok := findVTCell(vt, "snake_case_ident"); !ok || vt.At(x+6, y).Attrs.Has(matrix.AttrItalic) {
		t.Fatalf("intraword underscores must not trigger italics:\n%s", vt.Text())
	}
	if _, _, ok := findVTCell(vt, "*stars* [raw]"); !ok {
		t.Fatalf("expected escaped markdown characters rendered literally:\n%s", vt.Text())
	}
	if _, _, ok := findVTCell(vt, "`code`"); !ok {
		t.Fatalf("expected multi-backtick inline code '`code`' preserved:\n%s", vt.Text())
	}

	// OSC 8 hyperlinks: relative BaseURL resolution, angle autolink, bare GFM autolink.
	mx, my, ok := findVTCell(vt, "Matrix")
	if !ok {
		t.Fatalf("missing link label 'Matrix':\n%s", vt.Text())
	}
	mc := vt.At(mx, my)
	if mc.Link != "https://matrix.dev/v1/docs/guide.md" {
		t.Fatalf("resolved OSC 8 link = %q, want %q", mc.Link, "https://matrix.dev/v1/docs/guide.md")
	}
	if !mc.Attrs.Has(matrix.AttrBold | matrix.AttrUnderline) {
		t.Fatalf("expected nested bold+underline on '[**Matrix** Docs]', got %v", mc.Attrs)
	}

	gx, gy, ok := findVTCell(vt, "https://go.dev")
	if !ok || vt.At(gx, gy).Link != "https://go.dev" {
		t.Fatalf("expected OSC 8 angle autolink 'https://go.dev', got %q", vt.At(gx, gy).Link)
	}

	wx, wy, ok := findVTCell(vt, "https://example.com/wiki/Go_(lang)")
	if !ok || vt.At(wx, wy).Link != "https://example.com/wiki/Go_(lang)" {
		t.Fatalf("expected OSC 8 bare autolink keeping balanced parens and trimming trailing dot, got %q", vt.At(wx, wy).Link)
	}
	ux, uy, ok := findVTCell(vt, "www.example.org/docs")
	if !ok || vt.At(ux, uy).Link != "https://www.example.org/docs" {
		t.Fatalf("expected www bare autolink normalized to https://, got %q", vt.At(ux, uy).Link)
	}
}

func TestNestedEmphasisSharedClosingTripleRun(t *testing.T) {
	type segment struct {
		text       string
		wantBold   bool
		wantItalic bool
	}

	cases := []struct {
		name      string
		md        string
		wantText  string
		forbidSub string
		segments  []segment
	}{
		{
			name:      "bold_nested_italic_star",
			md:        "**bold *italic***",
			wantText:  "bold italic",
			forbidSub: "*",
			segments: []segment{
				{text: "bold ", wantBold: true, wantItalic: false},
				{text: "italic", wantBold: true, wantItalic: true},
			},
		},
		{
			name:      "italic_nested_bold_star",
			md:        "*italic **bold***",
			wantText:  "italic bold",
			forbidSub: "*",
			segments: []segment{
				{text: "italic ", wantBold: false, wantItalic: true},
				{text: "bold", wantBold: true, wantItalic: true},
			},
		},
		{
			name:      "bold_nested_italic_underscore",
			md:        "__bold _italic___",
			wantText:  "bold italic",
			forbidSub: "_",
			segments: []segment{
				{text: "bold ", wantBold: true, wantItalic: false},
				{text: "italic", wantBold: true, wantItalic: true},
			},
		},
		{
			name:      "italic_nested_bold_underscore",
			md:        "_italic __bold___",
			wantText:  "italic bold",
			forbidSub: "_",
			segments: []segment{
				{text: "italic ", wantBold: false, wantItalic: true},
				{text: "bold", wantBold: true, wantItalic: true},
			},
		},
		{
			name:     "bold_with_trailing_literal_star",
			md:       "**bold***",
			wantText: "bold*",
			segments: []segment{
				{text: "bold", wantBold: true, wantItalic: false},
				{text: "*", wantBold: false, wantItalic: false},
			},
		},
		{
			name:     "bold_with_trailing_literal_underscore",
			md:       "__bold___",
			wantText: "bold_",
			segments: []segment{
				{text: "bold", wantBold: true, wantItalic: false},
				{text: "_", wantBold: false, wantItalic: false},
			},
		},
		{
			name:      "bold_multiple_inner_italics_shared_close",
			md:        "**bold *a* and *b***",
			wantText:  "bold a and b",
			forbidSub: "*",
			segments: []segment{
				{text: "bold ", wantBold: true, wantItalic: false},
				{text: "a", wantBold: true, wantItalic: true},
				{text: " and ", wantBold: true, wantItalic: false},
				{text: "b", wantBold: true, wantItalic: true},
			},
		},
		{
			name:     "bold_closed_inner_italic_then_trailing_star",
			md:       "**bold *a* and b***",
			wantText: "bold a and b*",
			segments: []segment{
				{text: "bold ", wantBold: true, wantItalic: false},
				{text: "a", wantBold: true, wantItalic: true},
				{text: " and b", wantBold: true, wantItalic: false},
				{text: "*", wantBold: false, wantItalic: false},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: tc.md}), matrixtest.WithSize(60, 4))
			vt := matrixtest.NewVT(60, 4)
			vt.Feed(h.Terminal().TakeOutput())

			row := vt.RowText(0)
			if row != tc.wantText {
				t.Fatalf("rendered row = %q, want %q\nscreen:\n%s", row, tc.wantText, vt.Text())
			}
			if got := strings.TrimSpace(vt.Text()); got != tc.wantText {
				t.Fatalf("rendered screen = %q, want %q", got, tc.wantText)
			}
			if tc.forbidSub != "" && strings.Contains(row, tc.forbidSub) {
				t.Fatalf("unexpected literal %q in rendered row %q", tc.forbidSub, row)
			}

			col := 0
			for _, seg := range tc.segments {
				for _, r := range seg.text {
					cell := vt.At(col, 0)
					if cell.Str != string(r) {
						t.Fatalf("col %d: got cell %q, want %q (row=%q)", col, cell.Str, string(r), row)
					}
					if r != ' ' {
						gotBold := cell.Attrs.Has(matrix.AttrBold)
						gotItalic := cell.Attrs.Has(matrix.AttrItalic)
						if gotBold != seg.wantBold || gotItalic != seg.wantItalic {
							t.Fatalf("segment %q col %d (%q): bold=%v italic=%v, want bold=%v italic=%v (attrs=%v)",
								seg.text, col, string(r), gotBold, gotItalic, seg.wantBold, seg.wantItalic, cell.Attrs)
						}
					}
					col += matrix.StringWidth(string(r))
				}
			}
			if col != matrix.StringWidth(tc.wantText) {
				t.Fatalf("checked %d cols, want %d for %q", col, matrix.StringWidth(tc.wantText), tc.wantText)
			}
		})
	}

	t.Run("pathological_unclosed_nested_linear_time", func(t *testing.T) {
		inputs := []struct {
			name string
			src  string
		}{
			{
				name: "unclosed_bold_and_italic_2000",
				src:  strings.Repeat("**a *b ", 2000),
			},
			{
				name: "unclosed_italic_with_trailing_triple_5000",
				src:  strings.Repeat("*a ", 5000) + "b***",
			},
			{
				name: "unclosed_italic_dual_inner_with_trailing_triple_2000",
				src:  strings.Repeat("*a **b**c ", 2000) + "d***",
			},
		}
		for _, tc := range inputs {
			t.Run(tc.name, func(t *testing.T) {
				start := time.Now()
				out := matrix.RenderString(
					matrix.Markdown(matrix.MarkdownProps{Content: tc.src}),
					matrix.WithWindowSize(80, 24),
					matrix.WithColorProfile(matrix.ProfilePlain),
				)
				dur := time.Since(start)
				if len(out) == 0 {
					t.Fatalf("expected non-empty rendered output")
				}
				if dur > 10*time.Second {
					t.Fatalf("%s took %v (expected linear time)", tc.name, dur)
				}
			})
		}
	})
}

func TestMarkdownMaxWidth(t *testing.T) {
	md := "One two three four five six seven eight nine ten eleven twelve thirteen fourteen."
	plain := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{
			Content:  md,
			MaxWidth: 24,
		}),
		matrix.WithWindowSize(80, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	lines := strings.Split(strings.TrimRight(plain, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("expected MaxWidth=24 to wrap paragraph into >=3 lines, got:\n%s", plain)
	}
	for i, line := range lines {
		if w := matrix.StringWidth(line); w > 24 {
			t.Errorf("line %d exceeds MaxWidth 24 (width=%d): %q", i, w, line)
		}
	}
}

func TestMarkdownOSC8RejectsControlChars(t *testing.T) {
	md := strings.Join([]string{
		"[BadESC](https://evil.test/\x1b]52;c;abc\x07)",
		"[BadBEL](https://evil.test/\x07bel)",
		"[BadC1](https://evil.test/\u009cst)",
		"<https://evil.test/\x1b[31m>",
		"https://safe.test/ok\x1b[31m",
	}, "\n\n")

	styled := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{Content: md}),
		matrix.WithWindowSize(80, 0),
		matrix.WithColorProfile(matrix.ProfileTrueColor),
	)
	if strings.Contains(styled, "evil.test") && strings.Contains(styled, "\x1b]8;;https://evil.test") {
		t.Fatalf("OSC 8 must reject URLs containing control characters:\n%q", styled)
	}
	if strings.Contains(styled, "]52;c;") {
		t.Fatalf("control-char escape payload leaked into output:\n%q", styled)
	}
	// Bare autolink stops before the control char and links only the safe prefix.
	if !strings.Contains(styled, "\x1b]8;;https://safe.test/ok\x1b\\") {
		t.Fatalf("expected safe prefix of bare autolink to link cleanly:\n%q", styled)
	}
	for _, label := range []string{"BadESC", "BadBEL", "BadC1"} {
		if !strings.Contains(styled, label) {
			t.Fatalf("expected link label %q to still render safely:\n%s", label, styled)
		}
	}
}

func TestMarkdownBlockquotesListsTaskListsAndDividers(t *testing.T) {
	md := strings.Join([]string{
		"> Outer quote",
		">",
		">> Nested quote",
		"",
		"---",
		"",
		"- Top bullet",
		"  - Nested bullet",
		"    - Deep bullet",
		"- [x] Completed task",
		"- [ ] Pending task",
		"",
		"1. First ordered",
		"  - Sub under ordered",
		"2. Second ordered with https://example.com/very-long-segment-that-wraps-cleanly",
	}, "\n")

	h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(50, 26))
	vt := matrixtest.NewVT(50, 26)
	vt.Feed(h.Terminal().TakeOutput())

	// Blockquotes render left heavy bars; nested quote renders two bars.
	_, oqY, ok := findVTCell(vt, "Outer quote")
	if !ok || !strings.Contains(vt.RowText(oqY), "┃") {
		t.Fatalf("expected left accent bar on outer blockquote:\n%s", vt.Text())
	}
	_, nqY, ok := findVTCell(vt, "Nested quote")
	if !ok || strings.Count(vt.RowText(nqY), "┃") < 2 {
		t.Fatalf("expected two nested left accent bars on '>> Nested quote', got %q", vt.RowText(nqY))
	}

	// Horizontal rule via Divider.
	foundRule := false
	for y := 0; y < vt.H; y++ {
		if strings.Contains(vt.RowText(y), "────────") {
			foundRule = true
			break
		}
	}
	if !foundRule {
		t.Fatalf("expected Divider horizontal rule:\n%s", vt.Text())
	}

	// Nested bullet indentation strictly increases by level.
	topX, _, ok1 := findVTCell(vt, "Top bullet")
	nestX, _, ok2 := findVTCell(vt, "Nested bullet")
	deepX, _, ok3 := findVTCell(vt, "Deep bullet")
	if !ok1 || !ok2 || !ok3 || !(topX < nestX && nestX < deepX) {
		t.Fatalf("expected strictly increasing indent for nested lists: top=%d nest=%d deep=%d\n%s", topX, nestX, deepX, vt.Text())
	}

	// GFM task lists render checked & unchecked glyphs.
	if _, _, ok := findVTCell(vt, "☑ Completed task"); !ok {
		t.Fatalf("expected checked task item '☑ Completed task':\n%s", vt.Text())
	}
	if _, _, ok := findVTCell(vt, "☐ Pending task"); !ok {
		t.Fatalf("expected unchecked task item '☐ Pending task':\n%s", vt.Text())
	}

	// Ordered list + 2-space nested sub-item under ordered item.
	firstX, _, okA := findVTCell(vt, "First ordered")
	subX, _, okB := findVTCell(vt, "Sub under ordered")
	if !okA || !okB || subX <= firstX {
		t.Fatalf("expected sub-list indented inside ordered item: first=%d sub=%d\n%s", firstX, subX, vt.Text())
	}
	if _, _, ok := findVTCell(vt, "2. Second ordered"); !ok {
		t.Fatalf("expected second ordered item '2. Second ordered':\n%s", vt.Text())
	}
}

func TestMarkdownBlockquoteLazyContinuationAndNesting(t *testing.T) {
	t.Run("lazy paragraph continues while non-paragraph blocks do not", func(t *testing.T) {
		md := strings.Join([]string{
			"> ParaOne",
			"LazyJoined",
			"",
			"> # QuotedHeading",
			"AfterHeadingOutside",
			"",
			"> ```",
			"> fenced_code",
			"> ```",
			"AfterFenceOutside",
			"",
			"> ```",
			"> unclosed_code",
			"AfterUnclosedOutside",
		}, "\n")

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(60, 28))
		vt := matrixtest.NewVT(60, 28)
		vt.Feed(h.Terminal().TakeOutput())

		// ParaOne and LazyJoined merge into the same quoted paragraph.
		_, pY, ok := findVTCell(vt, "ParaOne LazyJoined")
		if !ok || strings.Count(vt.RowText(pY), "┃") != 1 {
			t.Fatalf("expected lazy continuation inside blockquote paragraph:\n%s", vt.Text())
		}
		// Lines following a heading, closed fence, or unclosed fence inside a quote MUST be outside.
		for _, outside := range []string{"AfterHeadingOutside", "AfterFenceOutside", "AfterUnclosedOutside"} {
			_, y, ok := findVTCell(vt, outside)
			if !ok {
				t.Fatalf("missing %q:\n%s", outside, vt.Text())
			}
			if strings.Contains(vt.RowText(y), "┃") {
				t.Fatalf("%q must NOT be inside a blockquote, got row %q", outside, vt.RowText(y))
			}
		}
	})

	t.Run("nested blockquotes with lazy continuation and blank break", func(t *testing.T) {
		md := strings.Join([]string{
			"> > NestedStart",
			"NestedLazy",
			"",
			"> > ClosedInner",
			"> >",
			"FullyOutside",
			"",
			"> > # InnerHeading",
			"OutsideAfterInnerHeading",
			"",
			"> > DeepA",
			">",
			"> OuterB",
		}, "\n")

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(60, 28))
		vt := matrixtest.NewVT(60, 28)
		vt.Feed(h.Terminal().TakeOutput())

		_, nlY, ok := findVTCell(vt, "NestedStart NestedLazy")
		if !ok || strings.Count(vt.RowText(nlY), "┃") != 2 {
			t.Fatalf("expected lazy continuation inside nested blockquote (2 bars):\n%s", vt.Text())
		}
		for _, outside := range []string{"FullyOutside", "OutsideAfterInnerHeading"} {
			_, y, ok := findVTCell(vt, outside)
			if !ok {
				t.Fatalf("missing %q:\n%s", outside, vt.Text())
			}
			if strings.Count(vt.RowText(y), "┃") != 0 {
				t.Fatalf("expected %q outside all blockquotes (0 bars), got %q", outside, vt.RowText(y))
			}
		}
		_, obY, ok := findVTCell(vt, "OuterB")
		if !ok || strings.Count(vt.RowText(obY), "┃") != 1 {
			t.Fatalf("expected OuterB inside outer blockquote only (1 bar), got %q\n%s", vt.RowText(obY), vt.Text())
		}
	})

	t.Run("lazy setext underline does not promote heading", func(t *testing.T) {
		md := "> Foo\n==="
		plain := matrix.RenderString(
			matrix.Markdown(matrix.MarkdownProps{Content: md}),
			matrix.WithWindowSize(40, 0),
			matrix.WithColorProfile(matrix.ProfilePlain),
		)
		if !strings.Contains(plain, "Foo ===") {
			t.Fatalf("expected lazy '===' to remain paragraph text, got:\n%s", plain)
		}
		if strings.Contains(plain, "━") {
			t.Fatalf("lazy '===' must not create an H1 underline rule:\n%s", plain)
		}
	})
}

func TestMarkdownGFMTableWithAlignment(t *testing.T) {
	md := strings.Join([]string{
		"| LeftCol | CenterCol | RightCol |",
		"| :--- | :---: | ---: |",
		"| `a|b` | mid | 42 |",
		"| [Docs](https://go.dev) \\| beta | long wrapping text inside a table cell | 100 |",
	}, "\n")

	h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(64, 16))
	vt := matrixtest.NewVT(64, 16)
	vt.Feed(h.Terminal().TakeOutput())

	screen := vt.Text()
	for _, want := range []string{"╭", "╰", "│", "LeftCol", "CenterCol", "RightCol", "a|b", "Docs | beta", "42", "100"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("table output missing %q:\n%s", want, screen)
		}
	}
	if dx, dy, ok := findVTCell(vt, "Docs"); !ok || vt.At(dx, dy).Link != "https://go.dev" {
		t.Fatalf("expected OSC 8 link inside GFM table cell, got %q", vt.At(dx, dy).Link)
	}

	// Verify header cells are bold.
	hx, hy, ok := findVTCell(vt, "LeftCol")
	if !ok || !vt.At(hx, hy).Attrs.Has(matrix.AttrBold) {
		t.Fatalf("expected bold table header cell:\n%s", screen)
	}

	// Verify alignment inside column cell bounds.
	midX, midY, ok := findVTCell(vt, "mid")
	if !ok {
		t.Fatalf("missing 'mid' cell:\n%s", screen)
	}
	rowStr := vt.RowText(midY)
	var bars []int
	col := 0
	for _, r := range rowStr {
		if r == '│' {
			bars = append(bars, col)
		}
		col += matrix.StringWidth(string(r))
	}
	if len(bars) != 4 {
		t.Fatalf("expected 4 vertical borders on 3-column table row, got %v in %q", bars, rowStr)
	}

	abX, _, _ := findVTCell(vt, "a|b")
	if abX != bars[0]+2 {
		t.Fatalf("expected left-aligned cell at x=%d, got %d in %q", bars[0]+2, abX, rowStr)
	}

	col1Center := (bars[1] + 1 + bars[2]) / 2
	midCenter := midX + 1
	if midCenter < col1Center-2 || midCenter > col1Center+2 {
		t.Fatalf("expected centered cell near x=%d, got center=%d (bars=%v) in %q", col1Center, midCenter, bars, rowStr)
	}

	nX, _, _ := findVTCell(vt, "42")
	if nX+2 != bars[3]-1 {
		t.Fatalf("expected right-aligned '42' ending at x=%d, got end=%d in %q", bars[3]-1, nX+2, rowStr)
	}
}

func TestMarkdownTableEscapedPipes(t *testing.T) {
	md := strings.Join([]string{
		`| ColA | ColB |`,
		`| --- | --- |`,
		`| foo\\|bar |`,
		`| left\|pipe | right |`,
		`| slash\\\|pipe | end\\|`,
		`| tick ` + "`" + ` lone | second |`,
	}, "\n")

	plain := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{Content: md}),
		matrix.WithWindowSize(60, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	lines := strings.Split(plain, "\n")

	findRow := func(sub string) string {
		for _, line := range lines {
			if strings.Contains(line, sub) {
				return line
			}
		}
		return ""
	}

	// Row 1: foo\\|bar splits into two cells: "foo\" and "bar".
	r1 := findRow("foo\\")
	if r1 == "" || !strings.Contains(r1, "bar") {
		t.Fatalf("expected 'foo\\\\|bar' to split into cells 'foo\\' and 'bar':\n%s", plain)
	}
	// Verify there is a column border │ between foo\ and bar.
	fooIdx := strings.Index(r1, "foo\\")
	barIdx := strings.Index(r1, "bar")
	if fooIdx < 0 || barIdx < 0 || !strings.Contains(r1[fooIdx:barIdx], "│") {
		t.Fatalf("expected column divider between 'foo\\' and 'bar' in %q", r1)
	}

	// Row 2: left\|pipe keeps literal '|' inside ColA and "right" in ColB.
	r2 := findRow("left|pipe")
	if r2 == "" || !strings.Contains(r2, "right") {
		t.Fatalf("expected 'left\\|pipe' as single cell with literal pipe:\n%s", plain)
	}

	// Row 3: slash\\\|pipe renders "slash\|pipe" in ColA and "end\" in ColB.
	r3 := findRow(`slash\|pipe`)
	if r3 == "" || !strings.Contains(r3, `end\`) {
		t.Fatalf("expected 'slash\\\\\\|pipe' -> 'slash\\|pipe' and 'end\\\\|' -> 'end\\':\n%s", plain)
	}

	// Row 4: unclosed backtick does not swallow cell separator.
	r4 := findRow("tick ` lone")
	if r4 == "" || !strings.Contains(r4, "second") {
		t.Fatalf("expected unclosed backtick not to swallow table delimiter:\n%s", plain)
	}
	tIdx := strings.Index(r4, "tick ` lone")
	sIdx := strings.Index(r4, "second")
	if !strings.Contains(r4[tIdx:sIdx], "│") {
		t.Fatalf("expected column divider between 'tick ` lone' and 'second' in %q", r4)
	}

	// Escaped pipe line underlined by "---" is a Setext H2 heading, NOT a table.
	setextPlain := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{Content: "foo \\| bar\n---"}),
		matrix.WithWindowSize(40, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	if strings.Contains(setextPlain, "╭") {
		t.Fatalf("setext heading 'foo \\| bar\\n---' must not be parsed as a GFM table:\n%s", setextPlain)
	}
	if !strings.Contains(setextPlain, "foo | bar") {
		t.Fatalf("expected Setext H2 heading text 'foo | bar', got:\n%s", setextPlain)
	}
}

func TestMarkdownFencedCodeAndLineNumbers(t *testing.T) {
	md := strings.Join([]string{
		"```go",
		"package demo",
		"func add(a, b int) int { return a + b }",
		"```",
		"",
		"~~~json",
		`{"ok": true}`,
		"~~~",
	}, "\n")

	h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
		Content:         md,
		ShowLineNumbers: true,
	}), matrixtest.WithSize(64, 18))
	vt := matrixtest.NewVT(64, 18)
	vt.Feed(h.Terminal().TakeOutput())

	for _, want := range []string{"go", "1 │ package demo", "2 │ func add", "json", `1 │ {"ok": true}`} {
		if _, _, ok := findVTCell(vt, want); !ok {
			t.Fatalf("missing %q in rendered code blocks:\n%s", want, vt.Text())
		}
	}

	// Verify keyword highlighting color on "package" differs from plain identifier "demo".
	px, py, _ := findVTCell(vt, "package")
	dx, dy, _ := findVTCell(vt, "demo")
	if vt.At(px, py).FG == vt.At(dx, dy).FG {
		t.Fatalf("expected syntax-highlighted keyword 'package' FG != identifier 'demo' FG")
	}
}

func TestMarkdownImageLoaderAndFallback(t *testing.T) {
	md := "Before\n\n![Architecture Diagram](arch.png)\n\nAfter"

	// 1. Nil ImageLoader -> styled fallback alt text.
	hNil := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(50, 12))
	hNil.ExpectText("[image: Architecture Diagram]")

	// 2. ImageLoader returning nil -> styled fallback alt text.
	hMiss := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
		Content:     md,
		ImageLoader: func(string) *matrix.Framebuffer { return nil },
	}), matrixtest.WithSize(50, 12))
	hMiss.ExpectText("[image: Architecture Diagram]")

	// 3. ImageLoader returning populated Framebuffer -> renders native Image, no fallback text.
	fb := matrix.NewFramebuffer(8, 4)
	fb.Clear(matrix.RGB(40, 200, 120))
	var loadedSrc string
	hImg := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
		Content: md,
		ImageLoader: func(src string) *matrix.Framebuffer {
			loadedSrc = src
			return fb
		},
	}), matrixtest.WithSize(50, 12))

	if loadedSrc != "arch.png" {
		t.Fatalf("ImageLoader received %q, want %q", loadedSrc, "arch.png")
	}
	if hImg.Contains("[image: Architecture Diagram]") {
		t.Fatalf("expected native Image instead of fallback text:\n%s", hImg.PlainText())
	}

	vt := matrixtest.NewVT(50, 12)
	vt.Feed(hImg.Terminal().TakeOutput())
	_, beforeY, ok1 := findVTCell(vt, "Before")
	_, afterY, ok2 := findVTCell(vt, "After")
	if !ok1 || !ok2 || afterY <= beforeY+1 {
		t.Fatalf("expected native Image rows between Before (y=%d) and After (y=%d):\n%s", beforeY, afterY, vt.Text())
	}
	foundPixelColor := false
	for y := beforeY + 1; y < afterY; y++ {
		for x := 0; x < 10; x++ {
			c := vt.At(x, y)
			if (c.FG.Kind == 1 && c.FG.R == 40 && c.FG.G == 200 && c.FG.B == 120) ||
				(c.BG.Kind == 1 && c.BG.R == 40 && c.BG.G == 200 && c.BG.B == 120) {
				foundPixelColor = true
				break
			}
		}
	}
	if !foundPixelColor {
		t.Fatalf("expected rendered Image cells with framebuffer RGB(40,200,120) between Before and After")
	}
}

func TestMarkdownLiveThemeSwitch(t *testing.T) {
	md := "# Live Heading\n\n```go\nfunc themeTest() {}\n```"
	app := matrix.View(func(c *matrix.Ctx) matrix.Node {
		tc := matrix.UseThemeControls(c)
		matrix.UseCommands(c, matrix.Command("flip", "toggle theme", tc.ToggleMode, "alt+t"))
		return matrix.Markdown(matrix.MarkdownProps{Content: md})
	})

	h := matrixtest.Render(t, matrix.ThemeProvider(matrix.ThemeProviderProps{
		DefaultMode: matrix.ModeDark,
	}, app()), matrixtest.WithSize(60, 14))

	vt := matrixtest.NewVT(60, 14)
	vt.Feed(h.Terminal().TakeOutput())

	hx, hy, ok := findVTCell(vt, "Live Heading")
	if !ok {
		t.Fatalf("missing heading in dark mode:\n%s", vt.Text())
	}
	fx, fy, ok := findVTCell(vt, "func")
	if !ok {
		t.Fatalf("missing code keyword in dark mode:\n%s", vt.Text())
	}
	darkHeadingFG := vt.At(hx, hy).FG
	darkFuncFG := vt.At(fx, fy).FG

	// Live toggle from Dark to Light theme.
	h.Press("alt+t")
	vt.Feed(h.Terminal().TakeOutput())

	lightHeadingFG := vt.At(hx, hy).FG
	lightFuncFG := vt.At(fx, fy).FG
	if darkHeadingFG == lightHeadingFG {
		t.Fatalf("expected heading color to update on live Dark->Light switch, both were %+v", darkHeadingFG)
	}
	if darkFuncFG == lightFuncFG {
		t.Fatalf("expected code block keyword color to update on live Dark->Light switch, both were %+v", darkFuncFG)
	}
}

func TestMarkdownRenderStringOneShot(t *testing.T) {
	doc := strings.Join([]string{
		"# Release Notes",
		"",
		"Read the [changelog](CHANGELOG.md) for **v1.0** highlights.",
		"",
		"| Area | Status |",
		"| :--- | ---: |",
		"| Syntax | Ready |",
		"| Markdown | Ready |",
		"",
		"```rust",
		"pub fn main() { println!(\"ok\"); }",
		"```",
	}, "\n")

	styled := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{
			Content: doc,
			BaseURL: "https://example.com/matrix/",
		}),
		matrix.WithWindowSize(60, 0),
		matrix.WithTheme(matrix.DefaultLightTheme()),
		matrix.WithColorProfile(matrix.ProfileTrueColor),
	)
	if !strings.Contains(styled, "38;2;") {
		t.Fatalf("expected TrueColor SGR escapes in RenderString output")
	}
	if !strings.Contains(styled, "\x1b]8;;https://example.com/matrix/CHANGELOG.md\x1b\\") {
		t.Fatalf("expected OSC 8 hyperlink in RenderString output:\n%q", styled)
	}
	for _, want := range []string{"Release Notes", "changelog", "v1.0", "Syntax", "Ready", "println!"} {
		if !strings.Contains(styled, want) {
			t.Fatalf("RenderString output missing %q:\n%s", want, styled)
		}
	}

	// Plain profile strips all escapes while preserving structure & width <= 60.
	plain := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{Content: doc}),
		matrix.WithWindowSize(60, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("expected zero ANSI escapes in ProfilePlain RenderString:\n%q", plain)
	}
	for i, line := range strings.Split(plain, "\n") {
		if w := matrix.StringWidth(line); w > 60 {
			t.Errorf("line %d exceeds RenderWidth 60 (width=%d): %q", i, w, line)
		}
	}
}

func TestLinearPerformanceLargeInputs(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	// 50KB single-line code input (worst case for O(N^2) span concatenation).
	bigLine := strings.Repeat("a + b * (c - d) == 0; ", 2400) // ~52KB single line
	startCode := time.Now()
	lines := matrix.Highlight(bigLine, "go", th)
	codeDur := time.Since(startCode)
	assertLossless(t, bigLine, lines)
	t.Logf("52KB single-line Go Highlight: %v", codeDur)
	if codeDur > 2*time.Second {
		t.Fatalf("52KB single-line Highlight took %v (want <= 2s)", codeDur)
	}

	// 55KB multi-line TypeScript code block with template literals.
	bigMulti := strings.Repeat("const msg = `hello ${a + b}` + 42; // comment\n", 1200) // ~55KB
	startMulti := time.Now()
	multiLines := matrix.Highlight(bigMulti, "ts", th)
	multiDur := time.Since(startMulti)
	assertLossless(t, bigMulti, multiLines)
	t.Logf("55KB multi-line TS Highlight: %v", multiDur)
	if multiDur > 2*time.Second {
		t.Fatalf("55KB multi-line Highlight took %v (want <= 2s)", multiDur)
	}

	// 50KB Markdown document (single paragraph + blocks; worst case for O(N^2) inline span concatenation).
	bigPara := strings.Repeat("Lorem ipsum dolor sit amet, **consectetur** `adipiscing` elit. ", 850) // ~53KB
	startMD := time.Now()
	out := matrix.RenderString(
		matrix.Markdown(matrix.MarkdownProps{Content: bigPara}),
		matrix.WithWindowSize(80, 0),
		matrix.WithColorProfile(matrix.ProfilePlain),
	)
	mdDur := time.Since(startMD)
	t.Logf("53KB Markdown View RenderString: %v", mdDur)
	if !strings.Contains(out, "consectetur") {
		t.Fatalf("expected rendered large markdown paragraph to contain text")
	}
	if mdDur > 10*time.Second {
		t.Fatalf("53KB Markdown RenderString took %v (expected linear time)", mdDur)
	}
}

func TestMarkdownListAndTableLazyContinuationEdgeCases(t *testing.T) {
	md := strings.Join([]string{
		"- ListPara",
		"ListLazyJoined",
		"",
		"- # ListHeading",
		"OutsideListAfterHeading",
		"",
		"- ```",
		"  list_fenced",
		"  ```",
		"OutsideListAfterFence",
		"",
		"> | A | B |",
		"> | --- | --- |",
		"> | 1 | 2 |",
		"OutsideQuoteAfterTable",
		"",
		">     indented_code",
		"OutsideQuoteAfterIndentedCode",
		"",
		"> > | C | D |",
		"> > | --- | --- |",
		"OutsideNestedQuoteAfterTable",
		"",
		"> - QuotedItem",
		"QuotedItemLazy",
		"",
		"> - QuotedItemBlank",
		">",
		"OutsideAfterQuotedItemBlank",
	}, "\n")

	h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(70, 44))
	vt := matrixtest.NewVT(70, 44)
	vt.Feed(h.Terminal().TakeOutput())

	// List paragraph accepts lazy continuation.
	if _, _, ok := findVTCell(vt, "ListPara ListLazyJoined"); !ok {
		t.Fatalf("expected lazy continuation merged into list paragraph:\n%s", vt.Text())
	}
	// Non-paragraph list items reject lazy continuation (outside list starts at x=0).
	for _, outside := range []string{"OutsideListAfterHeading", "OutsideListAfterFence"} {
		x, _, ok := findVTCell(vt, outside)
		if !ok {
			t.Fatalf("missing %q:\n%s", outside, vt.Text())
		}
		if x != 0 {
			t.Fatalf("expected %q outside list at x=0, got x=%d\n%s", outside, x, vt.Text())
		}
	}
	// Blockquote ending in table, indented code, nested table, or trailing blank after list rejects lazy continuation.
	for _, outside := range []string{
		"OutsideQuoteAfterTable",
		"OutsideQuoteAfterIndentedCode",
		"OutsideNestedQuoteAfterTable",
		"OutsideAfterQuotedItemBlank",
	} {
		_, y, ok := findVTCell(vt, outside)
		if !ok {
			t.Fatalf("missing %q:\n%s", outside, vt.Text())
		}
		if strings.Contains(vt.RowText(y), "┃") {
			t.Fatalf("%q must NOT be inside a blockquote, got row %q", outside, vt.RowText(y))
		}
	}
	// Blockquote ending in list item with open paragraph DOES accept lazy continuation.
	_, qlY, ok := findVTCell(vt, "QuotedItem QuotedItemLazy")
	if !ok || strings.Count(vt.RowText(qlY), "┃") != 1 {
		t.Fatalf("expected lazy continuation inside quoted list item:\n%s", vt.Text())
	}
}

func TestDoSLinearTime(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	mdCases := []struct {
		name string
		src  string
	}{
		{
			name: "nested_blockquotes_20x20",
			src:  strings.Repeat(strings.Repeat("> ", 20)+"x\nx\n", 20),
		},
		{
			name: "alternating_blockquote_lazy_10k",
			src:  strings.Repeat("> x\nx\n", 10000),
		},
		{
			name: "nested_lists_20x20",
			src:  strings.Repeat(strings.Repeat("- ", 20)+"x\nx\n", 20),
		},
		{
			name: "alternating_list_lazy_10k",
			src:  strings.Repeat("- x\nx\n", 10000),
		},
		{
			name: "list_item_indented_lazy_10k",
			src:  "- x\n" + strings.Repeat("  x\nx\n", 10000),
		},
		{
			name: "nested_single_list_item_20x20",
			src:  strings.Repeat("- ", 20) + "x\n" + strings.Repeat(strings.Repeat("  ", 20)+"x\nx\n", 20),
		},
		{
			name: "table_backticks_20k",
			src:  "| " + strings.Repeat("`a ", 20000) + " |\n| --- |",
		},
		{
			name: "unmatched_open_brackets_50k",
			src:  strings.Repeat("[", 50000),
		},
		{
			name: "unmatched_image_brackets_50k",
			src:  strings.Repeat("![", 50000),
		},
		{
			name: "balanced_brackets_no_paren_25k",
			src:  strings.Repeat("[", 25000) + strings.Repeat("]", 25000),
		},
		{
			name: "nested_brackets_trailing_link_25k",
			src:  strings.Repeat("[", 25000) + "a](https://example.com)",
		},
		{
			name: "unclosed_link_parens_20k",
			src:  strings.Repeat("[a](", 20000) + ")",
		},
		{
			name: "unclosed_angle_dest_20k",
			src:  strings.Repeat("[a](<", 20000) + ">)",
		},
		{
			name: "unmatched_angle_brackets_50k",
			src:  strings.Repeat("<", 50000),
		},
		{
			name: "angle_brackets_trailing_gt_50k",
			src:  strings.Repeat("<", 50000) + ">",
		},
		{
			name: "bare_autolink_trailing_parens_50k",
			src:  "https://example.com/" + strings.Repeat(")", 50000),
		},
		{
			name: "bare_autolink_c1_ctrl_10k",
			src:  strings.Repeat("www.(", 10000) + "\u0080",
		},
		{
			name: "unmatched_star_emphasis_30k",
			src:  strings.Repeat("*a ", 30000),
		},
		{
			name: "unmatched_underscore_emphasis_30k",
			src:  strings.Repeat("_a ", 30000),
		},
		{
			name: "unmatched_strikethrough_30k",
			src:  strings.Repeat("~~a ", 30000),
		},
		{
			name: "unmatched_triple_star_30k",
			src:  strings.Repeat("***a ", 30000),
		},
		{
			name: "unmatched_long_backtick_runs_65",
			src:  "x " + strings.Repeat(strings.Repeat("`", 65)+" ", 500),
		},
		{
			name: "table_5000_cols_x_5000_rows",
			src:  strings.Repeat("a|", 5000) + "\n" + strings.Repeat("-|", 5000) + "\n" + strings.Repeat("|\n", 5000),
		},
		{
			name: "table_128_cols_x_5000_rows",
			src:  strings.Repeat("a|", 128) + "\n" + strings.Repeat("-|", 128) + "\n" + strings.Repeat("|\n", 5000),
		},
		{
			name: "backtick_in_link_title_10k",
			src:  strings.Repeat("*[a](u \"`\") ", 10000),
		},
		{
			name: "backtick_in_link_title_bracket_10k",
			src:  strings.Repeat("[x [a](u \"`\") ", 10000),
		},
	}

	for _, tc := range mdCases {
		t.Run("md/"+tc.name, func(t *testing.T) {
			start := time.Now()
			out := matrix.RenderString(
				matrix.Markdown(matrix.MarkdownProps{Content: tc.src}),
				matrix.WithWindowSize(80, 24),
				matrix.WithColorProfile(matrix.ProfilePlain),
			)
			dur := time.Since(start)
			t.Logf("%s: %v (out=%d bytes)", tc.name, dur, len(out))
			if dur > 10*time.Second {
				t.Fatalf("%s took %v (expected linear time)", tc.name, dur)
			}
		})
	}

	highlightCases := []struct {
		name string
		lang string
		code string
	}{
		{
			name: "markdown_brackets_30k",
			lang: "markdown",
			code: strings.Repeat("[", 30000) + "]",
		},
		{
			name: "rust_unclosed_unicode_escape_20k",
			lang: "rust",
			code: strings.Repeat("'\\u{", 20000),
		},
		{
			name: "toml_dashes_50k",
			lang: "toml",
			code: strings.Repeat("-", 50000),
		},
		{
			name: "toml_inline_table_dashes_50k",
			lang: "toml",
			code: "x = {" + strings.Repeat("-", 50000),
		},
	}

	for _, tc := range highlightCases {
		t.Run("highlight/"+tc.name, func(t *testing.T) {
			start := time.Now()
			lines := matrix.Highlight(tc.code, tc.lang, th)
			dur := time.Since(start)
			assertLossless(t, tc.code, lines)
			t.Logf("%s: %v", tc.name, dur)
			if dur > 2*time.Second {
				t.Fatalf("%s took %v (want <= 2s)", tc.name, dur)
			}
		})
	}
}

func TestHighlightYAMLSequenceBlockScalars(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		"steps:",
		"  - run: |",
		"      echo hi",
		"    env:",
		"      FOO: bar",
		"nested:",
		"  - - |",
		"      deep scalar",
		"    - next_item",
		"explicit:",
		"  - run: |2",
		"      echo two",
		"    after: 42",
		"plain_cmd:",
		"  cmd: echo - |",
		"  next_key: true",
	}, "\n")
	lines := matrix.Highlight(code, "yaml", th)
	assertLossless(t, code, lines)

	// Block scalar content lines are highlighted as strings.
	for _, li := range []int{2, 7, 11} {
		if len(lines[li]) != 1 || lines[li][0].Style.FG != th.Success {
			t.Fatalf("line %d (%q): expected block scalar content as string, got %+v", li, joinLineSpans(lines[li]), lines[li])
		}
	}

	// Sibling mapping key `env:` at col 4 terminates `  - run: |`.
	envSp, ok := findExactSpan(lines[3:4], "env")
	if !ok || envSp.Style.FG != th.Primary || !envSp.Style.Attrs.Has(matrix.AttrBold) {
		t.Fatalf("line 3: expected sibling key 'env' as bold key, got %+v", lines[3])
	}
	fooSp, ok := findExactSpan(lines[4:5], "FOO")
	if !ok || fooSp.Style.FG != th.Primary || !fooSp.Style.Attrs.Has(matrix.AttrBold) {
		t.Fatalf("line 4: expected nested key 'FOO' as bold key, got %+v", lines[4])
	}

	// Sibling sequence item `    - next_item` at col 4 terminates `  - - |`.
	dashSp, ok := findExactSpan(lines[8:9], "-")
	if !ok || dashSp.Style.FG != th.Secondary {
		t.Fatalf("line 8: expected sibling sequence dash '-' as keyword, got %+v", lines[8])
	}

	// Sibling key `after: 42` at col 4 terminates `  - run: |2`.
	afterSp, ok := findExactSpan(lines[12:13], "after")
	if !ok || afterSp.Style.FG != th.Primary {
		t.Fatalf("line 12: expected 'after' as key, got %+v", lines[12])
	}
	numSp, ok := findExactSpan(lines[12:13], "42")
	if !ok || numSp.Style.FG != th.Warning {
		t.Fatalf("line 12: expected '42' as number, got %+v", lines[12])
	}

	// `cmd: echo - |` must not enter block scalar mode; `next_key` remains a key.
	nextKeySp, ok := findExactSpan(lines[15:16], "next_key")
	if !ok || nextKeySp.Style.FG != th.Primary {
		t.Fatalf("line 15: expected 'next_key' as key after 'cmd: echo - |', got %+v", lines[15])
	}
}

func TestHighlightRustMultiLineAttrAndNotEqual(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	t.Run("multi-line raw string inside attribute", func(t *testing.T) {
		code := strings.Join([]string{
			`#[doc = r#"`,
			`]`,
			`"#]`,
			`pub fn f() {}`,
		}, "\n")
		lines := matrix.Highlight(code, "rust", th)
		assertLossless(t, code, lines)

		for li := 0; li < 3; li++ {
			if len(lines[li]) != 1 || lines[li][0].Style.FG != th.Error {
				t.Fatalf("line %d (%q): expected entire line inside Rust attribute to be decorator, got %+v", li, joinLineSpans(lines[li]), lines[li])
			}
		}
		pubSp, ok := findExactSpan(lines[3:4], "pub")
		if !ok || pubSp.Style.FG != th.Secondary {
			t.Fatalf("line 3: expected 'pub' keyword after multi-line attribute, got %+v", lines[3])
		}
	})

	t.Run("multi-line nested block comment inside attribute", func(t *testing.T) {
		code := strings.Join([]string{
			`#[cfg(all(`,
			`  /* outer /* nested ] */`,
			`  still ] comment */`,
			`  unix`,
			`))]`,
			`pub fn g() {}`,
		}, "\n")
		lines := matrix.Highlight(code, "rust", th)
		assertLossless(t, code, lines)

		for li := 0; li < 5; li++ {
			if len(lines[li]) != 1 || lines[li][0].Style.FG != th.Error {
				t.Fatalf("line %d (%q): expected line inside Rust attribute to be decorator, got %+v", li, joinLineSpans(lines[li]), lines[li])
			}
		}
		pubSp, ok := findExactSpan(lines[5:6], "pub")
		if !ok || pubSp.Style.FG != th.Secondary {
			t.Fatalf("line 5: expected 'pub' keyword after attribute with block comment, got %+v", lines[5])
		}
	})

	t.Run("not-equal operator not highlighted as macro", func(t *testing.T) {
		code := `if a!=b && true!=false { println!("ok"); }`
		lines := matrix.Highlight(code, "rust", th)
		assertLossless(t, code, lines)

		if sp, ok := findExactSpan(lines, "a!"); ok {
			t.Fatalf("a!=b must not tokenize 'a!' as macro: %+v (all=%+v)", sp, lines[0])
		}
		trueSp, ok := findExactSpan(lines, "true")
		if !ok || trueSp.Style.FG != th.Primary {
			t.Fatalf("expected 'true' in true!=false highlighted as builtin, got %+v", lines[0])
		}
		macroSp, ok := findExactSpan(lines, "println!")
		if !ok || macroSp.Style.FG != th.Error {
			t.Fatalf("expected 'println!' still highlighted as macro decorator, got %+v", lines[0])
		}
	})
}

func TestHighlightShellMidWordHash(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`echo foo#bar`,
		`color=#ff0000`,
		`echo foo#bar # trailing comment`,
		`echo ok;#delim comment`,
		`# leading comment`,
	}, "\n")
	lines := matrix.Highlight(code, "sh", th)
	assertLossless(t, code, lines)

	// Mid-word '#' must not become a comment.
	for _, li := range []int{0, 1} {
		for _, sp := range lines[li] {
			if sp.Style.FG == th.FGSecondary && sp.Style.Attrs.Has(matrix.AttrItalic) {
				t.Fatalf("line %d (%q): mid-word '#' must not be highlighted as comment: %+v", li, joinLineSpans(lines[li]), lines[li])
			}
		}
	}

	// Whitespace- or delimiter-preceded '#' and line-leading '#' MUST be comments.
	for _, check := range []struct {
		line int
		want string
	}{
		{2, "# trailing comment"},
		{3, "#delim comment"},
		{4, "# leading comment"},
	} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.want)
		if !ok || sp.Style.FG != th.FGSecondary || !sp.Style.Attrs.Has(matrix.AttrItalic) {
			t.Fatalf("line %d: expected %q as italic comment, got %+v", check.line, check.want, lines[check.line])
		}
	}
}

func TestHighlightTOMLDigitKeys(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`1234 = "value"`,
		`1234.5678 = 99`,
		`-123 = true`,
		`tbl = { 1234 = "a", 5678 = 42 }`,
	}, "\n")
	lines := matrix.Highlight(code, "toml", th)
	assertLossless(t, code, lines)

	for _, check := range []struct {
		line int
		key  string
	}{
		{0, "1234"},
		{1, "1234.5678"},
		{2, "-123"},
		{3, "tbl"},
		{3, "1234"},
		{3, "5678"},
	} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.key)
		if !ok || sp.Style.FG != th.Primary || !sp.Style.Attrs.Has(matrix.AttrBold) {
			t.Fatalf("line %d: expected TOML bare key %q highlighted as bold key, got %+v", check.line, check.key, lines[check.line])
		}
	}

	// Value-side numbers remain numbers.
	for _, check := range []struct {
		line int
		num  string
	}{
		{1, "99"},
		{3, "42"},
	} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.num)
		if !ok || sp.Style.FG != th.Warning {
			t.Fatalf("line %d: expected value %q highlighted as number, got %+v", check.line, check.num, lines[check.line])
		}
	}
}

func TestHighlightTOMLNegativeNumbersAndDashes(t *testing.T) {
	th := matrix.DefaultDarkTheme()

	code := strings.Join([]string{
		`-123`,
		`x = -123`,
		`arr = [ -1, -2 ]`,
		`tbl = { a = -1, b = -2, c = -inf }`,
		`---`,
	}, "\n")
	lines := matrix.Highlight(code, "toml", th)
	assertLossless(t, code, lines)

	for _, check := range []struct {
		line int
		num  string
	}{
		{0, "-123"},
		{1, "-123"},
		{2, "-1"},
		{2, "-2"},
		{3, "-1"},
		{3, "-2"},
	} {
		sp, ok := findExactSpan(lines[check.line:check.line+1], check.num)
		if !ok || sp.Style.FG != th.Warning {
			t.Fatalf("line %d: expected negative number %q highlighted as number, got %+v", check.line, check.num, lines[check.line])
		}
	}

	infSp, ok := findExactSpan(lines[3:4], "inf")
	if !ok || infSp.Style.FG != th.Secondary || !infSp.Style.Attrs.Has(matrix.AttrBold) {
		t.Fatalf("line 3: expected 'inf' highlighted as keyword, got %+v", lines[3])
	}
	dashSp, ok := findExactSpan(lines[4:5], "---")
	if !ok || dashSp.Style.FG != th.FG {
		t.Fatalf("line 4: expected '---' highlighted as plain, got %+v", lines[4])
	}
}

func TestMarkdownRound2Regressions(t *testing.T) {
	t.Run("blockquote_empty_task_and_lazy_table_reject_trailing_lazy", func(t *testing.T) {
		md := strings.Join([]string{
			"> - [ ]",
			"LazyAfterEmptyTask",
			"",
			"> a | b",
			"--- | ---",
			"LazyAfterTable",
		}, "\n")

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(60, 20))
		vt := matrixtest.NewVT(60, 20)
		vt.Feed(h.Terminal().TakeOutput())

		for _, outside := range []string{"LazyAfterEmptyTask", "LazyAfterTable"} {
			_, y, ok := findVTCell(vt, outside)
			if !ok {
				t.Fatalf("missing %q in rendered output:\n%s", outside, vt.Text())
			}
			if strings.Contains(vt.RowText(y), "┃") {
				t.Fatalf("%q must NOT be inside blockquote, got row %q", outside, vt.RowText(y))
			}
		}
	})

	t.Run("unpaired_backtick_in_link_title_preserves_following_italic_and_link", func(t *testing.T) {
		md := "*unclosed [link](https://example.com \"`\") and *italic* `code`\n\n" +
			"[note [docs](https://example.com \"`\") and [home](https://example.com) `code`"

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(100, 10))
		vt := matrixtest.NewVT(100, 10)
		vt.Feed(h.Terminal().TakeOutput())

		x, y, ok := findVTCell(vt, "italic")
		if !ok {
			t.Fatalf("missing 'italic' in rendered output:\n%s", vt.Text())
		}
		if !vt.At(x, y).Attrs.Has(matrix.AttrItalic) {
			t.Fatalf("expected 'italic' cell at (%d,%d) to have AttrItalic, got %v:\n%s", x, y, vt.At(x, y).Attrs, vt.Text())
		}
		hx, hy, ok := findVTCell(vt, "home")
		if !ok {
			t.Fatalf("missing 'home' in rendered output:\n%s", vt.Text())
		}
		hc := vt.At(hx, hy)
		if hc.Link != "https://example.com" || !hc.Attrs.Has(matrix.AttrUnderline) {
			t.Fatalf("expected 'home' link cell at (%d,%d) to link to https://example.com with underline, got link=%q attrs=%v:\n%s",
				hx, hy, hc.Link, hc.Attrs, vt.Text())
		}
	})
}

func TestMarkdownRound3Regressions(t *testing.T) {
	t.Run("stray_trailing_backtick_preserves_earlier_inline_code", func(t *testing.T) {
		md := "*foo `bar` `\n\n2 *3 using `mul(2, 3)` and stray `"
		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(80, 10))
		vt := matrixtest.NewVT(80, 10)
		vt.Feed(h.Terminal().TakeOutput())

		fx, fy, ok := findVTCell(vt, "foo")
		if !ok {
			t.Fatalf("missing 'foo' in rendered output:\n%s", vt.Text())
		}
		plainFG := vt.At(fx, fy).FG
		plainBG := vt.At(fx, fy).BG

		for _, codeTok := range []string{"bar", "mul(2, 3)"} {
			if strings.Contains(vt.Text(), "`"+codeTok+"`") {
				t.Fatalf("inline code %q must not retain raw backticks:\n%s", codeTok, vt.Text())
			}
			cx, cy, ok := findVTCell(vt, codeTok)
			if !ok {
				t.Fatalf("missing %q in rendered output:\n%s", codeTok, vt.Text())
			}
			cell := vt.At(cx, cy)
			if cell.FG == plainFG && cell.BG == plainBG {
				t.Fatalf("expected %q at (%d,%d) to have inline code styling distinct from plain text (FG=%v BG=%v):\n%s",
					codeTok, cx, cy, cell.FG, cell.BG, vt.Text())
			}
		}
	})

	t.Run("code_span_precedence_and_backtick_in_link_dest", func(t *testing.T) {
		md := "*unclosed [a ` b](https://example.com) and *italic* `code`\n\n" +
			"*unclosed [destlink](https://example.com/`x) and *styled* `snippet`"
		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(100, 10))
		vt := matrixtest.NewVT(100, 10)
		vt.Feed(h.Terminal().TakeOutput())

		px, py, ok := findVTCell(vt, "unclosed")
		if !ok {
			t.Fatalf("missing 'unclosed' in rendered output:\n%s", vt.Text())
		}
		plainFG := vt.At(px, py).FG

		// Paragraph 1: backtick in [a ` b] pairs with ` before code (CommonMark §6.1/§6.5).
		cx, cy, ok := findVTCell(vt, "b](https://example.com) and *italic*")
		if !ok {
			t.Fatalf("missing CommonMark code span in rendered output:\n%s", vt.Text())
		}
		if vt.At(cx, cy).FG == plainFG || vt.At(cx, cy).Link != "" {
			t.Fatalf("expected inline code span without link at (%d,%d), got FG=%v Link=%q:\n%s",
				cx, cy, vt.At(cx, cy).FG, vt.At(cx, cy).Link, vt.Text())
		}

		// Paragraph 2: backtick inside link destination invalidates negative delim cache.
		ix, iy, ok := findVTCell(vt, "styled")
		if !ok || !vt.At(ix, iy).Attrs.Has(matrix.AttrItalic) {
			t.Fatalf("expected 'styled' to have AttrItalic:\n%s", vt.Text())
		}
		sx, sy, ok := findVTCell(vt, "snippet")
		if !ok || vt.At(sx, sy).FG == plainFG {
			t.Fatalf("expected 'snippet' to have inline code styling:\n%s", vt.Text())
		}
	})

	t.Run("nested_blockquote_and_list_lazy_table_closing", func(t *testing.T) {
		md := strings.Join([]string{
			"> > a | b",
			"> --- | ---",
			">     indented",
			"OutsideAfterNestedBQ",
			"",
			"> > a | b",
			"> --- | ---",
			"> x | y",
			"InsideOuterBQ",
			"",
			"> - x",
			"> a | b",
			">   --- | ---",
			">     code",
			"OutsideAfterListTable",
		}, "\n")

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(70, 35))
		vt := matrixtest.NewVT(70, 35)
		vt.Feed(h.Terminal().TakeOutput())

		for _, outside := range []string{"OutsideAfterNestedBQ", "OutsideAfterListTable"} {
			_, y, ok := findVTCell(vt, outside)
			if !ok {
				t.Fatalf("missing %q in rendered output:\n%s", outside, vt.Text())
			}
			if strings.Contains(vt.RowText(y), "┃") {
				t.Fatalf("%q must NOT be inside blockquote, got row %q", outside, vt.RowText(y))
			}
		}

		_, iy, ok := findVTCell(vt, "x | y InsideOuterBQ")
		if !ok {
			t.Fatalf("expected 'x | y InsideOuterBQ' joined inside outer blockquote:\n%s", vt.Text())
		}
		if !strings.Contains(vt.RowText(iy), "┃") {
			t.Fatalf("expected 'x | y InsideOuterBQ' to remain inside outer blockquote, got row %q", vt.RowText(iy))
		}
	})

	t.Run("tab_indented_table_header_and_delimiter_not_tables", func(t *testing.T) {
		md := strings.Join([]string{
			"> \ta | b",
			"> --- | ---",
			"> x | y",
			"lazy",
			"",
			"\ta | b",
			"--- | ---",
			"x | y",
			"",
			"a | b",
			"\t--- | ---",
		}, "\n")

		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(70, 26))
		vt := matrixtest.NewVT(70, 26)
		vt.Feed(h.Terminal().TakeOutput())
		screen := vt.Text()

		if strings.Contains(screen, "╭") || strings.Contains(screen, "╰") {
			t.Fatalf("tab-indented table header/delimiter must not render a GFM table:\n%s", screen)
		}
		_, qy, ok := findVTCell(vt, "--- | --- x | y lazy")
		if !ok {
			t.Fatalf("expected quoted paragraph with lazy continuation '--- | --- x | y lazy':\n%s", screen)
		}
		if !strings.Contains(vt.RowText(qy), "┃") {
			t.Fatalf("expected '--- | --- x | y lazy' inside blockquote, got row %q", vt.RowText(qy))
		}
		if _, _, ok := findVTCell(vt, "a | b --- | ---"); !ok {
			t.Fatalf("expected tab-indented delimiter joined as paragraph 'a | b --- | ---':\n%s", screen)
		}
	})
}

func FuzzMarkdown(f *testing.F) {
	seeds := []string{
		"",
		"# Heading\n\nParagraph with **bold**, *italic*, _under_, ***both***, ~~strike~~, and `code`.",
		"> Outer\n> > Inner\nlazy\n> >\noutside",
		"> Foo\n===\n",
		"- [x] Done\n  - Nested\n    - Deep\n1. One\n  - Sub\n2. Two",
		"| A | B |\n| :--- | ---: |\n| `a|b` | c\\|d |\n| e\\\\|f |",
		"```go\nfunc main() { fmt.Println(\"hi\") }\n```",
		"Links: [lbl](https://example.com \"t\") ![alt](img.png) <https://go.dev> www.example.org/(a)",
		strings.Repeat("> ", 10) + "x\nx\n",
		strings.Repeat("- ", 10) + "x\nx\n",
		strings.Repeat("[", 64) + "a](b)",
		strings.Repeat("*a ", 64) + strings.Repeat("~~b ", 64),
		"[bad](https://evil.test/\x1b]52;c;\x07)",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			src = src[:4096]
		}
		_ = matrix.RenderString(
			matrix.Markdown(matrix.MarkdownProps{
				Content: src,
				BaseURL: "https://matrix.dev/v1/",
			}),
			matrix.WithWindowSize(80, 0),
			matrix.WithColorProfile(matrix.ProfileTrueColor),
		)
	})
}

func FuzzSyntaxHighlight(f *testing.F) {
	langs := []string{
		"go", "rust", "typescript", "javascript", "python",
		"c", "cpp", "shell", "sql", "json",
		"yaml", "toml", "markdown", "diff", "",
	}
	seeds := []struct {
		langIdx uint8
		code    string
	}{
		{0, "package main\n/* c */\nfunc f() string { return `raw` + \"s\" }\n"},
		{1, "#[doc = r#\"\n]\n\"#]\npub fn f<'a>() { if a!=b { println!(\"\\u{1f600}\"); } }\n"},
		{2, "const s = `a ${ { k: \"}\" } } \\`b\\``;\n"},
		{4, "@dec\ndef f():\n    \"\"\"doc\"\"\"\n    return f'x'\n"},
		{7, "# c\necho foo#bar 'C:\\' \"a\\\"b\" ${HOME}\n"},
		{8, "-- c\nSELECT 'it''s' FROM t /* x */\n"},
		{9, "{\"k\": [1, -2.5, true, null]} // c\n"},
		{10, "steps:\n  - run: |\n      echo hi\n    env:\n      K: 1\n"},
		{11, "[pkg]\n1234 = \"v\"\narr = [1, 2]\n\"\"\"multi\nline\"\"\"\n"},
		{12, "# H\n- [link](https://go.dev) `c` **b** [[[[\n"},
		{13, "diff --git a/x b/x\n@@ -1 +1 @@ fn\n-a\n+b\n"},
	}
	for _, s := range seeds {
		f.Add(s.langIdx, s.code)
	}

	th := matrix.DefaultDarkTheme()
	f.Fuzz(func(t *testing.T, langIdx uint8, code string) {
		if len(code) > 4096 {
			code = code[:4096]
		}
		lang := langs[int(langIdx)%len(langs)]
		lines := matrix.Highlight(code, lang, th)
		norm := strings.ReplaceAll(strings.ReplaceAll(code, "\r\n", "\n"), "\r", "\n")
		wantLines := strings.Split(norm, "\n")
		if len(lines) != len(wantLines) {
			t.Fatalf("lang=%q: got %d lines, want %d", lang, len(lines), len(wantLines))
		}
		for i, want := range wantLines {
			if got := joinLineSpans(lines[i]); got != want {
				t.Fatalf("lang=%q line %d: lossless mismatch got %q, want %q", lang, i, got, want)
			}
		}
	})
}

func TestLazyContinuationPreservesIndentedParagraphLines(t *testing.T) {
	cases := []struct {
		name          string
		md            string
		wantText      string
		wantQuoteBars int
		checkNotBold  string
		forbidSubstrs []string
	}{
		{
			name:          "blockquote_indented_list_marker",
			md:            "> foo\n    - bar",
			wantText:      "foo - bar",
			wantQuoteBars: 1,
			forbidSubstrs: []string{"•"},
		},
		{
			name:          "blockquote_indented_atx_heading",
			md:            "> foo\n    # not a heading",
			wantText:      "foo # not a heading",
			wantQuoteBars: 1,
			checkNotBold:  "not a heading",
			forbidSubstrs: []string{"━"},
		},
		{
			name:          "blockquote_indented_nested_quote",
			md:            "> foo\n    > not nested",
			wantText:      "foo > not nested",
			wantQuoteBars: 1,
		},
		{
			name:          "blockquote_indented_code_fence",
			md:            "> foo\n    ```go\nstill lazy",
			wantText:      "foo ```go still lazy",
			wantQuoteBars: 1,
			forbidSubstrs: []string{"1 │ "},
		},
		{
			name:          "quoted_list_indented_atx_heading",
			md:            "> - foo\n    # not a heading",
			wantText:      "• foo # not a heading",
			wantQuoteBars: 1,
			checkNotBold:  "not a heading",
			forbidSubstrs: []string{"━"},
		},
		{
			name:          "ordered_list_indented_atx_heading",
			md:            "100. foo\n    # not a heading",
			wantText:      "100. foo # not a heading",
			wantQuoteBars: 0,
			checkNotBold:  "not a heading",
			forbidSubstrs: []string{"━"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
				Content:         tc.md,
				ShowLineNumbers: true,
			}), matrixtest.WithSize(60, 8))
			vt := matrixtest.NewVT(60, 8)
			vt.Feed(h.Terminal().TakeOutput())
			screen := vt.Text()

			_, y, ok := findVTCell(vt, tc.wantText)
			if !ok {
				t.Fatalf("missing expected continuation text %q in:\n%s", tc.wantText, screen)
			}
			row := vt.RowText(y)
			if gotBars := strings.Count(row, "┃"); gotBars != tc.wantQuoteBars {
				t.Fatalf("row %q has %d quote bar(s), want %d:\n%s", row, gotBars, tc.wantQuoteBars, screen)
			}
			nonEmptyRows := 0
			for r := 0; r < vt.H; r++ {
				if strings.TrimSpace(vt.RowText(r)) != "" {
					nonEmptyRows++
				}
			}
			if nonEmptyRows != 1 {
				t.Fatalf("expected single rendered paragraph row, got %d non-empty rows:\n%s", nonEmptyRows, screen)
			}
			if tc.checkNotBold != "" {
				bx, by, ok := findVTCell(vt, tc.checkNotBold)
				if !ok {
					t.Fatalf("missing %q in:\n%s", tc.checkNotBold, screen)
				}
				if vt.At(bx, by).Attrs.Has(matrix.AttrBold) {
					t.Fatalf("expected %q not to render as bold heading, attrs=%v:\n%s", tc.checkNotBold, vt.At(bx, by).Attrs, screen)
				}
			}
			for _, forbid := range tc.forbidSubstrs {
				if strings.Contains(screen, forbid) {
					t.Fatalf("unexpected %q in rendered output:\n%s", forbid, screen)
				}
			}
		})
	}
}

func TestTabIndentedThematicBreakAndSetextAreNotParsedAsBlocks(t *testing.T) {
	t.Run("tab_indented_thematic_breaks_render_as_indented_code_blocks", func(t *testing.T) {
		cases := []struct {
			name     string
			md       string
			wantCode string
		}{
			{
				name:     "tab_dashes",
				md:       "\t---",
				wantCode: "1 │ ---",
			},
			{
				name:     "space_tab_asterisks",
				md:       " \t***",
				wantCode: "1 │ ***",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
					Content:         tc.md,
					ShowLineNumbers: true,
				}), matrixtest.WithSize(50, 6))
				vt := matrixtest.NewVT(50, 6)
				vt.Feed(h.Terminal().TakeOutput())
				screen := vt.Text()

				if _, _, ok := findVTCell(vt, tc.wantCode); !ok {
					t.Fatalf("expected indented code block %q, got:\n%s", tc.wantCode, screen)
				}
				if strings.Contains(screen, "────────") {
					t.Fatalf("tab-indented %q must not render as thematic break divider:\n%s", tc.md, screen)
				}
			})
		}
	})

	t.Run("tab_indented_setext_underlines_render_as_paragraphs", func(t *testing.T) {
		cases := []struct {
			name     string
			md       string
			wantText string
		}{
			{
				name:     "tab_equals",
				md:       "Hello\n\t===",
				wantText: "Hello ===",
			},
			{
				name:     "tab_dashes",
				md:       "Hello\n\t---",
				wantText: "Hello ---",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{
					Content: tc.md,
				}), matrixtest.WithSize(50, 6))
				vt := matrixtest.NewVT(50, 6)
				vt.Feed(h.Terminal().TakeOutput())
				screen := vt.Text()

				hx, hy, ok := findVTCell(vt, tc.wantText)
				if !ok {
					t.Fatalf("expected paragraph text %q, got:\n%s", tc.wantText, screen)
				}
				if vt.At(hx, hy).Attrs.Has(matrix.AttrBold) {
					t.Fatalf("expected %q to render as plain paragraph (not bold Setext heading), attrs=%v:\n%s",
						tc.wantText, vt.At(hx, hy).Attrs, screen)
				}
				if strings.Contains(screen, "━") || strings.Contains(screen, "─") {
					t.Fatalf("tab-indented underline in %q must not render a Setext heading rule:\n%s", tc.md, screen)
				}
			})
		}
	})
}

func TestMarkdownTableSafetyCapsAndCacheEdgeCases(t *testing.T) {
	t.Run("over_max_cols_falls_back_to_paragraph", func(t *testing.T) {
		cols := 129
		src := strings.Repeat("a|", cols) + "\n" + strings.Repeat("-|", cols) + "\n" + strings.Repeat("v|", cols)
		plain := matrix.RenderString(
			matrix.Markdown(matrix.MarkdownProps{Content: src}),
			matrix.WithWindowSize(80, 12),
			matrix.WithColorProfile(matrix.ProfilePlain),
		)
		if strings.Contains(plain, "╭") || strings.Contains(plain, "╰") {
			t.Fatalf("expected >128 column table to fall back to paragraph without table borders:\n%s", plain)
		}
	})

	t.Run("cell_budget_caps_table_body_rows_to_trailing_paragraph", func(t *testing.T) {
		// 128 cols * (77 body rows + 1 header row) = 9,984 <= 10,000; row 78+ overflows to paragraph.
		cols := 128
		hdr := strings.Repeat("h|", cols)
		sep := strings.Repeat("-|", cols)
		row := strings.Repeat("x|", cols) + "\n"
		src := hdr + "\n" + sep + "\n" + strings.Repeat(row, 77) + "OVERFLOW_MARKER|" + strings.Repeat("y|", cols-1)
		plain := matrix.RenderString(
			matrix.Markdown(matrix.MarkdownProps{Content: src}),
			matrix.WithWindowSize(80, 0),
			matrix.WithColorProfile(matrix.ProfilePlain),
		)
		tableEnd := strings.LastIndex(plain, "╰")
		markerIdx := strings.Index(plain, "OVERFLOW_MARKER")
		if tableEnd < 0 || markerIdx < 0 || markerIdx < tableEnd {
			t.Fatalf("expected OVERFLOW_MARKER after capped table end (tableEnd=%d markerIdx=%d)", tableEnd, markerIdx)
		}
	})

	t.Run("image_and_autolinks_with_backtick_preserve_following_inline", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
			link bool
		}{
			{
				name: "image_title_emphasis",
				src:  "*unclosed ![img](https://example.com \"`\") and *italic* `code`",
				want: "italic",
			},
			{
				name: "angle_autolink_emphasis",
				src:  "*unclosed <https://example.com/`> and *italic* `code`",
				want: "italic",
			},
			{
				name: "bare_autolink_emphasis",
				src:  "*unclosed https://example.com/`a and *italic* `code`",
				want: "italic",
			},
			{
				name: "angle_autolink_link",
				src:  "[note <https://example.com/`> and [home](https://example.com) `code`",
				want: "home",
				link: true,
			},
			{
				name: "bare_autolink_link",
				src:  "[note https://example.com/`a and [home](https://example.com) `code`",
				want: "home",
				link: true,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: tc.src}), matrixtest.WithSize(100, 6))
				vt := matrixtest.NewVT(100, 6)
				vt.Feed(h.Terminal().TakeOutput())
				x, y, ok := findVTCell(vt, tc.want)
				if !ok {
					t.Fatalf("missing %q in rendered output:\n%s", tc.want, vt.Text())
				}
				c := vt.At(x, y)
				if tc.link {
					if c.Link != "https://example.com" || !c.Attrs.Has(matrix.AttrUnderline) {
						t.Fatalf("expected %q to link to https://example.com with underline, got link=%q attrs=%v", tc.want, c.Link, c.Attrs)
					}
				} else if !c.Attrs.Has(matrix.AttrItalic) {
					t.Fatalf("expected %q to have AttrItalic, got attrs=%v", tc.want, c.Attrs)
				}
			})
		}
	})

	t.Run("long_65_backticks_and_many_code_label_links", func(t *testing.T) {
		ticks65 := strings.Repeat("`", 65)
		prefix := strings.Repeat("[`fn`](https://example.com) ", 10)
		md := "*foo " + ticks65 + "bar65" + ticks65 + " " + ticks65 + "\n\n" +
			prefix + "*unclosed [link](https://example.com \"`\") and *italicized* `codespan`"
		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(100, 12))
		vt := matrixtest.NewVT(100, 12)
		vt.Feed(h.Terminal().TakeOutput())

		px, py, ok := findVTCell(vt, "*foo")
		if !ok {
			t.Fatalf("missing '*foo':\n%s", vt.Text())
		}
		plainFG := vt.At(px, py).FG

		for _, tok := range []string{"bar65", "codespan"} {
			cx, cy, ok := findVTCell(vt, tok)
			if !ok {
				t.Fatalf("missing %q:\n%s", tok, vt.Text())
			}
			if vt.At(cx, cy).FG == plainFG {
				t.Fatalf("expected %q to have inline code styling distinct from plain text:\n%s", tok, vt.Text())
			}
		}
		ix, iy, ok := findVTCell(vt, "italicized")
		if !ok || !vt.At(ix, iy).Attrs.Has(matrix.AttrItalic) {
			t.Fatalf("expected 'italicized' to have AttrItalic:\n%s", vt.Text())
		}
	})

	t.Run("quoted_task_fenced_code_and_list_marker_table_edge_cases", func(t *testing.T) {
		md := strings.Join([]string{
			"> - [ ] ```go",
			">   x",
			"OutsideFencedTask",
			"",
			"> - [ ] ```go",
			"> x",
			"InsideAfterUnindented",
			"",
			"- [ ]",
			"OutsideTopTask",
			"",
			"> - [ ] open",
			"InsideQuotedTask",
			"",
			"> - a | b",
			"> --- | ---",
			"> x | y",
			"OutsideListTable",
		}, "\n")
		h := matrixtest.Render(t, matrix.Markdown(matrix.MarkdownProps{Content: md}), matrixtest.WithSize(70, 36))
		vt := matrixtest.NewVT(70, 36)
		vt.Feed(h.Terminal().TakeOutput())

		for _, outside := range []string{"OutsideFencedTask", "OutsideListTable"} {
			_, y, ok := findVTCell(vt, outside)
			if !ok {
				t.Fatalf("missing %q:\n%s", outside, vt.Text())
			}
			if strings.Contains(vt.RowText(y), "┃") {
				t.Fatalf("%q must NOT be inside blockquote, got row %q", outside, vt.RowText(y))
			}
		}
		if x, _, ok := findVTCell(vt, "OutsideTopTask"); !ok || x != 0 {
			t.Fatalf("expected OutsideTopTask outside list at x=0, got x=%d ok=%v\n%s", x, ok, vt.Text())
		}
		for _, inside := range []string{"x InsideAfterUnindented", "open InsideQuotedTask"} {
			_, y, ok := findVTCell(vt, inside)
			if !ok || !strings.Contains(vt.RowText(y), "┃") {
				t.Fatalf("expected %q inside blockquote:\n%s", inside, vt.Text())
			}
		}
	})

	t.Run("distinct_backtick_run_lengths_linear_time", func(t *testing.T) {
		const distinctRuns = 400
		var sb strings.Builder
		for k := 1; k <= distinctRuns; k++ {
			sb.WriteString(strings.Repeat("`", k))
			sb.WriteByte(' ')
		}
		sb.WriteString(strings.Repeat("a", 50_000))
		payload := sb.String()

		for _, tc := range []struct {
			name string
			src  string
		}{
			{"paragraph", payload},
			{"table", "| " + payload + " |\n| --- |"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				start := time.Now()
				out := matrix.RenderString(
					matrix.Markdown(matrix.MarkdownProps{Content: tc.src}),
					matrix.WithWindowSize(80, 24),
					matrix.WithColorProfile(matrix.ProfilePlain),
				)
				dur := time.Since(start)
				if len(out) == 0 {
					t.Fatalf("expected non-empty output")
				}
				if dur > 10*time.Second {
					t.Fatalf("%s took %v (expected linear time)", tc.name, dur)
				}
			})
		}
	})
}
