package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Currency is the currency that prices are shown in.
var Currency = state.NewContext("EUR")

// PriceProps are the props of a Price.
type PriceProps struct{ Amount string }

// Price finds out by itself which currency it is in.
var Price = component.New(renderPrice)

func renderPrice(c *state.Ctx, p PriceProps) element.Node {
	return component.Text(p.Amount + " " + state.Use(c, Currency))
}

// Shop sets the currency for the prices inside of its panel.
// The price below is outside, and has the initial one.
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
