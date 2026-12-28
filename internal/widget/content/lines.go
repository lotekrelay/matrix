package content

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// useRefresh returns a number, and a function that renders the component again with another one.
func useRefresh(c *state.Ctx) (count int, refresh func()) {
	count, add := state.UseReducer(c, func(prev, by int) int { return prev + by }, 0)
	return count, func() { add(1) }
}

// pick is the lines that are selected, by their numbers: from where that began to where the keys go on. Without any,
// both are -1.
type pick struct{ from, to int }

var noPick = pick{-1, -1}

func (p pick) isNone() bool { return p.from < 0 }

// within returns the lines by their index in log.
func (p pick) within(log *history) LineRange {
	if p.isNone() {
		return LineRange{}
	}
	return LineRange{min(p.from, p.to) - log.first, max(p.from, p.to) - log.first + 1}
}

// stream is what a Stream keeps from one render to the next. Its handlers work on what the last one has left here.
type stream struct {
	root    *runtime.Root
	host    *state.RefObject[*element.Host]
	refresh func()

	wraps    *wraps
	found    *matches
	picked   pick
	selected state.Binding[LineRange]
	told     LineRange   // What selected was last set to, or had.
	scroll   style.Point // The same for the offset, if someone else has it.

	// A line that is to show, by its number. Those before it can turn out to take up more rows than they counted for
	// once they are looked at, so it can take more than one step to get there.
	aim   int
	steps int

	jumps bool // It goes to a match as soon as they are known.
	held  bool // The mouse holds the end of the selection.
}

func (s *stream) node() *dom.Node { return handle.NodeOf(s.host.Current) }

// maxSteps is how many steps it takes at the most to get to a line.
const maxSteps = 4

// follow returns the selection in the next version of the log. It stays with its lines, and ends when one of them has
// changed or all of them are gone. If now is not what it was last known to be, someone else has set it.
func (s *stream) follow(log *history, changed []stretch, now LineRange) pick {
	p := s.picked
	if now != s.told {
		lo, hi := max(now.Start, 0), min(now.End, len(log.lines))
		if lo >= hi {
			return noPick
		}
		return pick{log.first + lo, log.first + hi - 1}
	}
	if p.isNone() {
		return p
	}
	lines := p.within(log)
	if lines.End <= 0 || lines.End > len(log.lines) || touches(changed, max(lines.Start, 0), lines.End) {
		return noPick
	}
	return pick{max(p.from, log.first), max(p.to, log.first)}
}

// pick selects lines.
func (s *stream) pick(p pick) {
	if p == s.picked {
		return
	}
	s.picked, s.told = p, p.within(s.wraps.log)
	s.selected.Set(s.told)
	s.refresh()
}

// extend selects line i, or with more all lines from where the selection began to there.
func (s *stream) extend(i int, more bool) {
	p := pick{s.wraps.log.first + i, s.wraps.log.first + i}
	if more && !s.picked.isNone() {
		p.from = s.picked.from
	}
	s.pick(p)
}

// press selects the line in a cell of the screen, and reports whether there is one.
func (s *stream) press(cell style.Point, more bool) bool {
	l := s.host.Current.Layout()
	row := min(max(cell.Y-l.Content.Y, 0), max(l.Content.H-1, 0)) + l.Scroll.Y
	if s.wraps.count() == 0 || row >= s.wraps.total() && !more {
		s.pick(noPick)
		return false
	}
	i, _ := s.wraps.locate(row)
	s.extend(i, more)
	return true
}

// key does what a key is for in a log, except to scroll. It reports whether it is for anything.
func (s *stream) key(ev *event.KeyEvent) bool {
	switch {
	case s.found.count() > 0 && ev.Matches("n"):
		s.toMatch(1)
	case s.found.count() > 0 && ev.Matches("N"):
		s.toMatch(-1)
	case s.picked.isNone():
		return s.move(ev)
	case ev.Matches("y"):
		s.root.Copy(s.node(), s.text())
	case widget.IsKey(ev, event.KeyEscape):
		s.pick(noPick)
	default:
		return s.move(ev)
	}
	widget.Take(ev)
	return true
}

// move selects another line by a key that goes through the log. Keys that go further than one line only scroll as long
// as none is selected.
func (s *stream) move(ev *event.KeyEvent) bool {
	count, l := s.wraps.count(), s.host.Current.Layout()
	plain := *ev
	plain.Mod &^= event.ModShift
	more := ev.Mod.Has(event.ModShift)
	by := widget.NavKey(&plain, count, l.Content.H, !more)
	if by == 0 || count == 0 {
		return false
	}
	to := s.picked.to - s.wraps.log.first + by
	if s.picked.isNone() {
		if by != 1 && by != -1 && !more {
			return false
		}
		// It begins with what shows.
		row := l.Scroll.Y
		if by < 0 || l.AtEnd() {
			row += l.Content.H - 1
		}
		to, _ = s.wraps.locate(row)
	}
	to = min(max(to, 0), count-1)
	if to == s.picked.to-s.wraps.log.first {
		return false
	}
	widget.Take(ev)
	s.extend(to, more)
	s.reveal(to)
	return true
}

// text returns the lines that are selected.
func (s *stream) text() string {
	lines := s.picked.within(s.wraps.log)
	all := slices.Clone(s.wraps.log.lines[lines.Start:lines.End])
	for i, line := range all {
		all[i] = text.Strip(strings.TrimRight(line, "\r\n"))
	}
	return strings.Join(all, "\n")
}

// toMatch selects a line that the search has found: the next one or the one before, or with a step of 0 the first one
// from the line that is selected on.
func (s *stream) toMatch(step int) {
	count := s.found.count()
	if count == 0 {
		return
	}
	rank, on := s.found.rank(s.picked.to - s.wraps.log.first)
	switch {
	case s.picked.isNone() && step < 0:
		rank = count - 1
	case step < 0, step > 0 && on:
		rank += step
	}
	i := s.found.at((rank + count) % count)
	s.extend(i, false)
	s.reveal(i)
}

// reveal scrolls to line i.
func (s *stream) reveal(i int) {
	s.aim, s.steps = s.wraps.log.first+i, maxSteps
	s.approach()
}

// approach goes a step towards the line that is to show.
func (s *stream) approach() {
	if s.steps == 0 {
		return
	}
	i, l := s.aim-s.wraps.log.first, s.host.Current.Layout()
	if i < 0 || i >= s.wraps.count() {
		s.steps = 0
		return
	}
	s.steps--
	start, end := s.wraps.start(i), s.wraps.start(i+1)
	if start >= l.Scroll.Y && end <= l.Scroll.Y+l.Content.H {
		if s.wraps.lines[s.aim] != nil {
			s.steps = 0
		}
		return
	}
	margin := 0
	if start < l.Scroll.Y-1 || end > l.Scroll.Y+l.Content.H+1 {
		margin = l.Content.H / 4 // It comes from further away, so what is around it is new as well.
	}
	widget.Reveal(s.host.Current, start, end, 0, margin, style.AlignAuto)
}

// count returns what stands beside the search field.
func (s *stream) count(
	c *state.Ctx, filter *widget.Filter, found *matches, searching bool, current int,
) []element.Node {
	th, words := widget.UseTheme(c), widget.UseWords(c)
	var said string
	switch n := found.count(); {
	case filter.Manual || found.query == "":
	case searching:
		said = words.Searching
	case n == 0 && widget.IsNothing(filter.Empty):
		said = words.NoMatches
	case n > 0:
		said = words.Matches(n)
		if rank, on := found.rank(current); on {
			said = strconv.Itoa(rank+1) + "/" + strconv.Itoa(n)
		}
	}
	var busy, label element.Node
	if filter.Loading {
		busy = widget.Spinner(widget.SpinnerProps{})
	}
	if said != "" {
		label = widget.Fixed(said, widget.Quiet(th))
	}
	return []element.Node{busy, label}
}

// nothing returns what the caller has to say if nothing was found, or nil.
func nothing(filter *widget.Filter, found *matches, idle bool) element.Node {
	if idle || filter.Manual || found.count() > 0 || widget.IsNothing(filter.Empty) {
		return nil
	}
	return filter.Empty
}

// leastDigits is how many characters there is room for beside a log, so that its lines do not move all the time while
// it is short.
const leastDigits = 3

// logLook is what all lines of a log are drawn with.
type logLook struct {
	th      *style.Theme
	wrap    style.TextWrap
	query   uni.Query
	digits  int             // Of the highest number, or 0 for no numbers.
	gutter  int             // Columns of what stands before the lines, or 0 if nothing does.
	widen   func(width int) // Hears how many columns that needs.
	width   int             // Columns of the view.
	program *app.App
	flows   bool // The lines are only printed, so they find their places by themselves.
}

// margin returns how many columns there are before the text of a line.
func (l *logLook) margin() int {
	columns := 0
	if l.digits > 0 {
		columns += l.digits + 3 // With the line beside them, and a space on both sides of that.
	}
	if l.gutter > 0 {
		columns += l.gutter + 1
	}
	return columns
}

func (l *logLook) open(url string) { _ = l.program.Open(url) }

// logRow is the props of a line of a log.
type logRow struct {
	*logLine
	look     *logLook
	number   int
	top      int // Its first row.
	left     int // How far the log is scrolled sideways.
	selected bool
	current  bool // The keys go on from it.
	marks    []text.Range
	gutter   element.Node
}

func (r logRow) element(number int) *element.Element {
	return widget.Render("Line", strconv.Itoa(number), renderLogRow, r).Memo()
}

func renderLogRow(_ *state.Ctx, r logRow) element.Node {
	look, th := r.look, r.look.th
	st := style.Style{FlexDirection: style.Row, FlexShrink: style.Off, MinHeight: 1}
	if !look.flows {
		// The row stays in view when the log is scrolled sideways, and only the text in it moves.
		st.Position, st.Top, st.Left = style.PositionAbsolute, style.Cells(r.top), style.Cells(r.left)
		st.Width, st.Height = style.Cells(look.width), style.Cells(r.rows)
	}
	if r.selected {
		st.BG, st.FG = th.Selection, th.FGHighlight
	}
	var gutter, number element.Node
	if look.gutter > 0 {
		gutter = widget.Host("Gutter", widget.Props{Style: style.Style{
			FlexDirection: style.Row, Width: style.Cells(look.gutter), FlexShrink: style.Off,
			Margin: style.Edges{Right: 1}, Ornament: style.On,
		}}, widget.Host("Gutter", widget.Props{
			Style: style.Style{FlexShrink: style.Off}, OnLayout: func(l element.Layout) { look.widen(l.Bounds.W) },
		}, r.gutter))
	}
	if look.digits > 0 {
		ink := numberInk(th)
		if r.selected {
			ink = style.Ink{}
		}
		number = widget.Host("LineNumber", widget.Props{Style: rail(th)},
			widget.Fixed(fmt.Sprintf("%*d", look.digits, r.number), ink))
	}

	marks := r.marks
	if len(look.query) > 0 {
		tone := style.Warning
		if r.current {
			tone = style.Primary
		}
		ink := solidInk(th, tone)
		marks = slices.Clone(marks)
		for start, end := look.query.Find(r.text, 0); start >= 0; start, end = look.query.Find(r.text, end) {
			marks = append(marks, text.Range{Start: start, End: end, Ink: ink})
		}
	}
	line := phrase{spans: markLine(th, r.spans, marks), open: look.open}
	line.TextWrap = look.wrap
	line.FlexGrow, line.MinWidth, line.FlexBasis = 1, style.Zero, style.Zero
	if look.wrap == style.WrapNone && !look.flows {
		line.FlexGrow, line.FlexBasis, line.FlexShrink = 0, 0, style.Off
		line.Translate = style.Point{X: -r.left}
	}
	room := style.Style{
		FlexDirection: style.Row, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero,
		Overflow: style.OverflowHidden,
	}
	return widget.Host("Line", widget.Props{Style: st}, gutter, number,
		widget.Host("Text", widget.Props{Style: room}, line.element()))
}
