package matrix_test

import (
	"strings"
	"testing"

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
		{"go.mod", "toml"},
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

func TestSyntaxHighlightLanguages(t *testing.T) {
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
			lines := matrix.SyntaxHighlight(tc.code, tc.lang, th)
			rawLines := strings.Split(tc.code, "\n")
			if len(lines) != len(rawLines) {
				t.Fatalf("got %d highlighted lines, want %d", len(lines), len(rawLines))
			}
			for i, wantLine := range rawLines {
				if got := joinLineSpans(lines[i]); got != wantLine {
					t.Fatalf("line %d lossless roundtrip mismatch: got %q, want %q", i, got, wantLine)
				}
			}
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

func TestSyntaxHighlightDarkAndLightThemes(t *testing.T) {
	code := "func main() {\n\t/* block\n\t   comment */\n\treturn \"ok\"\n}"
	dark := matrix.DefaultDarkTheme()
	light := matrix.DefaultLightTheme()

	darkLines := matrix.SyntaxHighlight(code, "go", dark)
	lightLines := matrix.SyntaxHighlight(code, "go", light)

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
	zeroLines := matrix.SyntaxHighlight("x := 1", "go", matrix.Theme{})
	numSp, ok := findSpan(zeroLines, "1")
	if !ok || !numSp.Style.FG.IsSet() {
		t.Fatalf("expected zero Theme to produce set foreground color, got %+v", numSp)
	}
}

func TestCodeBlockStandalone(t *testing.T) {
	el := matrix.CodeBlock("package main\nfunc main() {}\n", "go")
	out := matrix.RenderString(el, matrix.WithRenderWidth(50), matrix.WithRenderProfile(matrix.ProfileTrueColor))
	for _, want := range []string{"go", "package", "main", "func"} {
		if !strings.Contains(out, want) {
			t.Fatalf("CodeBlock output missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "38;2;") {
		t.Fatalf("expected TrueColor syntax highlighting in CodeBlock output:\n%q", out)
	}

	// Custom border override via optional Style argument.
	bordered := matrix.RenderString(
		matrix.CodeBlock("x = 42", "python", matrix.NewStyle().WithBorder(matrix.BorderSingle)),
		matrix.WithRenderWidth(30),
		matrix.WithRenderProfile(matrix.ProfilePlain),
	)
	if !strings.Contains(bordered, "┌") || !strings.Contains(bordered, "x = 42") {
		t.Fatalf("expected custom BorderSingle around CodeBlock:\n%s", bordered)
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

	// Verify alignment inside column cell bounds (Left near left divider, Center near midpoint, Right near right border).
	midX, midY, ok := findVTCell(vt, "mid")
	if !ok {
		t.Fatalf("missing 'mid' cell:\n%s", screen)
	}
	rowStr := vt.RowText(midY)
	// Row layout: │ col0 │ col1 │ col2 │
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

	// Column 0 ("a|b") is left-aligned (2 cells from left border: border + 1 pad).
	abX, _, _ := findVTCell(vt, "a|b")
	if abX != bars[0]+2 {
		t.Fatalf("expected left-aligned cell at x=%d, got %d in %q", bars[0]+2, abX, rowStr)
	}

	// Column 1 ("mid") is centered between bars[1] and bars[2].
	col1Center := (bars[1] + 1 + bars[2]) / 2
	midCenter := midX + 1
	if midCenter < col1Center-2 || midCenter > col1Center+2 {
		t.Fatalf("expected centered cell near x=%d, got center=%d (bars=%v) in %q", col1Center, midCenter, bars, rowStr)
	}

	// Column 2 ("42") is right-aligned (ending 2 cells before right border: 1 pad + border).
	nX, _, _ := findVTCell(vt, "42")
	if nX+2 != bars[3]-1 {
		t.Fatalf("expected right-aligned '42' ending at x=%d, got end=%d in %q", bars[3]-1, nX+2, rowStr)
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
	// Verify half-block rendered cells carry the framebuffer RGB color between "Before" and "After".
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

	// Live toggle from Dark to Light theme!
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
		matrix.WithRenderWidth(60),
		matrix.WithRenderTheme(matrix.DefaultLightTheme()),
		matrix.WithRenderProfile(matrix.ProfileTrueColor),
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
		matrix.WithRenderWidth(60),
		matrix.WithRenderProfile(matrix.ProfilePlain),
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
