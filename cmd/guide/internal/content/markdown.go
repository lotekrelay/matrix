package content

import (
	"cmp"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Document renders Markdown and displays the URL of the last clicked link.
var Document = component.View(func(c *state.Ctx) element.Node {
	url, setURL := state.UseState(c, "")

	return component.Col(component.Props{Gap: 1},
		component.Text("Clicked: "+cmp.Or(url, "nothing yet")),
		component.Markdown(component.MarkdownProps{
			Content: recipe, OnLinkClick: setURL,
		}),
	)
})

const recipe = `### Flatbread
1. Mix and ` + "`knead`" + ` [good flour](https://example.com/flour).
2. Bake it.
   > But **not too long**.

| Flour | Water |
|-------|------:|
| 250 g | 160 g |
`

// DocumentCode toggles line numbers and wrapping for code blocks in Markdown.
var DocumentCode = component.View(func(c *state.Ctx) element.Node {
	numbers, setNumbers := state.UseState(c, true)
	wrap, setWrap := state.UseState(c, false)

	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{ColumnGap: 2, FlexWrap: style.On},
			component.Checkbox(component.ToggleProps{
				Label: "Line numbers",
				Value: state.Bind(numbers, setNumbers),
			}),
			component.Checkbox(component.ToggleProps{
				Label: "Wrap code",
				Value: state.Bind(wrap, setWrap),
			}),
		),
		component.Markdown(component.MarkdownProps{
			Content:     install,
			LineNumbers: numbers, WrapCode: wrap,
		}),
	)
})

const install = `### Build it

~~~sh
git clone https://example.com/tools/oven.git
cd oven && make build
~~~
`
