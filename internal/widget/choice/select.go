package choice

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	typed "github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/internal/widget/overlay"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	selectRows  = 10 // Lines of the list of a select at the most.
	valueCells  = 20 // Cells for the label in a select at the least, where it does not get all there is,
	valueLimit  = 40 // and at the most.
	optionExtra = 7  // Cells that a row has around its item: the frame, two marks, the padding and the scrollbar.
)

// SelectProps are the props of a component.Select.
type SelectProps[T comparable, C any, E widget.EntryShape[C]] struct {
	widget.Field[T]
	Choices[T, C, E]
	Placeholder string
}

// Select is component.Select.
func Select[T comparable, C any, E widget.EntryShape[C]](p SelectProps[T, C, E]) *element.Element {
	return widget.Render("Select", p.Key, renderSelect[T, C, E], p)
}

func renderSelect[T comparable, C any, E widget.EntryShape[C]](c *state.Ctx, p SelectProps[T, C, E]) element.Node {
	k := widget.UseField(c, p.Field, p.isMissing)
	th, words := k.Theme, widget.UseWords(c)
	opened, setOpened := state.UseState(c, false)
	marked, mark := state.UseState(c, "")
	query, field := useQuery(c, &p.Filter, mark)
	well, rowsRef := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)
	ahead := state.UseMemo(c, func() *typeAhead { return new(typeAhead) }, state.OnMount)

	able := !k.ReadOnly && !k.Disabled && !k.State.Has(style.Disabled)
	open := opened && able
	chosen := p.indexOf(k.Value.Get())
	options := p.source()

	show := func(next bool) {
		if next == open || next && !able {
			return
		}
		setOpened(next)
		mark("")
		*ahead = typeAhead{}
		if !next && !widget.IsBound(p.Filter.Query) && query.Get() != "" {
			query.Set("")
		}
	}
	find := func(ev *event.KeyEvent, content string, from int) {
		if i := ahead.find(content, ev.TimeStamp, options, from); i >= 0 {
			mark(keysOf(options)[i])
		}
	}

	listed := options
	if !open {
		listed = source{} // There is no need to look at any of them.
	}
	r := useRows(c, listed, &p.Filter, query.Get(), open && p.OnCustom != nil)
	at := r.at(marked, chosen)
	take := func(f list.Ranked) {
		switch show(false); {
		case r.isTyped(f):
			p.OnCustom(r.typed)
		case f.Index != chosen:
			k.Value.Set(p.Options[f.Index].Value)
		}
	}
	menu := selectMenu{
		rows: r, filter: &p.Filter, field: field, query: query, marked: r.key(at), mark: mark, handle: rowsRef,
		measured: p.Render == nil, tone: p.Tone, id: p.ID, close: func() { show(false) },
		enter: func() {
			if at >= 0 && !r.isIdle(at) {
				take(r.found[at])
			}
		},
		take: take,
		draw: func(f list.Ranked, s style.State) element.Node {
			is := f.Index == chosen
			return optionLine(checkMark(th, p.Tone, is, r.isTyped(f)),
				p.content(th, &words, r, f, s, is, false, widget.ItemLine))
		},
	}
	var panel element.Node
	var popover widget.Props
	if open {
		panel = widget.Render("SelectMenu", "", renderSelectMenu, menu)
		popover = menu.panel(c, well, cmp.Or(p.Label, words.Select))
	}

	keys := func(ev *event.KeyEvent) {
		content := typed.Text(ev)
		space := widget.IsKey(ev, event.KeySpace)
		switch {
		case !able || ev.Key == event.KeyTab || ev.Key == event.KeyBackTab:
		case !open && (ev.Key == event.KeyDown || ev.Key == event.KeyUp) && ev.Mod&^event.ModAlt == 0:
			widget.Take(ev)
			show(true)
		case !open && content != "" && !space:
			widget.Take(ev)
			if show(true); p.Filter.Show {
				query.Set(query.Get() + content)
			} else {
				find(ev, content, chosen)
			}
		case !open || p.Filter.Show:
			// The runtime clicks for Enter and Space, and an open search field has the keys itself.
		case widget.IsKey(ev, event.KeyEnter), space && !ahead.isActive(ev.TimeStamp):
			widget.Take(ev)
			if !ev.Repeat {
				menu.enter()
			}
		case list.Key(rowsRef.Current, ev):
			widget.Take(ev)
		case content != "":
			widget.Take(ev)
			find(ev, content, r.index(at))
		case ev.Mod == 0:
			widget.Take(ev) // While the list is open, what is behind it does not get its keys.
		}
	}
	k.Keys(keys)
	left := k.OnBlur
	k.OnBlur = func(ev *event.FocusEvent) {
		if open && p.Filter.Show {
			return // The focus has gone to the search field, which is a part of the control.
		}
		left(ev)
		show(false)
	}
	if !able {
		k.OnClick = widget.Then(k.OnClick, func(ev *event.MouseEvent) { ev.PreventDefault() })
	}

	look := widget.WellStyle(th, k.Surface, k.Height == 3)
	look.MouseShape = style.MouseShapePointer
	accent := widget.Accent(th, p.Tone, style.Primary)
	look.When[style.Expanded] = style.Style{Border: style.Border{Color: accent}}
	quiet, arrow := widget.Quiet(th), style.Ink{FG: accent}
	if k.Disabled || k.State.Has(style.Disabled) {
		quiet, arrow = style.Ink{}, style.Ink{}
	} else if k.ReadOnly {
		arrow = quiet
	}

	width := state.UseMemo(c, func() int {
		n := text.Width(p.Placeholder)
		for i := range p.Options {
			n = max(n, itemWidth(&widget.Item{Label: p.Options[i].Label, Icon: p.Options[i].Icon}))
		}
		return min(max(n, valueCells), valueLimit)
	}, state.On(options.first, options.count, p.Placeholder))
	var icon element.Node
	label := widget.Line(cmp.Or(p.Placeholder, words.Select), quiet)
	if chosen >= 0 {
		o := &p.Options[chosen]
		label = widget.Line(o.Label, style.Ink{})
		if o.Icon != "" {
			icon = widget.Fixed(o.Icon.Glyph(), style.Ink{})
		}
	}
	chevron := widget.IconChevronDown
	if open {
		chevron = widget.IconChevronUp
	}

	props := k.Dress(look).As("combobox")
	props.Focusable = true
	props.State |= style.Expanded.If(open)
	props.Ref = state.JoinRefs[*element.Host](k.Ref, well)
	trigger := widget.Host("Select", props, widget.Host("Value", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, FlexGrow: 1, Width: style.Cells(width), MinWidth: style.Zero,
	}}, icon, label), widget.Text(chevron.Glyph(), style.Style{
		Ink: arrow, FlexShrink: style.Off,
		When: style.When{style.Disabled: {Ink: style.Ink{FG: th.FGDisabled}}}, // Also if something around it is.
	}))
	return k.Frame(overlay.Popover(overlay.PopoverProps{
		Props: popover, Open: state.Bind(open, show), Content: panel, NonModal: !p.Filter.Show,
	}, trigger))
}

// selectMenu is the props of the list of a select that is open.
type selectMenu struct {
	*rows
	filter   *widget.Filter
	field    state.Binding[string] // The query, for the search field.
	query    state.Binding[string]
	marked   string
	mark     func(key string)
	handle   *state.RefObject[*element.Host]
	measured bool // Every option has a single line.
	tone     style.Tone
	id       string
	close    func()
	enter    func() // Takes the row that is marked.
	take     func(f list.Ranked)
	draw     func(f list.Ranked, s style.State) element.Node
}

// panel returns the props of the popover with the menu, which is as wide as the select or as its widest option.
func (m *selectMenu) panel(c *state.Ctx, well *state.RefObject[*element.Host], label string) (p widget.Props) {
	p.ID, p.Label = widget.SuffixID(m.id, "menu"), label
	p.Padding, p.Tone = style.XY(0, 0), m.tone
	p.MinWidth = style.Cells(state.Use(c, state.Select(element.WatchLayout(well), func(l element.Layout) int {
		return l.Bounds.W
	})))
	if m.measured {
		n := 0
		for i := range m.count {
			n = max(n, itemWidth(m.item(i)), text.Width(m.item(i).Group))
		}
		p.Width = style.Cells(n + optionExtra)
	}
	return p
}

func renderSelectMenu(c *state.Ctx, m selectMenu) element.Node {
	th, words := widget.UseTheme(c), widget.UseWords(c)
	useTop(c, m.handle, m.rows, m.marked)

	var search element.Node
	if m.filter.Show {
		p := widget.Props{ID: widget.SuffixID(m.id, "filter"), AutoFocus: true}
		p.OnKeyDown = func(ev *event.KeyEvent) {
			switch {
			case widget.IsKey(ev, event.KeyEscape) && m.query.Get() != "":
				widget.Take(ev)
				m.query.Set("")
				m.mark(m.marked)
			case widget.IsKey(ev, event.KeyEnter):
				widget.Take(ev)
				if !ev.Repeat {
					m.enter()
				}
			case ev.Key == event.KeyTab, ev.Key == event.KeyBackTab:
				widget.Take(ev)
				m.close()
			case widget.IsRowKey(ev):
				widget.Take(ev)
				list.Key(m.handle.Current, ev)
			}
		}
		search = input.SearchBar{
			Props: p, Tone: m.tone, Query: m.field, Placeholder: m.filter.Placeholder, Loading: m.filter.Loading,
		}.Element(th, words)
	}

	look := style.Style{MaxHeight: selectRows, FlexGrow: -1}
	if m.measured {
		// The panel keeps its height while the user types, so that nothing jumps.
		lines := m.lines(th)
		if m.filter.Loading && !m.filter.Show {
			lines++
		}
		look = style.Style{Height: style.Cells(min(max(lines, 1), selectRows))}
	}
	var shown element.Node
	if len(m.found) == 0 && !m.filter.Loading {
		shown = widget.Host("Rows", widget.Props{Style: look}, nothing(th, m.filter.Empty, words.NoMatches))
	} else {
		shown = rowList{
			Props: widget.Props{Style: look}, handle: m.handle, marked: m.marked, mark: m.mark, passive: true,
			loading: m.filter.Loading && (search == nil || len(m.found) == 0), draw: m.draw, activate: m.take,
		}.element(m.rows)
	}
	return element.Fragment(search, shown)
}
