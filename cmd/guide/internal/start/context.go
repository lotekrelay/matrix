package start

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Currency provides the currency code used by [Price] components.
var Currency = state.NewContext("EUR")

// PriceProps configures a [Price] component.
type PriceProps struct{ Amount string }

// Price displays an amount formatted with the active [Currency] context.
var Price = component.New(renderPrice)

func renderPrice(c *state.Ctx, p PriceProps) element.Node {
	return component.Text(p.Amount + " " + state.Use(c, Currency))
}

// Shop provides a selected [Currency] to prices inside its panel,
// while the price below reads the context's default value.
var Shop = component.View(func(c *state.Ctx) element.Node {
	currency := state.UseBinding(c, state.Default("USD"))

	return component.Col(component.Props{Gap: 1},
		component.Select(component.SelectProps[string]{
			Label: "Currency", Value: currency,
			Options: []component.Choice[string]{
				{Label: "Dollar", Value: "USD"},
				{Label: "Yen", Value: "JPY"},
				{Label: "Krone", Value: "NOK"},
			},
		}),
		element.Provide(Currency, currency.Get(),
			component.Box(component.Props{
				Material: style.Panel, Padding: style.XY(2, 0),
			},
				Price(PriceProps{Amount: "12"}),
				Price(PriceProps{Amount: "80"}),
			),
		),
		Price(PriceProps{Amount: "7"}),
	)
})

// Context selectors that re-render subscribers only when their derived values change.
var (
	scheme = state.Select(app.Theme,
		func(t style.Theme) string { return t.Scheme.String() })
	wide = state.Select(app.Viewport,
		func(s style.Size) bool { return s.W >= 120 })
)

// Surroundings subscribes to derived context selectors and re-renders
// only when the color scheme changes or viewport width crosses 120 columns.
var Surroundings = component.View(func(c *state.Ctx) element.Node {
	width := "narrow"
	if state.Use(c, wide) {
		width = "wide"
	}
	return component.Text(
		"A " + width + " terminal, " + state.Use(c, scheme))
})
