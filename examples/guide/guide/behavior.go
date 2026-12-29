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

// mostHappenings is how many events the behavior panel remembers.
const mostHappenings = 50

// behavior is what an example has done since it was mounted. It is kept in a [state.Store] outside of the example:
// only the panel that shows it reads the store, so telling it something never renders the example.
type behavior struct {
	renders int
	took    time.Duration // By the last render.
	events  []happening   // The latest first.
}

// happening is an event that has reached the example.
type happening struct {
	what   string // What happened, such as "key".
	detail string // The key, or the button if it is not the left one.
	target string // The element it was for.
	times  int    // How often in a row.
}

// rendered returns b after a render of the example.
func (b behavior) rendered(p element.Profile) behavior {
	b.renders++
	b.took = p.Actual
	return b
}

// happened returns b after an event. One that is the same as the last counts up.
func (b behavior) happened(h happening) behavior {
	h.times = 1
	rest := b.events
	if len(rest) > 0 && rest[0].what == h.what && rest[0].detail == h.detail && rest[0].target == h.target {
		h.times, rest = rest[0].times+1, rest[1:]
	}
	b.events = slices.Concat([]happening{h}, rest[:min(len(rest), mostHappenings-1)])
	return b
}

// listenIn returns handlers that write down what reaches the elements inside of the one that has them. They are for the
// way down: a control keeps the events that it has a use for from going back up.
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

// buttons has the names of the buttons that are worth a word. An event of the mouse is for the left one otherwise.
var buttons = map[event.MouseButton]string{event.MouseMiddle: "middle", event.MouseRight: "right"}

// targetOf returns the name of the element that an event is for. Something without a role and a label, such as the text
// on a button, goes by what it is in, but not beyond the element around.
func targetOf(host, around *element.Host) string {
	for named := host; named != nil && named != around; named = named.Parent() {
		if named.Role() != "" || named.Label() != "" {
			return nameOf(named)
		}
	}
	return nameOf(host)
}

// nameOf returns the role and the label of host. In place of a role that it does not have there is its tag.
func nameOf(host *element.Host) string {
	role, label := host.Role(), host.Label()
	switch {
	case role == "" && label == "":
		return host.Tag() + " without a label"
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

// renderCount says how often the example has rendered and how long the last time took. It stands at the end of the
// line with the title of the behavior, as the count of a list stands beside its heading.
var renderCount = component.New(func(c *state.Ctx, props renderProps) element.Node {
	theme := state.Use(c, app.Theme)
	seen := state.Use(c, props.log)
	says := "Not rendered" // An example without a component of its own has nothing to render.
	switch {
	case seen.renders == 1:
		says = "1 render · " + seen.took.Round(time.Microsecond).String()
	case seen.renders > 1:
		says = strconv.Itoa(seen.renders) + " renders · " + seen.took.Round(time.Microsecond).String()
	}
	return component.Text(says, style.Style{FG: theme.FGSecondary, TextWrap: style.WrapNone})
})

// nameCells is the cells for what a row of the behavior is about, before what it says.
const nameCells = 10

// behaviorView shows what an example does as it is used, as a table: a row for each thing there is to know, with a
// thin line between two of them. First where the focus is, then the events that have reached the example, the latest
// first.
var behaviorView = component.New(func(c *state.Ctx, props behaviorProps) element.Node {
	theme := state.Use(c, app.Theme)
	seen := state.Use(c, props.log)
	focused := "nothing"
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
			name.FG = theme.Primary // The one that has just happened.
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
