package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/state"
)

// field returns the line with the search field and with how many rows match what is in it, or nil if p has none.
func (p *pane) field(c *state.Ctx) element.Node {
	if !p.filter.Show {
		return nil
	}
	props := widget.Props{ID: widget.SuffixID(p.ID, "filter"), Ref: p.mem.field}
	props.OnKeyDown = func(ev *event.KeyEvent) {
		if p.pressInField(ev) {
			widget.Take(ev)
		}
	}
	bar := input.SearchBar{
		Props: props, Tone: p.Tone, Query: p.query, Placeholder: p.filter.Placeholder, Loading: p.filter.Loading,
		Under: barCells, Framed: true,
	}
	if p.query.Get() != "" {
		bar.Counts, bar.Found = true, p.found
	}
	return bar.Element(p.theme, widget.UseWords(c))
}

// pressInField deals with a key that was pressed in the search field. The keys that go up and down move the selection.
// Enter goes on to the rows with what was typed, and Escape without it.
func (p *pane) pressInField(ev *event.KeyEvent) bool {
	switch {
	case ev.Mod != 0:
		return false
	case ev.Key == event.KeyEnter, ev.Key == event.KeyEscape:
		if ev.Key == event.KeyEscape && p.query.Get() != "" {
			p.query.Set("")
		}
		p.mem.host.Current.Focus()
		return true
	case widget.IsRowKey(ev):
		return p.press(ev, false, false)
	}
	return false
}
