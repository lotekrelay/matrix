package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Where the library is on the web.
const (
	aboutDocs   = "https://pkg.go.dev/github.com/lotekrelay/matrix"
	aboutSource = "https://github.com/lotekrelay/matrix"
)

// About is what the cover of the guide says below its rain: the
// name of the library, from black to green, and below it where
// its documentation and its code are.
var About = component.View(func(c *state.Ctx) element.Node {
	theme := state.Use(c, app.Theme)
	name := []rune("Matrix")
	dark := style.Mix(theme.Primary, style.Black, 0.55) // As dark as still reads on the page.
	letters := make([]text.Span, len(name))
	for i, letter := range name {
		share := float64(i) / float64(len(name)-1)
		letters[i] = text.Span{Text: string(letter), Ink: style.Ink{
			FG: style.Mix(dark, theme.Primary, share), Attrs: style.Bold,
		}}
	}
	link := func(url string) element.Node {
		return component.RichText(component.Props{TextWrap: style.WrapTruncate},
			text.Span{Text: url, Ink: style.Ink{FG: theme.FGSecondary, Link: url}})
	}
	return component.Col(component.Props{
		Gap: 1, FlexGrow: 1,
		AlignItems: style.Center, JustifyContent: style.Center,
	},
		component.RichText(component.Props{TextWrap: style.WrapNone}, letters...),
		component.Col(component.Props{AlignItems: style.Center},
			link(aboutDocs), link(aboutSource)),
	)
})
