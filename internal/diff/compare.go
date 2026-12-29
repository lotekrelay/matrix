package diff

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
)

// Edit distance limits for shortest-edit-script search.
const (
	maxLineEdits = 1024
	maxWordEdits = 256
)

// Range identifies a half-open byte span [Start, End) within a string.
type Range struct {
	Start int // Inclusive start byte offset.
	End   int // Exclusive end byte offset.
}

// Compare computes an unnamed [File] diff from old to new. It retains up to context unchanged
// lines around each change (or all lines if context is negative) and merges adjacent hunks
// whose contexts overlap. ANSI escape sequences and trailing line breaks are ignored.
func Compare(old, new string, context int) File {
	oldLines, newLines := splitLines(old), splitLines(new)
	matches := match(oldLines, newLines, maxLineEdits)

	var file File
	var hunk *Hunk
	flush := func() {
		if hunk != nil {
			file.addHunk(*hunk)
			hunk = nil
		}
	}
	keep := func(i, j, count int) {
		for k := range count {
			hunk.add(Line{Op: Keep, Old: i + k + 1, New: j + k + 1, Text: oldLines[i+k]})
		}
	}
	i, j := 0, 0
	for m := 0; ; {
		same := 0
		for m < len(matches) && matches[m] == [2]int{i + same, j + same} {
			same++
			m++
		}
		atEnd := i+same == len(oldLines) && j+same == len(newLines)
		if atEnd && hunk == nil {
			break
		}
		before, after := same, same
		if context >= 0 {
			before, after = min(context, same), min(context, same)
		}
		if hunk != nil {
			if atEnd {
				keep(i, j, after)
				break
			}
			if before+after < same {
				keep(i, j, after)
				flush()
			} else {
				keep(i, j, same)
			}
		}
		i, j = i+same, j+same
		if hunk == nil {
			hunk = &Hunk{OldStart: i - before + 1, NewStart: j - before + 1}
			keep(i-before, j-before, before)
		}

		nextOld, nextNew := len(oldLines), len(newLines)
		if m < len(matches) {
			nextOld, nextNew = matches[m][0], matches[m][1]
		}
		for ; i < nextOld; i++ {
			hunk.add(Line{Op: Delete, Old: i + 1, Text: oldLines[i]})
		}
		for ; j < nextNew; j++ {
			hunk.add(Line{Op: Insert, New: j + 1, Text: newLines[j]})
		}
	}
	flush()
	for k := range file.Hunks {
		h := &file.Hunks[k]
		if h.OldCount == 0 {
			h.OldStart--
		}
		if h.NewCount == 0 {
			h.NewStart--
		}
	}
	return file
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.Split(strings.TrimSuffix(ansi.StripLines(s), "\n"), "\n")
}

// Words computes word-level diff ranges between old and new, returning the byte ranges
// unique to old (deleted) and unique to new (inserted).
func Words(old, new string) (deleted, inserted []Range) {
	if old == new {
		return nil, nil
	}
	oldWords, newWords := splitWords(old), splitWords(new)
	matches := match(oldWords, newWords, maxWordEdits)
	unmatched := func(words []string, side int) []Range {
		var ranges []Range
		offset, m := 0, 0
		for i, word := range words {
			end := offset + len(word)
			switch {
			case m < len(matches) && matches[m][side] == i:
				m++
			case len(ranges) > 0 && ranges[len(ranges)-1].End == offset:
				ranges[len(ranges)-1].End = end
			default:
				ranges = append(ranges, Range{offset, end})
			}
			offset = end
		}
		return ranges
	}
	return unmatched(oldWords, 0), unmatched(newWords, 1)
}

// splitWords tokenizes s into word runs, horizontal whitespace runs, and individual
// punctuation symbols (including any trailing combining marks).
func splitWords(s string) []string {
	var words []string
	for s != "" {
		r, end := utf8.DecodeRuneInString(s)
		var inSame func(rune) bool
		switch {
		case isBlank(r):
			inSame = isBlank
		case isWordRune(r):
			inSame = isWordRune
		default:
			inSame = unicode.IsMark
		}
		for end < len(s) {
			r, size := utf8.DecodeRuneInString(s[end:])
			if !inSame(r) {
				break
			}
			end += size
		}
		words = append(words, s[:end])
		s = s[end:]
	}
	return words
}

func isBlank(r rune) bool { return r == ' ' || r == '\t' }

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}
