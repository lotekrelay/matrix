package choice

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// RadioGroupProps are the props of a component.RadioGroup.
type RadioGroupProps[T comparable, C any, E widget.EntryShape[C]] struct {
	widget.Field[T]
	Choices[T, C, E]
}

// RadioGroup is component.RadioGroup.
func RadioGroup[T comparable, C any, E widget.EntryShape[C]](p RadioGroupProps[T, C, E]) *element.Element {
	return widget.Render("RadioGroup", p.Key, renderRadioGroup[T, C, E], p)
}

func renderRadioGroup[T comparable, C any, E widget.EntryShape[C]](
	c *state.Ctx, p RadioGroupProps[T, C, E],
) element.Node {
	k := widget.UseField(c, p.Field, p.isMissing)
	th, words := k.Theme, widget.UseWords(c)
	marked, mark := state.UseState(c, "")
	query, field := useQuery(c, &p.Filter, mark)
	group, search := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)

	chosen, off := p.indexOf(k.Value.Get()), k.Disabled || k.State.Has(style.Disabled)
	r := useRows(c, p.source(), &p.Filter, query.Get(), p.OnCustom != nil && !k.ReadOnly)
	// The mark is on the option that is chosen if that shows, unless the user has gone on to the row for what is typed,
	// which is not chosen by that.
	at := r.at(marked, chosen)
	if row := r.rowOf(chosen); chosen >= 0 && row >= 0 && r.key(at) != typedKey {
		at = row
	}

	take := func(row int) {
		if row < 0 || r.isIdle(row) {
			return
		}
		mark(r.key(row))
		if f := r.found[row]; r.isTyped(f) {
			p.OnCustom(r.typed)
		} else if f.Index != chosen {
			k.Value.Set(p.Options[f.Index].Value)
		}
	}
	move := func(by int) {
		to := widget.Step(len(r.found), at, by, true, r.isIdle)
		if to < 0 {
			return
		}
		if mark(r.key(to)); !r.isTyped(r.found[to]) {
			take(to)
		}
	}
	find := finder{
		rows: r, field: search, control: group, id: p.ID, tone: p.Tone, query: field,
		placeholder: p.Filter.Placeholder,
		move:        func(ev *event.KeyEvent) { move(widget.NavKey(ev, len(r.found), len(r.found), false)) },
		take: func() bool {
			if r.key(at) != typedKey {
				return false
			}
			take(at)
			return true
		},
	}
	k.Keys(func(ev *event.KeyEvent) {
		if ev.Target != ev.CurrentTarget {
			return
		}
		by := widget.NavKey(ev, len(r.found), len(r.found), true)
		switch {
		case widget.IsKey(ev, event.KeyLeft):
			by = -1
		case widget.IsKey(ev, event.KeyRight):
			by = 1
		}
		switch {
		case by != 0:
			widget.Take(ev)
			move(by)
		case widget.IsKey(ev, event.KeySpace), widget.IsKey(ev, event.KeyEnter) && r.key(at) == typedKey,
			// Without a form to submit, Enter chooses like Space does.
			widget.IsKey(ev, event.KeyEnter) && !k.InForm() && r.index(at) != chosen:
			widget.Take(ev)
			if !ev.Repeat {
				take(at)
			}
		case p.Filter.Show && find.key(ev):
			widget.Take(ev)
		}
	})

	content, box := widget.SplitContent(k.Style)
	across := content.FlexDirection == style.Row || content.FlexDirection == style.RowReverse
	// Options below each other have a line between them, as those of a form on a page have space, where there is
	// room for that. So does the label above them, and the heading of a group.
	room := style.Cells(widget.Spaced(th, 0, 1, 1))
	look := style.Style{FlexShrink: style.Off, Gap: room}
	if across {
		look, room = style.Style{FlexWrap: style.On, ColumnGap: 3, FlexShrink: style.Off}, style.Zero
	}
	look = style.Merge(look, content)

	var sections []element.Node
	var options []element.Node
	heading := ""
	end := func() {
		if len(options) == 0 {
			return
		}
		var title element.Node
		if heading != "" {
			title = widget.Line(heading, style.Ink{FG: th.FGSecondary, Attrs: style.Bold})
		}
		sections = append(sections, widget.Host("Group", widget.Props{Label: heading, Style: style.Style{
			FlexShrink: style.Off, Gap: room,
		}}, title, widget.Host("Options", widget.Props{Style: look}, options...)))
		options = nil
	}
	for row, f := range r.found {
		label := r.typed
		if !r.isTyped(f) {
			item := r.item(f.Index)
			if label = item.Label; r.search == "" && item.Group != heading {
				end()
				heading = item.Group
			}
		}
		is := f.Index == chosen
		options = append(options, widget.Render("Radio", r.key(row), renderRadio, radio{
			group: group, marked: row == at, chosen: is, typed: r.isTyped(f), idle: r.isIdle(row), label: label,
			tone: p.Tone, invalid: k.Err != nil, take: func() { take(row) },
			draw: func(s style.State) element.Node { return p.content(th, &words, r, f, s, is, off, radioLine) },
		}))
	}
	end()

	var top, last element.Node
	if p.Filter.Show {
		top = find.line(th, &words)
	}
	switch {
	case p.Filter.Loading:
		last = widget.Spinner(widget.SpinnerProps{Props: widget.Props{Label: words.Loading}})
	case len(r.found) == 0:
		last = nothing(th, p.Filter.Empty, words.NoMatches)
	}

	props := k.Props.As("radiogroup")
	props.Focusable = true
	props.Ref = state.JoinRefs[*element.Host](k.Ref, group)
	own := style.Style{Gap: style.Cells(widget.Spaced(th, 0, 0, 1))}
	if k.HasLabel() {
		own.Padding.Top = room
	}
	if k.HasMessage() {
		own.Padding.Bottom = room
	}
	props.Style = widget.Dress(own, box)
	return k.Frame(widget.Host("RadioGroup", props,
		top, widget.Host("Groups", widget.Props{Style: style.Style{
			Gap: style.Cells(widget.Spaced(th, 0, 2, 2)), FlexShrink: style.Off,
		}}, sections...), last))
}

// radio is the props of an option in a radio group.
type radio struct {
	group   *state.RefObject[*element.Host]
	marked  bool // The keys are on it.
	chosen  bool
	typed   bool // It stands for what is typed.
	idle    bool
	invalid bool
	label   string
	tone    style.Tone
	take    func()
	draw    func(s style.State) element.Node
}

func renderRadio(c *state.Ctx, p radio) element.Node {
	th := widget.UseTheme(c)
	ref := state.UseRef[*element.Host](c, nil)
	around := state.Use(c, state.Select(element.WatchState(p.group), func(s style.State) style.State {
		return s & (style.FocusVisible | style.FocusWithin | style.Focused | style.Disabled)
	}))
	accent := widget.Accent(th, p.tone, style.Primary)
	// From the search field the keys go to the options as well.
	inside := around&(style.FocusWithin|style.Focused) == style.FocusWithin
	keyed := p.marked && (around.Has(style.FocusVisible) || inside)

	idle := p.idle || around.Has(style.Disabled)
	dot, ink := "○", widget.Quiet(th)
	if p.invalid {
		ink.FG = th.Danger
	}
	switch {
	case p.typed:
		dot, ink = "+", style.Ink{FG: accent, Attrs: style.Bold}
	case p.chosen:
		dot, ink = "●", style.Ink{FG: accent}
	}
	look := style.Style{
		FlexDirection: style.Row, Gap: 1, MaxWidth: style.Full, AlignSelf: style.Start,
		MouseShape: style.MouseShapePointer,
		When: style.When{
			style.Hovered:  {Ink: style.Ink{FG: th.FGHighlight}},
			style.Disabled: {Ink: style.Ink{FG: th.FGDisabled}, MouseShape: style.MouseShapeNotAllowed},
		},
	}
	// The option that the keys are on shows it in its mark, as the focus is on the circle of a radio button on a page
	// and not on its label.
	if idle {
		ink = style.Ink{}
	} else if keyed {
		ink = style.Ink{FG: accent, Attrs: style.Bold}
	}
	s := style.Selected.If(p.chosen) | style.Disabled.If(p.idle)
	return widget.Host("Radio", widget.Props{
		Ref: ref, Role: "radio", Label: p.label, State: s, Style: look,
		Listeners: event.Listeners{Handlers: event.Handlers{OnClick: func(*event.MouseEvent) { p.take() }}},
	}, widget.Fixed(dot, ink), p.draw(s|style.Focused.If(keyed)|state.Use(c, element.WatchState(ref))&style.Hovered))
}

// radioLine is [widget.ItemLine] for an option that is not as wide as others, so that what there is to say about it
// comes right after its label.
func radioLine(th *style.Theme, i *widget.Item, matches []text.Range) *element.Element {
	var description element.Node
	if i.Description != "" {
		description = widget.Line(i.Description, widget.QuietIn(th, i.Disabled))
	}
	return element.Fragment(widget.ItemHead(th, i, style.Ink{}, matches), description)
}
