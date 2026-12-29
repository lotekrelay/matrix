package content

import (
	"cmp"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Document shows a document and tells what link was clicked.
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
