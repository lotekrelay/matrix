package guide

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// mostHappenings caps the number of recent events kept in the behavior panel.
const mostHappenings = 50

// behavior records an example's render metrics and recent events since mount.
// It lives in an external [state.Store] read only by the behavior panel so
// logging events never triggers a re-render of the example.
type behavior struct {
	renders int
	took    time.Duration // Duration of the most recent render.
	events  []happening   // Most recent first.
}

// happening describes a single event observed inside an example.
type happening struct {
	what   string // Event kind, such as "key" or "click".
	detail string // Key name, clipboard text, or non-left mouse button.
	target string // Resolved target element name.
	times  int    // Consecutive repeat count.
}

func (b behavior) rendered(p element.Profile) behavior {
	b.renders++
	b.took = p.Actual
	return b
}

// happened prepends h to b.events, coalescing consecutive duplicates and
// capping the list at mostHappenings.
func (b behavior) happened(h happening) behavior {
	h.times = 1
	rest := b.events
	if len(rest) > 0 && rest[0].what == h.what && rest[0].detail == h.detail && rest[0].target == h.target {
		h.times, rest = rest[0].times+1, rest[1:]
	}
	b.events = slices.Concat([]happening{h}, rest[:min(len(rest), mostHappenings-1)])
	return b
}

// listenIn returns capture-phase listeners that log events delivered to an
// example's subtree. Capture phase is used because controls stop propagation
// of events they handle during bubbling.
func listenIn(log *state.Store[behavior]) event.Listeners {
	tell := func(what, detail string, at *event.Propagation) {
		h := happening{what: what, detail: detail, target: targetOf(at.Target, at.CurrentTarget)}
		log.Update(func(b behavior) behavior { return b.happened(h) })
	}
	mouse := func(what string) func(*event.MouseEvent) {
		return func(ev *event.MouseEvent) { tell(what, buttons[ev.Button], &ev.Propagation) }
	}
	focus := func(what string) func(*event.FocusEvent) {
		return func(ev *event.FocusEvent) { tell(what, "", &ev.Propagation) }
	}
	clipboard := func(what string) func(*event.ClipboardEvent) {
		return func(ev *event.ClipboardEvent) { tell(what, fmt.Sprintf("%q", ev.Text), &ev.Propagation) }
	}
	drag := func(what string) func(*event.DragEvent) {
		return func(ev *event.DragEvent) { tell(what, "", &ev.Propagation) }
	}
	return event.Listeners{Capture: event.Handlers{
		OnKeyDown:     func(ev *event.KeyEvent) { tell("key", ev.String(), &ev.Propagation) },
		OnMouseDown:   mouse("press"),
		OnClick:       mouse("click"),
		OnDoubleClick: mouse("double click"),
		OnContextMenu: mouse("menu"),
		OnWheel:       func(ev *event.WheelEvent) { tell("wheel", "", &ev.Propagation) },
		OnFocus:       focus("focus"),
		OnBlur:        focus("blur"),
		OnCopy:        clipboard("copy"),
		OnCut:         clipboard("cut"),
		OnPaste:       clipboard("paste"),
		OnDragStart:   drag("drag"),
		OnDragEnd:     drag("drag end"),
		OnDrop:        drag("drop"),
	}}
}

// buttons maps non-default mouse buttons to display names; left clicks are left unlabeled.
var buttons = map[event.MouseButton]string{event.MouseMiddle: "middle", event.MouseRight: "right"}

// targetOf returns a display name for host, walking up to around to find the
// nearest ancestor with a role or label (for example, resolving a button's
// inner text node to the button itself).
func targetOf(host, around *element.Host) string {
	for named := host; named != nil && named != around; named = named.Parent() {
		if named.Role() != "" || named.Label() != "" {
			return nameOf(named)
		}
	}
	return nameOf(host)
}

// nameOf formats host's role and label, falling back to its tag when it has no role.
func nameOf(host *element.Host) string {
	role, label := host.Role(), host.Label()
	switch {
	case role == "" && label == "":
		return host.Tag() + " (unlabeled)"
	case label == "":
		return role
	}
	return fmt.Sprintf("%s %q", cmp.Or(role, host.Tag()), label)
}

type behaviorProps struct {
	log *state.Store[behavior]
}

type renderProps struct {
	log *state.Store[behavior]
}

// renderCount displays the example's render count and last render duration in
// the behavior panel header.
var renderCount = component.New(func(c *state.Ctx, props renderProps) element.Node {
	theme := state.Use(c, app.Theme)
	seen := state.Use(c, props.log)
	says := "Not rendered" // Static element trees without components never trigger OnRender.
	switch {
	case seen.renders == 1:
		says = "1 render · " + seen.took.Round(time.Microsecond).String()
	case seen.renders > 1:
		says = strconv.Itoa(seen.renders) + " renders · " + seen.took.Round(time.Microsecond).String()
	}
	return component.Text(says, style.Style{FG: theme.FGSecondary, TextWrap: style.WrapNone})
})

// nameCells is the fixed column width for the event-kind label in behaviorView.
const nameCells = 10

// behaviorView lists the currently focused element followed by recent events in
// reverse chronological order.
var behaviorView = component.New(func(c *state.Ctx, props behaviorProps) element.Node {
	theme := state.Use(c, app.Theme)
	seen := state.Use(c, props.log)
	focused := "none"
	if host := state.Use(c, app.ActiveElement); host != nil {
		focused = nameOf(host)
	}

	quiet := style.Style{FG: theme.FGSecondary, TextWrap: style.WrapTruncate}
	var rows []element.Node
	row := func(name style.Style, what, says, more string) {
		if len(rows) > 0 {
			rows = append(rows, component.Divider(component.Props{}))
		}
		rows = append(rows, component.Row(component.Props{Gap: 2, FlexShrink: style.Off},
			component.Text(what, name, style.Style{Width: nameCells, FlexShrink: style.Off}),
			component.Text(says, style.Style{FlexGrow: 1, FlexBasis: style.Zero, TextWrap: style.WrapTruncate}),
			component.Text(more, quiet, style.Style{FlexShrink: style.Off}),
		))
	}
	row(quiet, "Focus", focused, "")
	for i, h := range seen.events {
		name := quiet
		if i == 0 {
			name.FG = theme.Primary // Highlight the most recent event.
		}
		times := ""
		if h.times > 1 {
			times = fmt.Sprintf("×%d", h.times)
		}
		row(name, h.what, strings.TrimSpace(h.detail+"  "+h.target), times)
	}
	return component.ScrollView(component.ScrollViewProps{ID: "guide-behavior", Label: "Behavior"},
		component.Col(component.Props{Padding: style.Edges{Right: 2}, FlexShrink: style.Off}, rows...))
})
