// Package markdown renders CommonMark and GitHub Flavored Markdown into native
// Matrix components, with built-in syntax highlighting across common languages.
//
// Use [View] for full Markdown documents (headings, paragraphs with inline
// formatting and OSC 8 hyperlinks, blockquotes, nested and task lists, dividers,
// GFM tables, fenced code blocks, and images). Use [CodeBlock] for standalone
// highlighted code panels, and [Highlight] / [DetectLanguage] to tokenize
// source code directly into styled [matrix.Span] lines.
package markdown
