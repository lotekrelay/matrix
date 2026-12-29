package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Animal is an item with others below it.
type Animal struct {
	Name  string
	Kinds []Animal
}

var animals = []Animal{
	{"Mammals", []Animal{
		{"Cats", []Animal{{"Lion", nil}, {"Lynx", nil}}},
		{"Whales", []Animal{{"Orca", nil}, {"Narwhal", nil}}},
	}},
	{"Birds", []Animal{
		{"Owls", []Animal{{"Barn owl", nil}}}, {"Penguins", nil},
	}},
	{"Reptiles", []Animal{{"Geckos", nil}, {"Turtles", nil}}},
}

// Animals is a tree. The items are its roots, and Expanded
// has the keys of the branches that are open.
func Animals() element.Node {
	name := func(a Animal) string { return a.Name }
	return component.Tree(component.TreeProps[Animal]{
		Label: "Animals", Height: style.Full,
		Items: animals, ItemKey: name, ItemText: name,
		Children: func(a Animal) []Animal { return a.Kinds },
		Expanded: state.Default([]string{"Mammals", "Cats"}),
		Branches: style.FrameRounded,
	})
}
