package content

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// phrase is the props of a text with links in it, which are those in the ink of its spans.
type phrase struct {
	widget.Props
	spans  []text.Span
	titles map[string]string // What there is to say about a link, by its URL.
	open   func(url string)
}

// element returns the text.
func (p phrase) element() *element.Element {
	for i := range p.spans {
		if p.spans[i].Link != "" {
			return widget.Render("Text", p.Key, renderPhrase, p)
		}
	}
	return widget.RichText(p.Props, p.spans...)
}

// press is where a mouse button went down, and on what link.
type press struct {
	at  style.Point
	url string
}

func renderPhrase(c *state.Ctx, p phrase) element.Node {
	// The mouse is over a part of the element, which no condition in its style can tell.
	over, setOver := state.UseState(c, "")
	pressed := state.UseRef(c, press{})
	props := p.Props
	if over != "" {
		props.MouseShape = style.MouseShapePointer
		props.Tooltip = p.titles[over]
	}
	props.OnMouseMove = func(ev *event.MouseEvent) { setOver(linkAt(ev.CurrentTarget, ev.Point)) }
	props.OnMouseLeave = func(*event.MouseEvent) { setOver("") }
	props.OnMouseDown = func(ev *event.MouseEvent) {
		pressed.Current = press{ev.Point, linkAt(ev.CurrentTarget, ev.Point)}
	}
	props.OnClick = func(ev *event.MouseEvent) {
		// With the mouse moved in between it was to select some of the text.
		url := linkAt(ev.CurrentTarget, ev.Point)
		if url != "" && pressed.Current == (press{ev.Point, url}) {
			ev.StopPropagation()
			p.open(url)
		}
	}
	return widget.RichText(props, p.spans...)
}

// linkAt returns the URL of the link that the text in host shows in a cell of the screen, or "".
func linkAt(host *element.Host, cell style.Point) string {
	n := handle.NodeOf(host)
	if n == nil {
		return ""
	}
	offset := n.TextOffset(cell)
	at, width, ok := n.TextCell(offset)
	if !ok || cell.Y != at.Y || cell.X < at.X || cell.X >= at.X+width {
		return ""
	}
	for _, span := range n.Attrs().Text {
		if offset < len(span.Text) {
			return span.Link
		}
		offset -= len(span.Text)
	}
	return ""
}
