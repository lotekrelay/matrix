package runtime

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/lotekrelay/matrix/event"
)

// maxDropped caps the byte length of pasted text considered for file-drop detection.
const maxDropped = 64 << 10

// droppedFiles parses pasted text as shell-quoted file paths when a terminal
// reports drag-and-drop via paste. Because dropped files are indistinguishable
// from ordinary pasted text, every token must resolve to an existing absolute
// path; otherwise droppedFiles returns nil.
func droppedFiles(text string) (files []event.File) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxDropped || !looksLikePath(text) {
		return nil
	}
	words := []string{text} // Some terminals paste unquoted paths even when they contain spaces.
	if _, err := os.Stat(text); err != nil {
		if words = shellWords(text); len(words) == 0 {
			return nil
		}
	}
	for _, path := range words {
		if address, err := url.Parse(path); err == nil && address.Scheme == "file" {
			path = filepath.FromSlash(address.Path)
		}
		if !filepath.IsAbs(path) {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil
		}
		files = append(files, event.File{Path: path, IsDir: info.IsDir()})
	}
	return files
}

func looksLikePath(text string) bool {
	text = strings.TrimLeft(text, `'"`)
	return strings.HasPrefix(text, "file://") || filepath.IsAbs(text) || strings.HasPrefix(text, `\`) ||
		len(text) > 2 && text[1] == ':'
}

// shellWords splits text using POSIX-like shell quoting rules, returning nil
// if text contains an unterminated quote or trailing escape.
func shellWords(text string) (words []string) {
	var word strings.Builder
	var quote rune
	inside, escaped := false, false
	for _, c := range text {
		switch {
		case escaped:
			word.WriteRune(c)
			escaped = false
		case c == '\\' && quote != '\'' && filepath.Separator != '\\':
			inside, escaped = true, true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteRune(c)
			}
		case c == '\'' || c == '"':
			inside, quote = true, c
		case c == ' ' || c == '\n' || c == '\r' || c == '\t':
			if inside {
				words = append(words, word.String())
				word.Reset()
			}
			inside = false
		default:
			inside = true
			word.WriteRune(c)
		}
	}
	if quote != 0 || escaped {
		return nil
	}
	if inside {
		words = append(words, word.String())
	}
	return words
}
