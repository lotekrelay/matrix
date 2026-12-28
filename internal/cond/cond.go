// Package cond has the rules behind the conditions of a style that are made by a function. A condition that is a plain
// value, such as a state, has no rule and stands for itself.
package cond

import (
	"slices"
	"sync"
)

// Kind is what a Rule asks for.
type Kind uint8

// Kinds of rules.
const (
	MinWidth  Kind = iota // The parent offers at least Cells columns.
	MaxWidth              // The parent offers at most Cells columns.
	MinHeight             // The parent offers at least Cells rows.
	MaxHeight             // The parent offers at most Cells rows.
	AnyOf                 // One of the Parts is met. Without any it is never met.
	NotOf                 // The only one of the Parts is not met.
)

// Rule is what has to be the case for a condition to be met. Rules that ask for the same compare equal.
type Rule struct {
	Kind  Kind
	Cells int // Columns or rows of a rule about space.
	parts *parts
}

// Ruled is a condition that has a Rule: a Rule, or a struct that embeds one.
type Ruled interface {
	Ruling() Rule
}

// Ruling returns r, which is what has to be the case for a condition that embeds it to be met.
func (r Rule) Ruling() Rule { return r }

// Parts returns the conditions that an AnyOf or a NotOf is made of: values such as a style.State, or a Ruled. They must
// not be changed.
func (r Rule) Parts() []any {
	if r.parts == nil {
		return nil
	}
	return r.parts.list
}

// Space returns a rule about the space that the parent offers.
func Space(kind Kind, cells int) Rule {
	return Rule{Kind: kind, Cells: cells}
}

// Any returns the condition that is met where one of conditions is, with ruled to make one of a rule. An Any among them
// is taken apart, and what is there twice counts once. If that leaves a single condition, it is that one.
func Any[C any](conditions []C, ruled func(Rule) C) C {
	all := &none
	for _, c := range conditions {
		r, ok := any(c).(Ruled)
		if !ok || r.Ruling().Kind != AnyOf {
			all = all.with(c)
			continue
		}
		for _, part := range r.Ruling().Parts() {
			all = all.with(part)
		}
	}
	if len(all.list) == 1 {
		return all.list[0].(C)
	}
	return ruled(Rule{Kind: AnyOf, parts: all})
}

// Not returns the condition that is met where c is not, with ruled to make one of a rule.
func Not[C any](c C, ruled func(Rule) C) C {
	if r, ok := any(c).(Ruled); ok && r.Ruling().Kind == NotOf {
		return r.Ruling().Parts()[0].(C)
	}
	return ruled(Rule{Kind: NotOf, parts: none.with(c)})
}

// parts is a list of different conditions. There is one for the same conditions in the same order, so that rules made
// of them can be compared.
type parts struct {
	list []any
}

// none is the list that every other one starts from.
var none parts

// extension is what a list becomes another one with.
type extension struct {
	of   *parts
	with any
}

var extended struct {
	sync.RWMutex
	parts map[extension]*parts
}

// with returns the list of what is in p and c.
func (p *parts) with(c any) *parts {
	if c == nil || slices.Contains(p.list, c) {
		return p
	}
	key := extension{of: p, with: c}
	extended.RLock()
	longer := extended.parts[key]
	extended.RUnlock()
	if longer != nil {
		return longer
	}
	extended.Lock()
	defer extended.Unlock()
	if longer = extended.parts[key]; longer == nil {
		longer = &parts{list: append(slices.Clip(p.list), c)}
		if extended.parts == nil {
			extended.parts = make(map[extension]*parts)
		}
		extended.parts[key] = longer
	}
	return longer
}
