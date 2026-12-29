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
	inspected = 4096 // Values that an [Inspector] shows at the most if nothing is said about it.
	quoted    = 1000 // Bytes of a string that it shows.
)

// InspectorProps are the props of a component.Inspector.
type InspectorProps struct {
	widget.Props
	Value    any
	MaxDepth int
	MaxItems int
}

// Inspector is component.Inspector.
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
	props.Dense = true // It is a listing of values, as tight as code.
	props.ItemKey = func(o *part) string { return o.key }
	props.ItemText = func(o *part) string { return o.name }
	return Tree(props)
}

// part is a value in an [Inspector]: the one that it was given, or one inside of that.
type part struct {
	up      *part
	name    string
	key     string // The names on the way to it.
	depth   int
	private bool // It is a field that is not exported.

	value  reflect.Value // Behind all interfaces and pointers.
	kind   string        // Name of its type.
	short  string        // The value itself, or what it says of itself. It may be empty for one with parts.
	tone   style.Tone    // Color of that.
	places []place       // The memory it is in, to tell when a value is inside of itself.
	again  bool          // It is.
	rest   int           // It stands for that many more.
}

// place is something that a pointer, a map or a slice refers to.
type place struct {
	of reflect.Type
	at uintptr
}

// inspection is how far an [Inspector] goes. It takes a value apart only where the user opens it.
type inspection struct {
	depth int // Zero is all the way.
	left  int // How many more parts there can be.
}

// part returns what there is to show of the value v inside of up.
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

// enter notes that o is what v refers to.
func (o *part) enter(v reflect.Value) {
	here := place{v.Type(), v.Pointer()}
	for up := o; up != nil && !o.again; up = up.up {
		o.again = slices.Contains(up.places, here)
	}
	o.places = append(o.places, here)
}

// describe finds out what o says in its line.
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

// says returns what the String or Error method of v returns, if it has one that can be called.
func says(v reflect.Value) (said string) {
	if !v.CanInterface() {
		return ""
	}
	defer func() {
		if recover() != nil {
			said = "" // It was not made for a value like this one.
		}
	}()
	own := v.Interface()
	if v.CanAddr() {
		own = v.Addr().Interface() // It has the methods of the value as well.
	}
	switch s := own.(type) {
	case error:
		return s.Error()
	case fmt.Stringer:
		return s.String()
	}
	return ""
}

// size returns how many parts o has.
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

// below returns the parts of o.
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

// keyName returns the name for the value at a key of a map.
func keyName(key reflect.Value) string {
	for key.Kind() == reflect.Interface && !key.IsNil() {
		key = key.Elem()
	}
	if key.Kind() == reflect.String {
		return strconv.Quote(key.String())
	}
	return cmp.Or(says(key), fmt.Sprint(key))
}

// compareKeys has numbers in the order of their value, and everything else in that of its name.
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

// line returns o as it shows: its name, its value and its type.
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
