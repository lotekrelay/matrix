package list

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	inspected = 4096 // Default maximum number of values expanded by [Inspector].
	quoted    = 1000 // Maximum string byte length shown before truncation.
)

// InspectorProps holds the properties for component.Inspector.
type InspectorProps struct {
	widget.Props
	Value    any
	MaxDepth int
	MaxItems int
}

// Inspector implements component.Inspector.
func Inspector(p InspectorProps) *element.Element {
	return widget.Render("Inspector", p.Key, renderInspector, p)
}

func renderInspector(c *state.Ctx, p InspectorProps) element.Node {
	th := widget.UseTheme(c)
	name := p.Label
	if name == "" {
		name = widget.UseWords(c).Root
	}
	in := &inspection{depth: p.MaxDepth, left: cmp.Or(max(p.MaxItems, 0), inspected)}
	props := TreeProps[*part, widget.Entry[*part]]{
		Children: in.below, Leaf: in.isLeaf,
		Expanded: state.Default([]string{name}),
		Render:   func(e widget.Entry[*part]) element.Node { return e.Item.line(th) },
	}
	props.Props, props.Items = p.Props, []*part{in.part(nil, name, reflect.ValueOf(p.Value))}
	props.Dense = true // Render values compactly without inter-row padding.
	props.ItemKey = func(o *part) string { return o.key }
	props.ItemText = func(o *part) string { return o.name }
	return Tree(props)
}

// part represents one node in an [Inspector] value tree.
type part struct {
	up      *part
	name    string
	key     string // NUL-separated path of ancestor names.
	depth   int
	private bool // True for unexported struct fields.

	value  reflect.Value // Underlying value after dereferencing interfaces and pointers.
	kind   string        // Display type name (with length for maps and slices).
	short  string        // Inline scalar or Stringer/error summary; may be empty for containers.
	tone   style.Tone    // Semantic color tone for short.
	places []place       // Visited pointer, map, and slice addresses along this branch for cycle detection.
	again  bool          // True if this value forms a reference cycle.
	rest   int           // Non-zero on truncation placeholders; count of omitted siblings.
}

// place identifies a visited pointer, map, or slice address for cycle detection.
type place struct {
	of reflect.Type
	at uintptr
}

// inspection tracks depth and item-count limits while lazily expanding values.
type inspection struct {
	depth int // Maximum expansion depth; 0 means unlimited.
	left  int // Remaining item budget before inserting a truncation placeholder.
}

// part wraps v as a child node of up, dereferencing non-nil interfaces and pointers.
func (in *inspection) part(up *part, name string, v reflect.Value) *part {
	in.left--
	o := &part{up: up, name: name, key: name}
	if up != nil {
		o.key, o.depth = up.key+"\x00"+name, up.depth+1
	}
	if v.IsValid() {
		o.kind = v.Type().String()
	}
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			break
		}
		if v.Kind() == reflect.Pointer {
			if o.enter(v); o.again {
				return o
			}
		}
		if v = v.Elem(); v.Kind() != reflect.Interface && len(o.places) == 0 {
			o.kind = v.Type().String()
		}
	}
	o.value = v
	o.describe()
	return o
}

// enter records v's address on o and sets o.again if an ancestor already visited it.
func (o *part) enter(v reflect.Value) {
	here := place{v.Type(), v.Pointer()}
	for up := o; up != nil && !o.again; up = up.up {
		o.again = slices.Contains(up.places, here)
	}
	o.places = append(o.places, here)
}

// describe populates o.short, o.tone, and container metadata from o.value.
func (o *part) describe() {
	v := o.value
	switch v.Kind() {
	case reflect.Invalid:
		o.short, o.tone = "nil", style.Secondary
		return
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan,
		reflect.UnsafePointer:
		if v.IsNil() {
			o.short, o.tone = "nil", style.Secondary
			return
		}
	default:
	}
	switch v.Kind() {
	case reflect.Map, reflect.Slice:
		if v.Len() > 0 {
			o.enter(v)
		}
		o.kind += " (" + strconv.Itoa(v.Len()) + ")"
	case reflect.Array:
	case reflect.Struct:
		o.short = says(v)
	case reflect.String:
		s := v.String()
		if o.short = strconv.Quote(s[:min(len(s), quoted)]); len(s) > quoted {
			o.short += "…"
		}
		o.tone = style.Success
	case reflect.Bool:
		o.short, o.tone = strconv.FormatBool(v.Bool()), style.Secondary
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
	default:
		o.short, o.tone = cmp.Or(says(v), fmt.Sprint(v)), style.Warning
	}
}

// says calls v's Error or String method if accessible, recovering from panics.
func says(v reflect.Value) (said string) {
	if !v.CanInterface() {
		return ""
	}
	defer func() {
		if recover() != nil {
			said = "" // Ignore panics from String/Error on zero or invalid receivers.
		}
	}()
	own := v.Interface()
	if v.CanAddr() {
		own = v.Addr().Interface() // Pointer method set includes value methods too.
	}
	switch s := own.(type) {
	case error:
		return s.Error()
	case fmt.Stringer:
		return s.String()
	}
	return ""
}

// size returns the number of child entries in o.
func (o *part) size() int {
	if o.again || o.rest > 0 {
		return 0
	}
	switch o.value.Kind() {
	case reflect.Struct:
		return o.value.NumField()
	case reflect.Map, reflect.Slice, reflect.Array:
		return o.value.Len()
	}
	return 0
}

func (in *inspection) isLeaf(o *part) bool {
	return o.size() == 0 || in.depth > 0 && o.depth >= in.depth
}

// below returns the child nodes of o, stopping at the remaining item budget.
func (in *inspection) below(o *part) []*part {
	size := o.size()
	parts := make([]*part, 0, min(size, max(in.left, 0)+1))
	add := func(name string, v reflect.Value) bool {
		if in.left <= 0 {
			rest := size - len(parts)
			parts = append(parts, &part{up: o, key: o.key + "\x00", depth: o.depth + 1, rest: rest})
			return false
		}
		parts = append(parts, in.part(o, name, v))
		return true
	}
	switch v := o.value; v.Kind() {
	case reflect.Struct:
		for i := range size {
			field := v.Type().Field(i)
			if !add(field.Name, v.Field(i)) {
				break
			}
			parts[i].private = !field.IsExported()
		}
	case reflect.Map:
		keys := v.MapKeys()
		slices.SortFunc(keys, compareKeys)
		for _, key := range keys {
			if !add(keyName(key), v.MapIndex(key)) {
				break
			}
		}
	case reflect.Array, reflect.Slice:
		for i := range size {
			if !add("["+strconv.Itoa(i)+"]", v.Index(i)) {
				break
			}
		}
	}
	return parts
}

// keyName formats a map key for display.
func keyName(key reflect.Value) string {
	for key.Kind() == reflect.Interface && !key.IsNil() {
		key = key.Elem()
	}
	if key.Kind() == reflect.String {
		return strconv.Quote(key.String())
	}
	return cmp.Or(says(key), fmt.Sprint(key))
}

// compareKeys orders numeric map keys by value and all other keys by formatted name.
func compareKeys(a, b reflect.Value) int {
	if a.Kind() == b.Kind() {
		switch {
		case a.CanInt():
			return cmp.Compare(a.Int(), b.Int())
		case a.CanUint():
			return cmp.Compare(a.Uint(), b.Uint())
		case a.CanFloat():
			return cmp.Compare(a.Float(), b.Float())
		}
	}
	return strings.Compare(keyName(a), keyName(b))
}

// line renders o as a single row showing its name, summary value, and type.
func (o *part) line(th *style.Theme) element.Node {
	quiet := widget.Quiet(th)
	if o.rest > 0 {
		return widget.Line("… +"+strconv.Itoa(o.rest), quiet)
	}
	name := text.Span{Text: text.Strip(o.name)}
	if o.private {
		name.Ink = quiet
	}
	spans := []text.Span{name, {Text: "  "}}
	if o.short != "" {
		ink := style.Ink{}
		if o.tone != style.ToneAuto {
			ink.FG = th.Tone(o.tone)
		}
		spans = append(spans, text.Span{Text: text.Strip(o.short), Ink: ink}, text.Span{Text: "  "})
	}
	kind := o.kind
	if o.again {
		kind += " ↻"
	}
	return widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapTruncate}},
		append(spans, text.Span{Text: kind, Ink: quiet})...)
}
