// Package diff parses unified diffs and computes line-level and word-level differences between two texts.
//
// [Parse] reads an existing unified diff and [Compare] computes one from two strings. Both produce [File]
// values whose hunks can be rendered sequentially or side by side with [Hunk.Rows], with intra-line
// changes from [Hunk.Words].
package diff

import (
	"strconv"
)

// Op identifies the change operation applied to a diff line.
type Op uint8

// Line change operations.
const (
	Keep   Op = iota // Line is unchanged in both texts.
	Delete           // Line appears only in the old text.
	Insert           // Line appears only in the new text.
)

// Line represents a single line within a [Hunk].
type Line struct {
	Op        Op
	Old       int    // 1-based line number in the old text, or 0 for inserted lines.
	New       int    // 1-based line number in the new text, or 0 for deleted lines.
	Text      string // Line contents without a trailing line break.
	NoNewline bool   // File ends on this line without a trailing newline (not set by [Compare]).
}

// Hunk holds a contiguous group of changed lines and their surrounding context.
// Within each change run, deleted lines precede inserted lines.
type Hunk struct {
	OldStart int    // 1-based starting line in the old text (or the preceding line if OldCount is 0).
	OldCount int    // Number of old-text lines in the hunk.
	NewStart int    // 1-based starting line in the new text (or the preceding line if NewCount is 0).
	NewCount int    // Number of new-text lines in the hunk.
	Section  string // Optional hunk header context, such as an enclosing function signature.
	Lines    []Line
	Added    int // Number of inserted lines.
	Deleted  int // Number of deleted lines.
}

// File describes the changes to a single file.
type File struct {
	OldName string // Original path, or empty for newly added or unnamed files.
	NewName string // Updated path, or empty for deleted or unnamed files.
	Binary  bool   // Reports whether the file is binary (and therefore has no hunks).
	Hunks   []Hunk // Hunks in file order; empty for metadata-only or binary changes.
	Added   int    // Total inserted lines across all hunks.
	Deleted int    // Total deleted lines across all hunks.
}

// Name returns the file's new path, or its old path if the file was deleted.
func (f *File) Name() string {
	if f.NewName != "" {
		return f.NewName
	}
	return f.OldName
}

// Renamed reports whether the file was moved to a different path.
func (f *File) Renamed() bool {
	return f.OldName != "" && f.NewName != "" && f.OldName != f.NewName
}

// MaxLine returns the highest old and new line numbers across all hunks,
// useful for sizing line-number gutters.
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

// Header formats the unified diff header line for h, such as "@@ -1,4 +1,5 @@ func main() {".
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

// Row pairs old and new line indexes within a [Hunk] for side-by-side display.
// An index of -1 indicates a blank gap on that side.
type Row struct {
	Old int // Index into Hunk.Lines for the old text, or -1.
	New int // Index into Hunk.Lines for the new text, or -1.
}

// Rows pairs the hunk's lines for side-by-side display. Unchanged lines appear in both columns,
// and deleted lines are aligned next to the inserted lines in the same change run.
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

// Words computes intra-line diff ranges for each line in h, indexed parallel to h.Lines.
// Paired deleted and inserted lines receive the byte ranges unique to each side; all other entries are nil.
func (h *Hunk) Words() [][]Range {
	words := make([][]Range, len(h.Lines))
	h.eachChange(func(start, inserted, end int) {
		for i := range min(inserted-start, end-inserted) {
			words[start+i], words[inserted+i] = Words(h.Lines[start+i].Text, h.Lines[inserted+i].Text)
		}
	})
	return words
}

// eachChange invokes f for each contiguous delete/insert run with the start index,
// the first inserted index, and the exclusive end index. For a Keep line at i, it calls f(i, i, i).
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
