package guide

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// proseWidth is the most cells for a line of prose. Longer ones are hard to follow back.
const proseWidth = 100

type pageProps struct {
	page     *page
	example  int
	whole    bool
	behavior bool
	pick     func(example int)
}

// pageView is a page: what it says, and one of its examples.
var pageView = component.New(func(c *state.Ctx, props pageProps) element.Node {
	p := props.page
	fit := state.Use(c, state.Select(app.Viewport, fitOf))
	first := partRead
	if p.Cover != nil {
		first = partPreview // A cover has nothing to read.
	}
	part := state.UseBinding(c, state.Default(first))
	scroll := state.UseBinding(c, state.Default(style.Point{}))

	prose := component.Markdown(component.MarkdownProps{Content: p.prose, MaxWidth: proseWidth, FlexShrink: style.Off})
	show := func(i int) element.Node {
		x := &p.examples[i]
		return exampleView(exampleProps{
			example: x, prose: prose, cover: p.Cover, aside: p.Aside, scroll: scroll, fit: fit, part: part,
			whole:    props.whole,
			behavior: props.behavior,
		}).Key(x.key)
	}
	var body element.Node
	switch {
	case len(p.examples) == 0:
		body = reading(scroll, prose)
	case len(p.examples) == 1:
		body = show(0)
	default:
		body = picker(p.examples, props.example, props.pick, show)
	}
	return component.Col(component.Props{
		FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
	}, body)
})

// reading returns what there is to read, which scrolls as a page does: all of it together, with one scrollbar. The
// last cells of a line stay free for that, so that it is not on what is read.
func reading(scroll state.Binding[style.Point], content ...element.Node) *element.Element {
	return component.ScrollView(component.ScrollViewProps{
		ID: "guide-read", Label: "Text", Scroll: scroll,
		FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
	}, component.Col(component.Props{Gap: 1, Padding: style.Edges{Right: 2}, FlexShrink: style.Off}, content...))
}

// picker shows one of several examples, and a bar to change between them. An example is mounted when it is picked, so
// it starts over each time.
func picker(examples []example, picked int, pick func(int), show func(int) element.Node) element.Node {
	panels := make([]component.Panel, len(examples))
	for i, x := range examples {
		panels[i] = component.Panel{ID: x.key, Label: x.Title}
	}
	panels[picked].Content = show(picked)
	return component.Tabs(component.TabsProps{
		Label: "Examples", Panels: panels, FlexGrow: 1, FlexBasis: style.Zero, MinHeight: style.Zero,
		Selected: state.Bind(panels[picked].ID, func(id string) {
			for i := range panels {
				if panels[i].ID == id {
					pick(i)
				}
			}
		}),
	})
}

// fit is how the parts of an example share the space there is. The preview comes first: it has at least half of the
// space wherever it shows, and the rest is for what there is to read.
type fit uint8

const (
	fitTabs    fit = iota // The text, the preview or the code.
	fitStacked            // The text or the code, and the preview below.
	fitBeside             // The text above the code, and the preview beside them.
)

// fitOf goes by the size of the terminal and not by the room that the page has: a change from one fit to another
// starts the example over.
func fitOf(terminal style.Size) fit {
	switch {
	case terminal.W >= 136 && terminal.H >= 28:
		return fitBeside
	case terminal.W >= 72 && terminal.H >= 28:
		return fitStacked
	default:
		return fitTabs
	}
}
