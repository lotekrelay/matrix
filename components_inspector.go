package matrix

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// InspectorProps configures an [Inspector] for Go structs, maps, arrays, and slices.
type InspectorProps struct {
	Value     any            // Go value to inspect via reflection.
	Label     string         // Root node label (defaults to "root").
	MaxDepth  int            // Maximum expansion depth (defaults to 8).
	MaxItems  int            // Total node budget across the tree (defaults to 4096).
	ID        string         // Focus identifier for the underlying tree.
	AutoFocus bool           // Focus the inspector tree when mounted.
	Style     Style          // Container layout and appearance overrides.
	OnSelect  func(TreeNode) // Invoked when a tree node is selected.
}

// Inspector renders the exported fields of a value as an expandable, windowed tree.
func Inspector(props InspectorProps) *Element { return inspectorComp(props) }

var inspectorComp = Component(func(c *Ctx, p InspectorProps) Node {
	words := UseWords(c)
	if p.Label == "" {
		p.Label = words.Root
	}
	roots := UseMemo(c, func() []TreeNode {
		if p.MaxDepth <= 0 {
			p.MaxDepth = 8
		}
		if p.MaxItems <= 0 {
			p.MaxItems = 4096
		}
		return []TreeNode{inspectValue(reflect.ValueOf(p.Value), p.Label, "$", p.MaxDepth, &p.MaxItems)}
	}, p.Value, p.Label, p.MaxDepth, p.MaxItems)
	return Tree(TreeProps{Roots: roots, ID: p.ID, AutoFocus: p.AutoFocus, Style: p.Style, OnSelect: p.OnSelect})
})

func inspectValue(v reflect.Value, label, id string, depth int, left *int) TreeNode {
	*left--
	node := TreeNode{ID: id, Label: label, Expanded: id == "$"}
	for hops := 0; v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer; hops++ {
		if hops >= 32 {
			node.Label += "  …"
			return node
		}
		v = v.Elem()
	}
	add := func(name string, value reflect.Value) bool {
		if depth <= 0 || *left <= 0 {
			node.Label += "  …"
			return false
		}
		child := inspectValue(value, name, id+"/"+strconv.Quote(name), depth-1, left)
		node.Children = append(node.Children, child)
		return true
	}
	switch v.Kind() {
	case reflect.Invalid:
		node.Label += "  nil"
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			field := v.Type().Field(i)
			if field.IsExported() && !add(field.Name, v.Field(i)) {
				break
			}
		}
	case reflect.Map:
		keys := v.MapKeys()
		slices.SortFunc(keys, func(a, b reflect.Value) int {
			return strings.Compare(fmt.Sprint(a.Interface()), fmt.Sprint(b.Interface()))
		})
		for _, key := range keys {
			if !add(fmt.Sprint(key.Interface()), v.MapIndex(key)) {
				break
			}
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if !add("["+strconv.Itoa(i)+"]", v.Index(i)) {
				break
			}
		}
	case reflect.String:
		node.Label += "  " + strconv.Quote(v.String())
	default:
		node.Label += "  " + fmt.Sprint(v.Interface())
	}
	return node
}
