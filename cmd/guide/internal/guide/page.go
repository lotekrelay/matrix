package guide

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// proseWidth caps line length in the prose column for readability.
const proseWidth = 100

type pageProps struct {
	page     *page
	example  int
	whole    bool
	behavior bool
	pick     func(example int)
}

// pageView renders a guide page with its prose and example switcher.
var pageView = component.New(func(c *state.Ctx, props pageProps) element.Node {
	p := props.page
	fit := state.Use(c, state.Select(app.Viewport, fitOf))
	first := partRead
	if p.Cover != nil {
		first = partPreview // Cover pages have no prose tab.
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

// reading wraps prose and inline code in a single vertically scrolling column,
// reserving right padding so the scrollbar does not overlap text.
func reading(scroll state.Binding[style.Point], content ...element.Node) *element.Element {
	return component.ScrollView(component.ScrollViewProps{
		ID: "guide-read", Label: "Text", Scroll: scroll,
		FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero, MinHeight: style.Zero,
	}, component.Col(component.Props{Gap: 1, Padding: style.Edges{Right: 2}, FlexShrink: style.Off}, content...))
}

// picker renders a tab bar for switching between multiple examples on a page.
// Only the active example is mounted, resetting its state when selected again.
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

// fit describes how an example's prose, code, and preview are arranged for the
// current viewport size.
type fit uint8

const (
	fitTabs    fit = iota // Single tabbed pane for prose, preview, and code.
	fitStacked            // Prose/code tabs above the live preview.
	fitBeside             // Scrolling prose+code column beside the live preview.
)

// fitOf chooses a layout breakpoint from the full terminal size rather than the
// page's inner width so dragging the sidebar split does not remount the example.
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
