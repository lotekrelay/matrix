package diff

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/ansi"
)

const (
	maxLineEdits = 1024 // Most edits to look for the shortest way to make, for lines,
	maxWordEdits = 256  // and for words.
)

// Range is a part of a text, by its bytes.
type Range struct {
	Start int // First byte.
	End   int // Byte after the last.
}

// Compare returns the changes from one text to another, without a name. Around each change it keeps context lines that
// are in both texts, or all of them if context is negative. Changes that are closer to each other share a hunk. Escape
// sequences, and whether there is a line break at the end, make no difference.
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
	i, j := 0, 0 // The lines up to here are done.
	for m := 0; ; {
		// The lines that match from here on, up to the next change.
		same := 0
		for m < len(matches) && matches[m] == [2]int{i + same, j + same} {
			same++
			m++
		}
		atEnd := i+same == len(oldLines) && j+same == len(newLines)
		if atEnd && hunk == nil {
			break // There are no changes.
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

// Words returns the parts of two lines that are not in the other one, by whole words.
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

// splitWords splits s into words, runs of spaces and tabs, and single other characters.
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
