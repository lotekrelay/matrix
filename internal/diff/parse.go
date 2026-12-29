package diff

import (
	"math"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/internal/ansi"
)

// Parse decodes a unified diff (such as diff -u or git diff output), stripping ANSI color codes.
// Surrounding text such as commit messages is ignored. Hunks with no preceding file header are
// grouped into an unnamed [File], and hunks may contain more or fewer lines than declared in their headers.
func Parse(patch string) []File {
	p := parser{lines: strings.Split(ansi.StripLines(strings.ReplaceAll(patch, "\r\n", "\n")), "\n")}
	if last := len(p.lines) - 1; p.lines[last] == "" {
		p.lines = p.lines[:last]
	}
	for p.next < len(p.lines) {
		if !p.readHunk() {
			p.readHeader()
			p.next++
		}
	}
	p.endFile()
	return p.files
}

type parser struct {
	lines []string
	next  int
	files []File
	file  *File
	isGit bool // Current file started with a git diff header.
}

func (p *parser) startFile() {
	p.endFile()
	p.file, p.isGit = &File{}, false
}

func (p *parser) endFile() {
	if p.file != nil {
		p.file.OldName, p.file.NewName = trimPrefixes(p.file.OldName, p.file.NewName)
		p.files = append(p.files, *p.file)
		p.file = nil
	}
}

// readHeader parses a single non-hunk header line at p.next.
func (p *parser) readHeader() {
	line := p.lines[p.next]
	if names, ok := strings.CutPrefix(line, "diff --git "); ok {
		p.startFile()
		p.isGit = true
		p.file.OldName, p.file.NewName = splitNames(names)
		return
	}
	if isCombined(line) {
		p.startFile()
		p.isGit = true
		_, name, _ := strings.Cut(line[len("diff --"):], " ")
		p.file.OldName, p.file.NewName = unquote(name), unquote(name)
		return
	}
	if p.isFileHeader() {
		if p.file == nil || !p.isGit || len(p.file.Hunks) > 0 {
			p.startFile()
		}
		p.file.OldName, p.file.NewName = parseName(line[4:]), parseName(p.lines[p.next+1][4:])
		p.next++
		return
	}
	if p.file == nil || len(p.file.Hunks) > 0 {
		if strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(line, " differ") {
			p.startFile()
			p.file.Binary = true
			names := strings.TrimSuffix(strings.TrimPrefix(line, "Binary files "), " differ")
			if old, new, ok := strings.Cut(names, " and "); ok {
				p.file.OldName, p.file.NewName = parseName(old), parseName(new)
			}
		}
		return
	}
	if !p.isGit {
		return
	}
	switch {
	case strings.HasPrefix(line, "new file mode "):
		p.file.OldName = ""
	case strings.HasPrefix(line, "deleted file mode "):
		p.file.NewName = ""
	case strings.HasPrefix(line, "Binary files "), line == "GIT binary patch":
		p.file.Binary = true
	}
	for _, prefix := range [...]string{"rename from ", "copy from "} {
		if name, ok := strings.CutPrefix(line, prefix); ok {
			p.file.OldName = "a/" + unquote(name)
		}
	}
	for _, prefix := range [...]string{"rename to ", "copy to "} {
		if name, ok := strings.CutPrefix(line, prefix); ok {
			p.file.NewName = "b/" + unquote(name)
		}
	}
}

// isCombined reports whether line starts a git combined merge diff header.
// Combined diffs reference multiple parents, so their hunks are not parsed.
func isCombined(line string) bool {
	return strings.HasPrefix(line, "diff --cc ") || strings.HasPrefix(line, "diff --combined ")
}

// isFileHeader reports whether p.next starts a "--- " / "+++ " file header pair.
func (p *parser) isFileHeader() bool {
	return p.next+1 < len(p.lines) && strings.HasPrefix(p.lines[p.next], "--- ") &&
		strings.HasPrefix(p.lines[p.next+1], "+++ ")
}

// readHunk parses a hunk starting at p.next, returning false if the line is not a hunk header.
func (p *parser) readHunk() bool {
	hunk, ok := parseHunkHeader(p.lines[p.next])
	if !ok {
		return false
	}
	p.next++
	wantOld, wantNew := hunk.OldCount, hunk.NewCount
	hunk.OldCount, hunk.NewCount = 0, 0
	old, new := max(1, hunk.OldStart), max(1, hunk.NewStart)
	for ; p.next < len(p.lines); p.next++ {
		text := p.lines[p.next]
		isFull := hunk.OldCount >= wantOld && hunk.NewCount >= wantNew
		if text == "" {
			if isFull {
				break
			}
			text = " " // Treat stripped empty lines as blank context lines.
		}
		line := Line{Text: text[1:]}
		switch text[0] {
		case ' ':
			line.Op, line.Old, line.New = Keep, old, new
			old++
			new++
		case '-':
			// Distinguish a deleted line from a git email signature ("-- ") or the next file header.
			if isFull && text == "-- " || p.isFileHeader() && (isFull || p.isBeforeHunk()) {
				p.endHunk(hunk)
				return true
			}
			line.Op, line.Old = Delete, old
			old++
		case '+':
			line.Op, line.New = Insert, new
			new++
		case '\\':
			if n := len(hunk.Lines); n > 0 {
				hunk.Lines[n-1].NoNewline = true
			}
			continue
		default:
			p.endHunk(hunk)
			return true
		}
		hunk.add(line)
	}
	p.endHunk(hunk)
	return true
}

// isBeforeHunk reports whether a hunk header appears immediately after a two-line file header.
func (p *parser) isBeforeHunk() bool {
	if p.next+2 >= len(p.lines) {
		return false
	}
	_, ok := parseHunkHeader(p.lines[p.next+2])
	return ok
}

func (p *parser) endHunk(h Hunk) {
	if p.file == nil {
		p.startFile()
	}
	p.file.addHunk(h)
}

// parseHunkHeader parses a unified diff hunk header such as "@@ -1,4 +1,5 @@ func main() {".
func parseHunkHeader(line string) (h Hunk, ok bool) {
	rest, ok := strings.CutPrefix(line, "@@ -")
	if !ok {
		return Hunk{}, false
	}
	ranges, section, ok := strings.Cut(rest, " @@")
	if !ok {
		return Hunk{}, false
	}
	old, new, ok := strings.Cut(ranges, " +")
	if !ok {
		return Hunk{}, false
	}
	h.Section = strings.TrimSpace(section)
	var okOld, okNew bool
	h.OldStart, h.OldCount, okOld = parseRange(old)
	h.NewStart, h.NewCount, okNew = parseRange(new)
	return h, okOld && okNew
}

func parseRange(s string) (start, count int, ok bool) {
	first, second, hasCount := strings.Cut(s, ",")
	start, err := strconv.Atoi(first)
	if err != nil || start < 0 || start > math.MaxInt32 {
		return 0, 0, false
	}
	if !hasCount {
		return start, 1, true
	}
	count, err = strconv.Atoi(second)
	return start, count, err == nil && count >= 0
}

// parseName extracts the file path from a "--- "/"+++ " header, stripping any trailing timestamp.
// It returns "" for /dev/null.
func parseName(s string) string {
	if !strings.HasPrefix(s, `"`) {
		s, _, _ = strings.Cut(s, "\t")
	}
	if s = unquote(strings.TrimSpace(s)); s == "/dev/null" {
		return ""
	}
	return s
}

// unquote decodes a git C-quoted file path and strips ANSI sequences.
func unquote(s string) string {
	if end := strings.LastIndexByte(s, '"'); end > 0 && s[0] == '"' {
		if name, err := strconv.Unquote(s[:end+1]); err == nil {
			return ansi.Strip(name)
		}
	}
	return s
}

// splitNames splits the two file paths from a "diff --git" header line.
// Unquoted paths with spaces can only be split unambiguously when old and new match;
// rename/copy or "--- "/"+++ " lines override them when present.
func splitNames(s string) (old, new string) {
	if strings.HasPrefix(s, `"`) {
		for i := 1; i < len(s); i++ {
			if s[i] == '\\' {
				i++
			} else if s[i] == '"' {
				return unquote(s[:i+1]), unquote(strings.TrimSpace(s[i+1:]))
			}
		}
		return s, s
	}
	if i := strings.Index(s, ` "`); i >= 0 {
		return s[:i], unquote(s[i+1:])
	}
	if middle := len(s) / 2; len(s)%2 == 1 && s[middle] == ' ' {
		old, new = s[:middle], s[middle+1:]
		if _, after, _ := strings.Cut(old, "/"); old == new || after != "" && strings.HasSuffix(new, "/"+after) {
			return old, new
		}
	}
	old, new, _ = strings.Cut(s, " ")
	return old, new
}

// trimPrefixes strips standard git single-letter path prefixes (a/, b/, i/, w/, etc.)
// when the two sides use distinct prefixes or one side is empty. Matching prefixes on
// both sides are treated as real directory names and preserved.
func trimPrefixes(old, new string) (string, string) {
	const letters = "abciow12"
	isPrefixed := func(s string) bool {
		return len(s) > 2 && s[1] == '/' && strings.IndexByte(letters, s[0]) >= 0
	}
	switch {
	case old == "" && isPrefixed(new):
		return "", new[2:]
	case new == "" && isPrefixed(old):
		return old[2:], ""
	case isPrefixed(old) && isPrefixed(new) && old[0] != new[0]:
		return old[2:], new[2:]
	}
	return old, new
}
