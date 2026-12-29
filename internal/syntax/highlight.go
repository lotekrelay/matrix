// Package syntax highlights source code by tokenizing lines for a language and styling them with a theme.
package syntax

import (
	"strings"

	"github.com/lotekrelay/matrix/internal/ansi"
	"github.com/lotekrelay/matrix/internal/span"
	"github.com/lotekrelay/matrix/style"
)

// Highlight tokenizes code for language and styles each line using th.
// The language argument may be a language name, alias, extension, or filename.
// ANSI escape sequences are stripped from code, and empty lines produce no spans.
func Highlight[S span.Of](code, language string, th style.Theme) [][]S {
	pal := newPalette(th)
	lines := strings.Split(ansi.StripLines(unixBreaks(code)), "\n")
	out := make([][]S, len(lines))
	for i, tokens := range tokenize(lines, canonicalLanguage(language)) {
		if len(tokens) == 0 {
			continue
		}
		out[i] = make([]S, len(tokens))
		for j, t := range tokens {
			out[i][j] = S{Text: lines[i][t.start:t.end], Ink: pal[t.kind]}
		}
	}
	return out
}

// tokenize lexes lines for language, returning contiguous tokens covering each non-empty line.
func tokenize(lines []string, language string) [][]token {
	switch language {
	case "json":
		return lexJSON(lines)
	case "yaml":
		return lexYAML(lines)
	case "toml":
		return lexTOML(lines)
	case "diff":
		return lexDiff(lines)
	case "markdown":
		return lexMarkdown(lines)
	}
	if spec := langSpecs()[language]; spec != nil {
		return lexCode(lines, spec)
	}
	out := make([][]token, len(lines))
	for i, line := range lines {
		out[i] = whole(line, tokPlain)
	}
	return out
}

func unixBreaks(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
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
	tokStrong
	tokKindCount
)

type palette [tokKindCount]style.Ink

func newPalette(th style.Theme) palette {
	if th.FG == style.NoColor && th.BG == style.NoColor && th.Primary == style.NoColor {
		th = style.NewTheme(style.Seed{})
	}
	return palette{
		tokPlain:     {FG: th.FG},
		tokComment:   {FG: th.FGSecondary, Attrs: style.Italic},
		tokKeyword:   {FG: th.Secondary, Attrs: style.Bold},
		tokType:      {FG: style.Mix(th.Primary, th.Success, 0.45)},
		tokBuiltin:   {FG: th.Primary},
		tokStr:       {FG: th.Success},
		tokNumber:    {FG: th.Warning},
		tokDecorator: {FG: th.Danger},
		tokKey:       {FG: th.Primary, Attrs: style.Bold},
		tokAdded:     {FG: th.Success},
		tokRemoved:   {FG: th.Danger},
		tokHunk:      {FG: th.Primary, Attrs: style.Bold},
		tokHeader:    {FG: th.Secondary, Attrs: style.Bold},
		tokLink:      {FG: th.Primary, Underline: style.UnderlineSingle},
		tokFence:     {FG: th.Secondary, Attrs: style.Bold | style.Dim},
		tokStrong:    {FG: th.Warning, Attrs: style.Bold},
	}
}

// token identifies a [start, end) byte span within a line.
type token struct {
	start, end int
	kind       tokKind
}

// whole returns a single token covering line, or nil if line is empty.
func whole(line string, kind tokKind) []token {
	if line == "" {
		return nil
	}
	return []token{{0, len(line), kind}}
}

// lineBuilder accumulates tokens for a line, merging adjacent tokens of the same kind.
type lineBuilder struct {
	tokens []token
}

func (b *lineBuilder) add(start, end int, kind tokKind) {
	if start >= end {
		return
	}
	if last := len(b.tokens) - 1; last >= 0 && b.tokens[last].kind == kind && b.tokens[last].end == start {
		b.tokens[last].end = end
		return
	}
	b.tokens = append(b.tokens, token{start, end, kind})
}
