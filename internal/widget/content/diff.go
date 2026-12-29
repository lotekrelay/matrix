package content

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/diff"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// DiffViewProps are the props of a component.DiffView.
type DiffViewProps struct {
	widget.Props
	Patch         string
	Old           string
	New           string
	FileName      string
	Split         bool
	SplitMinWidth int
	WordDiff      bool
	Collapsible   bool
	ContextLines  int
	NoGutter      bool
}

const (
	usualContext = 3  // Lines around a change if nothing is said about them.
	splitColumns = 80 // Columns that two texts beside each other need if nothing else is said.
)

// DiffView is component.DiffView.
func DiffView(p DiffViewProps) *element.Element {
	return widget.Render("DiffView", p.Key, renderDiffView, p).Memo()
}

// sheet is what all changes of a view are drawn with. As long as it is the same, those that are the same as well do
// not render again.
type sheet struct {
	th          *style.Theme
	split       bool
	words       bool
	collapsible bool
	numbers     bool
	wrap        style.TextWrap

	added, addedWord     style.Color // Behind inserted lines, and behind what differs in them.
	deleted, deletedWord style.Color
	heading, over        style.Color // Behind the heading of a change, and with the mouse over that.
	gap                  style.Color // Where only the other text has a line.
}

func newSheet(th *style.Theme, p *DiffViewProps, split bool) *sheet {
	paper := paperColor(th, &p.Style)
	on := func(c style.Color, share float64) style.Color { return style.Mix(paper, c, share) }
	return &sheet{
		th: th, split: split, words: p.WordDiff, collapsible: p.Collapsible, numbers: !p.NoGutter,
		wrap:  cmp.Or(p.TextWrap, style.WrapNone),
		added: on(th.Success, 0.14), addedWord: on(th.Success, 0.36),
		deleted: on(th.Danger, 0.14), deletedWord: on(th.Danger, 0.36),
		heading: on(th.Primary, 0.12), over: on(th.Primary, 0.22), gap: on(th.Border, 0.18),
	}
}

func renderDiffView(c *state.Ctx, p DiffViewProps) element.Node {
	th := widget.UseTheme(c)
	files := state.UseMemo(c, func() []diff.File {
		if p.Patch != "" {
			return diff.Parse(p.Patch)
		}
		return []diff.File{diff.Compare(p.Old, p.New, cmp.Or(p.ContextLines, usualContext))}
	}, state.On(p.Patch, p.Old, p.New, p.ContextLines))

	host := state.UseRef[*element.Host](c, nil)
	split := false
	if p.Split {
		least := p.SplitMinWidth
		if least <= 0 {
			least = splitColumns
		}
		screen := state.Use(c, state.Select(app.Viewport, func(s style.Size) bool { return s.W >= least }))
		split = state.Use(c, state.Select(element.WatchLayout(host), func(l element.Layout) bool {
			if l.Bounds.Empty() {
				return screen
			}
			return l.Bounds.W >= least
		}))
	}
	s := state.UseMemo(c, func() *sheet { return newSheet(th, &p, split) },
		state.On(*th, p.Surface, p.BG, split, p.WordDiff, p.Collapsible, p.NoGutter, p.TextWrap))

	named := cmp.Or(p.FileName, p.Label)
	if len(files) > 1 {
		named = ""
	}
	nodes := make([]element.Node, 0, len(files)+1)
	for i := range files {
		nodes = append(nodes, s.file(&files[i], named, widget.SuffixID(p.ID, strconv.Itoa(i))))
	}
	if len(files) == 0 {
		if named != "" {
			nodes = append(nodes, s.title(named, nil))
		}
		nodes = append(nodes, widget.Render("NoChanges", "", renderNoChanges, struct{}{}))
	}

	look := paperStyle(th, p.Surface)
	look.Padding, look.Gap = style.XY(0, widget.Spaced(th, 0, 0, 1)), 1
	props := p.Dress(look)
	props.Ref = state.JoinRefs[*element.Host](p.Ref, host)
	return widget.Host("DiffView", props, nodes...)
}

func renderNoChanges(c *state.Ctx, _ struct{}) element.Node {
	return widget.Text(widget.UseWords(c).NoChanges, style.Style{
		Ink: widget.Quiet(widget.UseTheme(c)), Padding: style.XY(1, 0), TextWrap: style.WrapTruncate,
	})
}

// file returns the changes to a file under its name.
func (s *sheet) file(f *diff.File, named, id string) element.Node {
	name := cmp.Or(named, f.Name())
	nodes := make([]element.Node, 0, len(f.Hunks)+2)
	if name != "" {
		shown := name
		if f.Renamed() && named == "" {
			shown = f.OldName + " → " + f.NewName
		}
		nodes = append(nodes, s.title(shown, f))
	}
	if len(f.Hunks) == 0 && !f.Binary && !f.Renamed() {
		nodes = append(nodes, widget.Render("NoChanges", "", renderNoChanges, struct{}{}))
	}
	old, new := f.MaxLine()
	wide := [2]int{max(digits(old), 2), max(digits(new), 2)}
	seen := make(map[string]int, len(f.Hunks))
	for i := range f.Hunks {
		h := &f.Hunks[i]
		// A change goes by where it is, so that it stays hidden while others come and go.
		header := h.Header()
		key := header
		if n := seen[header]; n > 0 {
			key += strconv.Itoa(n)
		}
		seen[header]++
		nodes = append(nodes, widget.Render("Hunk", key, renderHunk, hunk{
			Hunk: h, sheet: s, language: name, wide: wide, header: header,
			id: widget.SuffixID(id, "hunk-"+strconv.Itoa(i)),
		}).Memo())
	}
	return widget.Host("File", widget.Props{Style: style.Style{
		FlexShrink: style.Off, Gap: style.Cells(widget.Spaced(s.th, 0, 0, 1)),
	}}, nodes...)
}

// title returns the heading of a file, with how many lines have changed in it.
func (s *sheet) title(name string, f *diff.File) element.Node {
	var counts []text.Span
	count := func(sign string, n int, color style.Color) {
		if n > 0 {
			if len(counts) > 0 {
				counts = append(counts, text.Span{Text: " "})
			}
			counts = append(counts, text.Span{
				Text: sign + strconv.Itoa(n), Ink: style.Ink{FG: color, Attrs: style.Bold},
			})
		}
	}
	switch {
	case f == nil:
	case f.Binary:
		counts = []text.Span{{Text: "Bin", Ink: widget.Quiet(s.th)}} // As git has it among its counts.
	default:
		count("+", f.Added, s.th.Success)
		count("-", f.Deleted, s.th.Danger)
	}
	return widget.Host("Heading", widget.Props{Role: "heading", Style: style.Style{
		FlexDirection: style.Row, Gap: 1, Padding: style.XY(1, 0), FlexShrink: style.Off,
	}},
		widget.Text(name, style.Style{
			Ink:      style.Ink{FG: s.th.FGHighlight, Attrs: style.Bold},
			TextWrap: style.WrapTruncate, FlexGrow: 1, MinWidth: style.Zero,
		}),
		widget.RichText(widget.Props{Style: style.Style{
			TextWrap: style.WrapNone, FlexShrink: style.Off, Ornament: style.On,
		}}, counts...))
}

// hunk is the props of a single change.
type hunk struct {
	*diff.Hunk
	sheet    *sheet
	language string
	wide     [2]int // Digits that a line number has at the most, in the old and in the new text.
	header   string
	id       string
}

func renderHunk(c *state.Ctx, h hunk) element.Node {
	s, th := h.sheet, h.sheet.th
	hidden, hide := state.UseState(c, false)
	hidden = hidden && s.collapsible

	p := widget.Props{ID: h.id, Label: h.header, Style: style.Style{
		FlexDirection: style.Row, Gap: 1, Padding: style.XY(1, 0), FlexShrink: style.Off, Ornament: style.On,
		Ink: style.Ink{FG: th.Primary, BG: s.heading},
	}}
	var mark, summary, lines element.Node
	if s.collapsible {
		p.Role, p.Focusable, p.State = "button", true, style.Expanded.If(!hidden)
		p.MouseShape = style.MouseShapePointer
		p.When = style.When{
			style.Hovered:      {Ink: style.Ink{BG: s.over}},
			style.FocusVisible: {Ink: style.Ink{BG: th.Selection, FG: th.FGHighlight}},
		}
		p.OnClick = func(ev *event.MouseEvent) {
			ev.StopPropagation()
			hide(!hidden)
		}
		p.OnKeyDown = func(ev *event.KeyEvent) {
			if ev.Mod == 0 && (ev.Key == event.KeyLeft && !hidden || ev.Key == event.KeyRight && hidden) {
				widget.Take(ev)
				hide(!hidden)
			}
		}
		glyph := widget.IconChevronDown.Glyph()
		if hidden {
			glyph = widget.IconChevronRight.Glyph()
			summary = widget.Line("("+widget.UseWords(c).Hunk(h.Added, h.Deleted, len(h.Lines))+")", widget.Quiet(th))
		}
		mark = widget.Fixed(glyph, style.Ink{})
	}
	if !hidden {
		lines = widget.Render("Lines", "", renderHunkLines, h).Memo()
	}
	return element.Fragment(
		widget.Host("HunkHeading", p, mark, widget.Line(h.header, style.Ink{Attrs: style.Bold}), summary), lines)
}

func renderHunkLines(c *state.Ctx, h hunk) element.Node {
	lines := state.UseMemo(c, h.highlight, state.On(h.Hunk, h.sheet, h.language))
	rows := h.unified
	if h.sheet.split {
		rows = h.beside
	}
	return widget.Host("Lines", widget.Props{Style: style.Style{FlexShrink: style.Off}}, rows(lines)...)
}

// highlight returns the text of each line in its colors. Each side is read as a text of its own, since a line can only
// be made sense of among those that it stands with.
func (h *hunk) highlight() [][]text.Span {
	var sides [2]strings.Builder
	for i := range h.Lines {
		line := &h.Lines[i]
		if line.Op != diff.Insert {
			sides[0].WriteString(line.Text + "\n")
		}
		if line.Op != diff.Delete {
			sides[1].WriteString(line.Text + "\n")
		}
	}
	old := text.Highlight(sides[0].String(), h.language, *h.sheet.th)
	new := text.Highlight(sides[1].String(), h.language, *h.sheet.th)
	var words [][]diff.Range
	if h.sheet.words {
		words = h.Words()
	}
	lines := make([][]text.Span, len(h.Lines))
	at := [2]int{}
	for i := range h.Lines {
		op := h.Lines[i].Op
		color := h.sheet.addedWord
		if op == diff.Delete {
			lines[i], color = old[at[0]], h.sheet.deletedWord
		} else {
			lines[i] = new[at[1]]
		}
		if op != diff.Insert {
			at[0]++
		}
		if op != diff.Delete {
			at[1]++
		}
		if words != nil && tells(words[i], h.Lines[i].Text) {
			// Most colors of a syntax cannot be read on the stronger background.
			ink := style.Ink{FG: h.sheet.th.FGHighlight, BG: color}
			ranges := make([]text.Range, len(words[i]))
			for k, r := range words[i] {
				ranges[k] = text.Range{Start: r.Start, End: r.End, Ink: ink}
			}
			lines[i] = markLine(h.sheet.th, lines[i], ranges)
		}
	}
	return lines
}

// tells reports whether it says anything to highlight ranges in line, which differ from the line that it was compared
// with. If that is most of it, the two have nothing to do with each other.
func tells(ranges []diff.Range, line string) bool {
	covered := 0
	for _, r := range ranges {
		covered += r.End - r.Start
	}
	return covered > 0 && 4*covered <= 3*len(strings.TrimSpace(line))
}

// unified returns the lines below each other. Lines in a row that have had the same done to them are one element with
// one background, unless they can be of any height.
func (h *hunk) unified(lines [][]text.Span) []element.Node {
	var rows []element.Node
	for start := 0; start < len(h.Lines); {
		end := start + 1
		for end < len(h.Lines) && h.Lines[end].Op == h.Lines[start].Op && !breaks(h.sheet.wrap) {
			end++
		}
		var numbers strings.Builder
		for i := start; i < end; i++ {
			if i > start {
				numbers.WriteByte('\n')
			}
			numbers.WriteString(number(h.Lines[i].Old, h.wide[0]) + " " + number(h.Lines[i].New, h.wide[1]))
		}
		rows = append(rows, h.run(h.Lines[start].Op, numbers.String(), lines[start:end]))
		start = end
	}
	return rows
}

// beside returns the old text beside the new one.
func (h *hunk) beside(lines [][]text.Span) []element.Node {
	var rows []element.Node
	all := h.Rows()
	kept := func(r diff.Row) bool { return r.Old == r.New }
	for start := 0; start < len(all); {
		end := start + 1
		for end < len(all) && kept(all[end]) == kept(all[start]) && !breaks(h.sheet.wrap) {
			end++
		}
		var sides [2]element.Node
		for side := range sides {
			var numbers strings.Builder
			var texts [][]text.Span
			op := diff.Keep
			for _, r := range all[start:end] {
				i := r.Old
				if side == 1 {
					i = r.New
				}
				if i < 0 {
					continue
				}
				n := h.Lines[i].Old
				if side == 1 {
					n = h.Lines[i].New
				}
				if len(texts) > 0 {
					numbers.WriteByte('\n')
				}
				numbers.WriteString(number(n, h.wide[side]))
				op, texts = h.Lines[i].Op, append(texts, lines[i])
			}
			half := style.Style{
				FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, Overflow: style.OverflowHidden,
			}
			if side == 1 {
				half.Border = style.Border{Frame: style.FrameSingle, Sides: style.Left, Color: h.sheet.th.Border}
			}
			if !kept(all[start]) {
				half.BG = h.sheet.gap
			}
			var content element.Node
			if len(texts) > 0 {
				content = h.run(op, numbers.String(), texts)
			}
			sides[side] = widget.Host("Side", widget.Props{Style: half}, content)
		}
		rows = append(rows, widget.Host("Row", widget.Props{Style: style.Style{FlexDirection: style.Row}}, sides[:]...))
		start = end
	}
	return rows
}

// run returns lines that the same has been done to, with their numbers and signs before them.
func (h *hunk) run(op diff.Op, numbers string, lines [][]text.Span) element.Node {
	s, th := h.sheet, h.sheet.th
	sign, st := "  ", style.Style{FlexDirection: style.Row}
	ink := style.Ink{Attrs: style.Bold}
	switch op {
	case diff.Insert:
		sign, st.BG, ink.FG = "+ ", s.added, th.Success
	case diff.Delete:
		sign, st.BG, ink.FG = "- ", s.deleted, th.Danger
	}
	var gutter element.Node
	if s.numbers {
		column := rail(th)
		column.Padding.Left = 1
		gutter = widget.Host("LineNumbers", widget.Props{Style: column}, widget.Text(numbers, style.Style{
			Ink: numberInk(th), TextWrap: style.WrapNone,
		}))
	}
	margin := 0
	if !s.numbers {
		margin = 1
	}
	signs := widget.Text(strings.TrimSuffix(strings.Repeat(sign+"\n", len(lines)), "\n"), style.Style{
		Ink: ink, TextWrap: style.WrapNone, FlexShrink: style.Off, Ornament: style.On,
		Margin: style.Edges{Left: style.Cells(margin)},
	})
	return widget.Host("Run", widget.Props{Style: st}, gutter, signs,
		widget.RichText(widget.Props{Style: style.Style{
			TextWrap: s.wrap, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero,
		}}, joinLines(lines)...))
}

// number returns a line number that takes up wide cells. Zero is none.
func number(n, wide int) string {
	if n == 0 {
		return strings.Repeat(" ", wide)
	}
	return fmt.Sprintf("%*d", wide, n)
}
