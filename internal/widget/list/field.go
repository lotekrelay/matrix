package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/state"
)

// field renders the search bar and match count, or returns nil when filtering is hidden.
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

// pressInField handles key events inside the search input. Row navigation keys
// move the selection, Enter returns focus to the list keeping the query, and
// Escape clears the query and returns focus to the list.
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
