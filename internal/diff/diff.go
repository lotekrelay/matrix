// Package diff reads unified diffs and finds the differences between two texts, by line and within a line.
//
// [Parse] reads a diff and [Compare] makes one. Both give a [File], so either can be shown the same way: its hunks one
// after the other, the lines of each as they are or side by side as [Hunk.Rows], and with what differs within the
// lines from [Hunk.Words].
package diff

import (
	"strconv"
)

// Op is what a change does with a line.
type Op uint8

// Operations on a line.
const (
	Keep   Op = iota // The line is in both texts.
	Delete           // The line is only in the old text.
	Insert           // The line is only in the new text.
)

// Line is a line of a hunk.
type Line struct {
	Op        Op
	Old       int    // Number of the line in the old text, from 1. It is 0 for an inserted line.
	New       int    // Number of the line in the new text, from 1. It is 0 for a deleted line.
	Text      string // The line, without a line break.
	NoNewline bool   // The text ends in this line without a line break. [Compare] does not tell.
}

// Hunk is a part of a text with changes and the lines around them. In a run of changes, the deleted lines go first.
type Hunk struct {
	OldStart int    // Number of the first line in the old text. Without any, it is the number of the line before.
	OldCount int    // Lines that are from the old text.
	NewStart int    // Number of the first line in the new text. Without any, it is the number of the line before.
	NewCount int    // Lines that are from the new text.
	Section  string // What a diff says that the hunk is in, such as the head of a function.
	Lines    []Line
	Added    int // Inserted lines.
	Deleted  int // Deleted lines.
}

// File is the changes to one file.
type File struct {
	OldName string // Name before the changes. It is empty if the file is new, or has no name.
	NewName string // Name after the changes. It is empty if the file is deleted, or has no name.
	Binary  bool   // The file is not text, so there are no hunks.
	Hunks   []Hunk // The changes in order. There are none if only the name or the mode has changed.
	Added   int    // Inserted lines in all hunks.
	Deleted int    // Deleted lines in all hunks.
}

// Name returns the name of the file after the changes, or before them if it is deleted.
func (f *File) Name() string {
	if f.NewName != "" {
		return f.NewName
	}
	return f.OldName
}

// Renamed reports whether the file has another name after the changes.
func (f *File) Renamed() bool {
	return f.OldName != "" && f.NewName != "" && f.OldName != f.NewName
}

// MaxLine returns the highest number of a line in the old and in the new text, to know how much space the numbers take
// up.
func (f *File) MaxLine() (old, new int) {
	for _, h := range f.Hunks {
		old = max(old, h.OldStart+h.OldCount-1)
		new = max(new, h.NewStart+h.NewCount-1)
	}
	return old, new
}

func (f *File) addHunk(h Hunk) {
	f.Hunks = append(f.Hunks, h)
	f.Added += h.Added
	f.Deleted += h.Deleted
}

// Header returns the line that starts the hunk in a unified diff, such as "@@ -1,4 +1,5 @@ func main() {".
func (h *Hunk) Header() string {
	s := "@@ -" + formatRange(h.OldStart, h.OldCount) + " +" + formatRange(h.NewStart, h.NewCount) + " @@"
	if h.Section != "" {
		s += " " + h.Section
	}
	return s
}

func formatRange(start, count int) string {
	if count == 1 {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "," + strconv.Itoa(count)
}

// add appends a line, and counts it.
func (h *Hunk) add(line Line) {
	h.Lines = append(h.Lines, line)
	if line.Op != Insert {
		h.OldCount++
	}
	if line.Op != Delete {
		h.NewCount++
	}
	switch line.Op {
	case Insert:
		h.Added++
	case Delete:
		h.Deleted++
	}
}

// Row is two lines that stand beside each other, as indexes into the lines of a [Hunk]. An index of -1 is a gap.
type Row struct {
	Old int // Line from the old text.
	New int // Line from the new text.
}

// Rows returns the lines of the hunk side by side. A line that is in both texts is in both columns of its row, and the
// deleted lines of a change stand beside the inserted ones.
func (h *Hunk) Rows() []Row {
	rows := make([]Row, 0, len(h.Lines))
	h.eachChange(func(start, inserted, end int) {
		if start == inserted && inserted == end {
			rows = append(rows, Row{start, start})
			return
		}
		for i := range max(inserted-start, end-inserted) {
			row := Row{-1, -1}
			if start+i < inserted {
				row.Old = start + i
			}
			if inserted+i < end {
				row.New = inserted + i
			}
			rows = append(rows, row)
		}
	})
	return rows
}

// Words returns what differs within each line of the hunk, by its index: for a deleted line what is not in the
// inserted line that it stands beside, and the other way around. It is nil for all other lines.
func (h *Hunk) Words() [][]Range {
	words := make([][]Range, len(h.Lines))
	h.eachChange(func(start, inserted, end int) {
		for i := range min(inserted-start, end-inserted) {
			words[start+i], words[inserted+i] = Words(h.Lines[start+i].Text, h.Lines[inserted+i].Text)
		}
	})
	return words
}

// eachChange calls f with the index of the first line, the first inserted line and the line after the last one of each
// run of deleted and inserted lines. For a line that is in both texts, all three are its own index.
func (h *Hunk) eachChange(f func(start, inserted, end int)) {
	for i := 0; i < len(h.Lines); {
		start := i
		if h.Lines[i].Op == Keep {
			f(i, i, i)
			i++
			continue
		}
		for i < len(h.Lines) && h.Lines[i].Op == Delete {
			i++
		}
		inserted := i
		for i < len(h.Lines) && h.Lines[i].Op == Insert {
			i++
		}
		f(start, inserted, i)
	}
}
