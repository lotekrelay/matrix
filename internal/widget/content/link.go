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

// phrase configures rich text whose spans may carry clickable link URLs.
type phrase struct {
	widget.Props
	spans  []text.Span
	titles map[string]string // optional tooltip text keyed by URL
	open   func(url string)
}

// element returns a plain RichText when no span has a link, avoiding hover and click state.
func (p phrase) element() *element.Element {
	for i := range p.spans {
		if p.spans[i].Link != "" {
			return widget.Render("Text", p.Key, renderPhrase, p)
		}
	}
	return widget.RichText(p.Props, p.spans...)
}

// press records the cell and link URL from a mouse-down event.
type press struct {
	at  style.Point
	url string
}

func renderPhrase(c *state.Ctx, p phrase) element.Node {
	// Track hovered links in state because hover style conditions cannot target individual spans.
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
		// Ignore releases at a different cell so text-selection drags do not trigger links.
		url := linkAt(ev.CurrentTarget, ev.Point)
		if url != "" && pressed.Current == (press{ev.Point, url}) {
			ev.StopPropagation()
			p.open(url)
		}
	}
	return widget.RichText(props, p.spans...)
}

// linkAt returns the link URL rendered at screen cell inside host, or "".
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
