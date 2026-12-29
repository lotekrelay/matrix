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

// useRefresh returns a monotonically increasing render counter and a trigger to increment it.
func useRefresh(c *state.Ctx) (count int, refresh func()) {
	count, add := state.UseReducer(c, func(prev, by int) int { return prev + by }, 0)
	return count, func() { add(1) }
}

// pick tracks a line selection by stable sequence numbers: anchor (from) and active end (to).
// Both fields are -1 when nothing is selected.
type pick struct{ from, to int }

var noPick = pick{-1, -1}

func (p pick) isNone() bool { return p.from < 0 }

// within converts sequence numbers to a half-open [Start, End) index range in log.
func (p pick) within(log *history) LineRange {
	if p.isNone() {
		return LineRange{}
	}
	return LineRange{min(p.from, p.to) - log.first, max(p.from, p.to) - log.first + 1}
}

// stream holds mutable per-instance state for a [Stream] across renders.
// Event handlers read the snapshot committed by the most recent render.
type stream struct {
	root    *runtime.Root
	host    *state.RefObject[*element.Host]
	refresh func()

	wraps    *wraps
	found    *matches
	picked   pick
	selected state.Binding[LineRange]
	told     LineRange   // last LineRange observed on or written to selected
	scroll   style.Point // last scroll offset observed on or written to the external binding

	// Target sequence number for reveal. Lines above it may wrap to more rows
	// once measured, so scrolling to aim can take multiple layout passes.
	aim   int
	steps int

	jumps bool // jump to the first match once an async search finishes
	held  bool // left mouse button is dragging a selection
}

func (s *stream) node() *dom.Node { return handle.NodeOf(s.host.Current) }

// maxSteps caps the number of layout passes used to scroll a wrapped target line into view.
const maxSteps = 4

// follow reconciles the selection against the next log snapshot.
// An externally updated now overrides the current selection; otherwise the selection
// tracks the same sequence numbers and clears if any selected line changed or was dropped.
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

func (s *stream) pick(p pick) {
	if p == s.picked {
		return
	}
	s.picked, s.told = p, p.within(s.wraps.log)
	s.selected.Set(s.told)
	s.refresh()
}

// extend selects line i, or extends the existing selection from its anchor to i when more is true.
func (s *stream) extend(i int, more bool) {
	p := pick{s.wraps.log.first + i, s.wraps.log.first + i}
	if more && !s.picked.isNone() {
		p.from = s.picked.from
	}
	s.pick(p)
}

// press selects the line at screen cell and reports whether a line was hit.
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

// key handles non-scrolling log shortcuts (match navigation, yank, escape, line movement)
// and reports whether ev was consumed.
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

// move updates the selected line for navigation keys. Multi-line jumps (such as Page Up/Down)
// fall through to normal scrolling when no line is selected.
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
		// Start from the first or last visible line when no line is selected.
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

// text returns the plain, ANSI-stripped text of the selected lines.
func (s *stream) text() string {
	lines := s.picked.within(s.wraps.log)
	all := slices.Clone(s.wraps.log.lines[lines.Start:lines.End])
	for i, line := range all {
		all[i] = text.Strip(strings.TrimRight(line, "\r\n"))
	}
	return strings.Join(all, "\n")
}

// toMatch selects the next (step > 0) or previous (step < 0) matching line,
// or the first match at or after the current selection when step is 0.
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

func (s *stream) reveal(i int) {
	s.aim, s.steps = s.wraps.log.first+i, maxSteps
	s.approach()
}

// approach advances one scroll step toward s.aim and stops once it is measured and visible.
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
		margin = l.Content.H / 4 // Add viewport context when jumping more than one row away.
	}
	widget.Reveal(s.host.Current, start, end, 0, margin, style.AlignAuto)
}

// count builds the spinner and match-count status nodes beside the search input.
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

// nothing returns filter.Empty when a search finishes with no matches, or nil otherwise.
func nothing(filter *widget.Filter, found *matches, idle bool) element.Node {
	if idle || filter.Manual || found.count() > 0 || widget.IsNothing(filter.Empty) {
		return nil
	}
	return filter.Empty
}

// leastDigits sets the minimum line-number column width so short logs do not shift horizontally as lines arrive.
const leastDigits = 3

// logLook holds shared visual settings for all rendered lines in a [Stream].
type logLook struct {
	th      *style.Theme
	wrap    style.TextWrap
	query   uni.Query
	digits  int             // line-number column width, or 0 when disabled
	gutter  int             // custom gutter column width, or 0 when absent
	widen   func(width int) // reports measured gutter width to grow the shared column
	width   int             // viewport width in columns
	program *app.App
	flows   bool // static print mode: let lines flow normally instead of absolute positioning
}

// margin returns the total columns reserved for line numbers and gutter before line text.
func (l *logLook) margin() int {
	columns := 0
	if l.digits > 0 {
		columns += l.digits + 3 // digits plus divider and surrounding spaces
	}
	if l.gutter > 0 {
		columns += l.gutter + 1
	}
	return columns
}

func (l *logLook) open(url string) { _ = l.program.Open(url) }

type logRow struct {
	*logLine
	look     *logLook
	number   int
	top      int // first vertical row offset in the virtualized container
	left     int // horizontal scroll offset in columns
	selected bool
	current  bool // active end of the selection for keyboard navigation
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
		// Pin the row container to the horizontal scroll offset so gutters stay fixed while text translates.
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
