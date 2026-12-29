// Package cond defines composable rules for style conditions built by functions.
// Plain value conditions, such as a style state, carry no rule and match directly.
package cond

import (
	"slices"
	"sync"
)

// Kind identifies the check performed by a [Rule].
type Kind uint8

// Rule kinds.
const (
	MinWidth  Kind = iota // Parent offers at least Cells columns.
	MaxWidth              // Parent offers at most Cells columns.
	MinHeight             // Parent offers at least Cells rows.
	MaxHeight             // Parent offers at most Cells rows.
	AnyOf                 // At least one condition in Parts matches (false when empty).
	NotOf                 // Single condition in Parts does not match.
)

// Rule describes when a style condition matches.
// Identical rules compare equal with ==.
type Rule struct {
	Kind  Kind
	Cells int // Column or row threshold for size rules.
	parts *parts
}

// Ruled is implemented by conditions backed by a [Rule], including [Rule] itself
// and structs that embed it.
type Ruled interface {
	Ruling() Rule
}

// Ruling returns r so [Rule] and structs embedding it implement [Ruled].
func (r Rule) Ruling() Rule { return r }

// Parts returns the child conditions of an [AnyOf] or [NotOf] rule.
// Each element is either a plain value (such as a style.State) or a [Ruled].
// Callers must not modify the returned slice.
func (r Rule) Parts() []any {
	if r.parts == nil {
		return nil
	}
	return r.parts.list
}

// Space returns a layout-size rule for the given kind and cell threshold.
func Space(kind Kind, cells int) Rule {
	return Rule{Kind: kind, Cells: cells}
}

// Any returns a condition that matches when any element of conditions matches,
// wrapping a composite [Rule] with ruled. Nested [AnyOf] rules are flattened and
// duplicate conditions are removed. If only one condition remains, Any returns it directly.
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

// Not returns a condition that matches when c does not, wrapping the resulting
// [Rule] with ruled. Negating an existing [NotOf] rule unwraps it.
func Not[C any](c C, ruled func(Rule) C) C {
	if r, ok := any(c).(Ruled); ok && r.Ruling().Kind == NotOf {
		return r.Ruling().Parts()[0].(C)
	}
	return ruled(Rule{Kind: NotOf, parts: none.with(c)})
}

// parts holds an interned, deduplicated list of conditions. Identical sequences
// share the same pointer so [Rule] values remain comparable with ==.
type parts struct {
	list []any
}

// none is the shared empty parts root from which all interned lists derive.
var none parts

type extension struct {
	of   *parts
	with any
}

var extended struct {
	sync.RWMutex
	parts map[extension]*parts
}

// with returns the interned list containing p's elements followed by c (if non-nil and absent).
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
