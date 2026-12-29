package content

import (
	"cmp"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// LineRange is a half-open range [Start, End) of line indices in a [Stream].
type LineRange struct {
	Start int
	End   int
}

// RangeShape constrains types structurally convertible to [LineRange].
type RangeShape interface {
	~struct {
		Start int
		End   int
	}
}

// StreamProps configures a [Stream], parameterized by the caller's [RangeShape] type.
type StreamProps[R RangeShape] struct {
	widget.Props
	widget.Lines
	Content  []string
	ANSI     bool
	Search   widget.Filter
	Selected state.Prop[R]
}

// Stream renders a virtualized, searchable line stream with line selection and follow-tail scrolling.
func Stream[R RangeShape](p StreamProps[R]) *element.Element {
	return widget.Render("Stream", p.Key, renderStream[R], p)
}

// view tracks the visible viewport position of a [Stream].
type view struct {
	follows bool   // pin viewport to the bottom as lines arrive
	top     anchor // anchored top row when follows is false
	left    int    // horizontal scroll offset in columns
}

// endless is a synthetic viewport height used in static print mode to render all lines.
const endless = 1 << 24

func renderStream[R RangeShape](c *state.Ctx, p StreamProps[R]) element.Node {
	th, root := widget.UseTheme(c), runtime.Of(c)
	host, field := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	refresh, again := useRefresh(c)
	s := state.UseMemo(c, func() *stream {
		return &stream{root: root, host: host, refresh: again, wraps: &wraps{log: &history{}}, picked: noPick}
	}, state.OnMount)
	shown, setView := state.UseState(c, view{follows: true})
	offset := state.UseBinding(c, p.Scroll)
	selected := state.UseBinding(c, p.Selected).Map(
		func(r R) LineRange { return LineRange(r) }, func(r LineRange) R { return R(r) })
	query := state.UseBinding(c, p.Search.Query)
	gutter, widen := state.UseReducer(c, func(prev, width int) int { return max(prev, width) }, 1)

	// Resolve viewport size; static renders expand to fit unless an explicit height is set.
	screen := state.Use(c, app.Viewport)
	room := state.Use(c, state.Select(element.WatchLayout(host), func(l element.Layout) style.Size {
		return l.Content.Size
	}))
	if room.Empty() {
		room = style.Rect{Size: screen}.Inset(p.Padding).Size
	}
	if root.Static() {
		room.H = endless
		if height, ok := p.Height.Resolve(screen.H); ok {
			room.H = max(height, 1)
		}
	}

	log, changed := s.wraps.log.follow(p.Content)
	sought := query.Get()
	if p.Search.Manual {
		sought = ""
	}
	found, searching := useMatches(c, log, sought)

	how := logLook{
		wrap: cmp.Or(p.TextWrap, style.WrapNone), query: uni.NewQuery(sought), width: room.W,
		program: state.Use(c, app.Current), flows: root.Static(),
	}
	if p.LineNumbers {
		how.digits = max(digits(log.first-log.start+len(log.lines)), leastDigits)
	}
	if p.Gutter != nil {
		how.gutter, how.widen = gutter, widen
	}
	unthemed := how
	unthemed.widen = nil // Exclude stable function pointer from memo comparison.
	look := state.UseMemo(c, func() *logLook {
		how.th = th
		return &how
	}, state.On(unthemed, *th))

	// Recompute wrapped row positions and determine the visible line range.
	w := s.wraps.follow(log, changed, layout{p.ANSI, look.wrap, max(room.W-look.margin(), 1)})
	at := shown
	if to := offset.Get(); p.Scroll != nil && to != s.scroll {
		at = view{top: w.anchor(to.Y), left: to.X}
	}
	top, first, last := w.show(&at, room.H)
	picked := s.follow(log, changed, selected.Get())
	lines := picked.within(log)

	state.UseInsertionEffect(c, func() state.Cleanup {
		s.wraps, s.picked, s.found = w, picked, found
		s.selected = selected
		return nil
	}, state.OnCommit)
	state.UseLayoutEffect(c, func() state.Cleanup {
		setView(at)
		if s.told = lines; selected.Get() != lines {
			selected.Set(lines)
		}
		if now := (style.Point{X: at.left, Y: top}); p.Scroll != nil {
			if s.scroll = now; offset.Get() != now {
				offset.Set(now)
			}
		}
		s.approach()
		if s.jumps && !searching {
			s.jumps = false
			s.toMatch(0)
		}
		return nil
	}, state.On(at, lines, top, searching, found, refresh))

	props := p.Props.As("log")
	props.Ref = state.JoinRefs[*element.Host](p.Ref, host)
	props.Scroll = state.Bind(style.Point{X: at.left, Y: top}, func(to style.Point) {
		end := to.Y >= host.Current.Layout().ScrollMax.Y
		setView(view{follows: end, top: s.wraps.anchor(to.Y), left: to.X})
		if p.Scroll != nil {
			s.scroll = to
			offset.Set(to)
		}
	})
	pull := usePull(c, s.node, func(at style.Point) { s.press(at, true) })
	props.OnMouseDown = widget.Then(p.OnMouseDown, func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft {
			ev.StopPropagation() // Prevent an enclosing Selectable from handling clicks on virtualized lines.
			s.held = s.press(ev.Point, ev.Mod.Has(event.ModShift))
		}
	})
	props.OnMouseMove = widget.Then(p.OnMouseMove, func(ev *event.MouseEvent) {
		if ev.Button == event.MouseLeft && s.held {
			s.press(ev.Point, true)
			pull.to(ev.Point)
		}
	})
	props.OnMouseUp = widget.Then(p.OnMouseUp, func(*event.MouseEvent) {
		s.held = false
		pull.end()
	})

	outer := p.Style
	if widget.Fills(&outer) {
		outer.FlexGrow = 1
	}
	props.Style = outer
	if p.Search.Show {
		props.Style = style.Style{
			FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero, Surface: style.Surface{Tone: outer.Tone},
		}
	}
	var scroller widget.Scroller
	props.OnKeyDown = widget.Then(p.OnKeyDown, func(ev *event.KeyEvent) {
		switch {
		case p.Search.Show && (ev.Matches("/") || ev.Matches("ctrl+f")):
			widget.Take(ev)
			field.Current.Focus()
		case !s.key(ev):
			scroller.Key(ev)
		}
	})
	scroller = widget.UseScroller(c, props, widget.ScrollOptions{Tag: "Stream", KeepKeys: true})

	rows := make([]element.Node, 0, last-first)
	for i := first; i < last; i++ {
		row := logRow{logLine: w.line(i), look: look, number: log.first - log.start + i + 1, left: at.left}
		row.top, row.selected = w.start(i), i >= lines.Start && i < lines.End
		row.current = row.selected && log.first+i == picked.to
		if p.Highlights != nil {
			row.marks = p.Highlights(i, row.text)
		}
		if p.Gutter != nil {
			row.gutter = p.Gutter(i)
		}
		rows = append(rows, row.element(log.first+i))
	}
	box := style.Style{FlexShrink: style.Off}
	if !look.flows {
		box.Height = style.Cells(w.total())
		if look.wrap == style.WrapNone {
			box.MinWidth = style.Cells(w.widest + look.margin())
		}
	}
	scrolled := scroller.Element(widget.Host("Lines", widget.Props{Style: box}, rows...))
	if !p.Search.Show {
		return scrolled
	}
	words := widget.UseWords(c)
	search := widget.Props{Ref: field, Label: words.Search, Style: style.Style{FlexGrow: 1, MinWidth: style.Zero}}
	search.OnKeyDown = func(ev *event.KeyEvent) {
		switch {
		case widget.IsKey(ev, event.KeyEnter):
			widget.Take(ev)
			host.Current.Focus()
			if s.jumps = searching; !searching {
				s.toMatch(0)
			}
		case widget.IsKey(ev, event.KeyEscape):
			widget.Take(ev)
			query.Set("")
			host.Current.Focus()
		case widget.IsRowKey(ev):
			if !s.key(ev) {
				scroller.Key(ev)
			}
		}
	}
	hint := cmp.Or(p.Search.Placeholder, words.Search)
	bar := []element.Node{input.Search(search, query, hint)}
	bar = append(bar, s.count(c, &p.Search, found, searching && sought != "", picked.to-log.first)...)
	// Render the search bar visually above the log via ColumnReverse while keeping the log first in Tab order.
	outer.FlexDirection = style.ColumnReverse
	return widget.Host("Stream", widget.Props{Style: outer},
		scrolled, nothing(&p.Search, found, searching || sought == ""),
		widget.Host("Search", widget.Props{Style: style.Style{
			FlexDirection: style.Row, Gap: 1, AlignItems: style.Center, FlexShrink: style.Off,
			Padding: style.Edges{Right: 1},
		}}, bar...))
}
