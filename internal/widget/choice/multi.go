package choice

import (
	"cmp"
	"errors"
	"slices"
	"strconv"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	typed "github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// multiRows is how many lines of options a multi-select shows where nothing says how high it is.
const multiRows = 8

// MultiSelectProps are the props of a component.MultiSelect.
type MultiSelectProps[T comparable, C any, E widget.EntryShape[C]] struct {
	widget.Field[[]T]
	Choices[T, C, E]
	Min      int
	Max      int
	OnSubmit func(value []T)
}

// MultiSelect is component.MultiSelect.
func MultiSelect[T comparable, C any, E widget.EntryShape[C]](p MultiSelectProps[T, C, E]) *element.Element {
	return widget.Render("MultiSelect", p.Key, renderMultiSelect[T, C, E], p)
}

func renderMultiSelect[T comparable, C any, E widget.EntryShape[C]](
	c *state.Ctx, p MultiSelectProps[T, C, E],
) element.Node {
	words := widget.UseWords(c)
	grows := p.FlexGrow > 0
	if validate := p.Validate; p.Min > 0 {
		p.Validate = func(value []T) error {
			if len(value) < p.Min {
				return errors.New(words.AtLeast(len(value), p.Min))
			}
			if validate == nil {
				return nil
			}
			return validate(value)
		}
	}
	k := widget.UseField(c, p.Field, func(value []T) bool { return len(value) == 0 })
	th := k.Theme
	marked, mark := state.UseState(c, "")
	query, field := useQuery(c, &p.Filter, mark)
	rowsRef, search := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)

	chosen := k.Value.Get()
	r := useRows(c, p.source(), &p.Filter, query.Get(), p.OnCustom != nil && !k.ReadOnly)
	at := r.at(marked, -1)
	shown := r.key(at)
	if marked == "" && r.search == "" && shown != typedKey {
		shown = "" // Nobody has been there yet.
	}
	is := make(map[T]bool, len(chosen))
	for _, value := range chosen {
		is[value] = true
	}
	able := !k.Disabled && !k.State.Has(style.Disabled)
	full := p.Max > 0 && len(chosen) >= p.Max

	take := func(f list.Ranked) {
		if r.isTyped(f) {
			if p.OnCustom(r.typed); !widget.IsBound(p.Filter.Query) {
				field.Set("")
			}
			return
		}
		value := p.Options[f.Index].Value
		if full && !is[value] {
			return
		}
		k.Value.Update(func(prev []T) []T {
			if i := slices.Index(prev, value); i >= 0 {
				return slices.Delete(slices.Clone(prev), i, i+1)
			}
			return append(slices.Clone(prev), value)
		})
	}
	takeAll := func() {
		able := make(map[T]bool)
		all := true
		next := slices.Clone(chosen)
		for _, f := range r.found {
			if r.isTyped(f) || p.Options[f.Index].Disabled {
				continue
			}
			value := p.Options[f.Index].Value
			if !is[value] && !able[value] {
				all = false
				next = append(next, value)
			}
			able[value] = true
		}
		switch {
		case len(able) == 0 || !all && p.Max > 0 && len(next) > p.Max:
			return
		case all:
			next = slices.DeleteFunc(next, func(value T) bool { return able[value] })
		}
		k.Value.Set(next)
	}

	find := finder{
		rows: r, field: search, control: rowsRef, id: p.ID, tone: p.Tone, query: field,
		placeholder: cmp.Or(p.Filter.Placeholder, words.FilterHint), loading: p.Filter.Loading,
		move: func(ev *event.KeyEvent) { list.Key(rowsRef.Current, ev) },
		take: func() bool {
			if shown != typedKey {
				return false
			}
			take(r.found[at])
			return true
		},
	}
	k.Keys(func(ev *event.KeyEvent) {
		if ev.Target != ev.CurrentTarget {
			return
		}
		content := typed.Text(ev)
		switch {
		case widget.IsKey(ev, event.KeySpace), widget.IsKey(ev, event.KeyEnter) && shown == typedKey:
			widget.Take(ev)
			if !ev.Repeat && at >= 0 && !r.isIdle(at) {
				mark(r.key(at))
				take(r.found[at])
			}
		case widget.IsKey(ev, event.KeyEnter) && p.OnSubmit != nil:
			widget.Take(ev)
			switch {
			case ev.Repeat:
			case len(chosen) < p.Min:
				k.Reveal()
			default:
				p.OnSubmit(slices.Clone(chosen))
			}
		case ev.Matches("alt+a"):
			widget.Take(ev)
			takeAll()
		case p.Filter.Show && find.key(ev):
			widget.Take(ev)
		case p.Filter.Show && content != "":
			widget.Take(ev)
			search.Current.Focus()
			input.Insert(search.Current, content)
		}
	})
	var top, status, none element.Node
	around := 0 // Lines that are not rows.
	if p.Filter.Show {
		top = find.line(th, &words)
		around++
	}
	most := max(r.lines(th), 1)
	if p.Min > 0 || p.Max > 0 || p.Filter.Show || most > multiRows {
		status = widget.Host("Status", widget.Props{Role: "status", Style: style.Style{
			Padding: style.XY(1, 0), FlexShrink: style.Off,
		}}, p.count(th, &words, len(chosen), k.Err != nil))
		around++
	}
	if len(r.found) == 0 && !p.Filter.Loading {
		none = nothing(th, p.Filter.Empty, words.NoMatches)
	}

	// The panel is the control as a whole, which is what the user leaves. The list in it has the focus.
	panel, props := panelOf(&k.Props, th, grows)
	switch {
	case k.Height != style.Auto || k.MaxHeight != style.Auto || panel.FlexGrow > 0:
	case p.Render != nil:
		panel.MaxHeight = style.Cells(multiRows + around)
	default:
		panel.Height = style.Cells(min(most, multiRows) + around)
	}
	view := rowList{
		Props: props.As("listbox"), handle: rowsRef, marked: shown, mark: mark, activate: take,
		loading: p.Filter.Loading && (top == nil || len(r.found) == 0),
		draw: func(f list.Ranked, s style.State) element.Node {
			if r.isTyped(f) {
				return optionLine(checkBox(th, p.Tone, "+", false, false),
					p.content(th, &words, r, f, s, false, false, nil))
			}
			on, sign := is[p.Options[f.Index].Value], " "
			if on {
				sign = widget.IconCheck.Glyph()
			}
			off := able && full && !on
			line := optionLine(checkBox(th, p.Tone, sign, !able || off || s.Has(style.Disabled), k.Err != nil),
				p.content(th, &words, r, f, s, on, !able || off, widget.ItemLine))
			if !off {
				return line
			}
			return widget.Host("Full", widget.Props{Style: style.Style{
				Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed,
			}}, line)
		},
	}.element(r)

	return k.Frame(widget.Host("MultiSelect", panel, top, none, view, status))
}

// count returns how many options are chosen, next to how many there have to be or can be. What an error says
// already is not said again.
func (p *MultiSelectProps[T, C, E]) count(th *style.Theme, words *widget.Words, n int, failed bool) *element.Element {
	switch {
	case n < p.Min && !failed:
		return widget.Line(words.AtLeast(n, p.Min), style.Ink{FG: th.Warning})
	case p.Max > 0 && !failed:
		return widget.Line(strconv.Itoa(n)+"/"+strconv.Itoa(p.Max), widget.Quiet(th))
	}
	return widget.Line(words.Selected(n), widget.Quiet(th))
}

// checkBox returns a box with a sign in it, which reads as one without colors, also right below another one.
func checkBox(th *style.Theme, tone style.Tone, sign string, off, invalid bool) *element.Element {
	side, mark := widget.Quiet(th), style.Ink{FG: widget.Accent(th, tone, style.Primary), Attrs: style.Bold}
	switch {
	case off:
		side, mark = style.Ink{}, style.Ink{}
	case invalid:
		side.FG = th.Danger
	}
	return widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapNone, FlexShrink: style.Off}},
		text.Span{Text: "[", Ink: side}, text.Span{Text: sign, Ink: mark}, text.Span{Text: "]", Ink: side})
}

// panelOf takes the props of a control apart that has a list and more around it: panel is for all of it, and rows for
// the list, which has the focus. With grows the panel takes the room that there is.
func panelOf(k *widget.Props, th *style.Theme, grows bool) (panel, rows widget.Props) {
	look := style.Style{MinHeight: style.Zero}
	if k.Material == style.MaterialAuto {
		// The rows go up to the edges, so this is the color of a well without a surface that has a shape or lights up.
		look.BG, _, _ = th.Paint(style.Surface{Material: style.Panel, Elevation: -1}, 0)
	}
	inner := k.Style
	if grows && inner.FlexGrow == 0 {
		inner.FlexGrow = 1
	}
	panel = widget.Props{Style: widget.Dress(look, inner), Listeners: k.Listeners, Disabled: k.Disabled}
	panel.State, panel.OnKeyDown = k.State&(style.Disabled|style.Busy), nil

	rows = *k
	rows.Listeners, rows.Style = event.Listeners{}, style.Style{FlexGrow: 1, MinHeight: style.Zero}
	rows.Tone, rows.OnKeyDown = k.Tone, k.OnKeyDown
	return panel, rows
}
