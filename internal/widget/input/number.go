package input

import (
	"math"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
)

// pageSteps is the step multiplier for PageUp and PageDown.
const pageSteps = 10

// NumberProps holds numeric range and step props (component.Number).
type NumberProps struct {
	widget.Field[float64]
	Min  float64
	Max  float64
	Step float64
}

// NumberInputProps holds the props for component.NumberInput.
type NumberInputProps struct {
	NumberProps
	Prefix string
	Suffix string
}

// NumberInput renders a component.NumberInput.
func NumberInput(p NumberInputProps) *element.Element {
	return widget.Render("NumberInput", p.Key, renderNumberInput, p)
}

// draft stores in-progress text while the user edits a number.
type draft struct {
	on   bool
	text string
	of   float64 // Bound value when text was recorded; external value changes invalidate the draft.
}

func (d *draft) holds(value float64) bool {
	return d.on && (d.of == value || math.IsNaN(d.of) && math.IsNaN(value))
}

func renderNumberInput(c *state.Ctx, p NumberInputProps) element.Node {
	typed, setTyped := state.UseState(c, draft{})
	n := edit.Number{Min: p.Min, Max: p.Max, Step: p.Step}
	k := widget.UseField(c, p.Field, func(value float64) bool {
		if typed.holds(value) {
			return typed.text == ""
		}
		return math.IsNaN(value)
	})

	value := k.Value.Get()
	content := n.Format(value)
	if typed.holds(value) {
		content = typed.text
	}
	// put commits a finalized numeric value and clears any editing draft.
	put := func(next float64) {
		setTyped(draft{})
		if next != value {
			k.Value.Set(next)
		}
	}
	var f *field
	k.Keys(func(ev *event.KeyEvent) { f.press(ev) })
	// settle parses and clamps the current draft text, reverting to value if invalid.
	settle := func() {
		if !typed.on {
			return
		}
		next := value
		if at, ok := n.Parse(f.live.Value()); ok {
			next = n.Clamp(at)
		}
		put(next)
	}
	f = useEditor(c, options{
		props: k.Props.As("spinbutton"), theme: k.Theme, value: content,
		rules: edit.Rules{Single: true, ReadOnly: k.ReadOnly}, clean: strings.TrimSpace,
		calls: calls{accept: n.Partial, set: func(content string) {
			// Defer committing out-of-range intermediates until blur or Enter,
			// since typing may be heading toward an in-range value.
			of := value
			if at, ok := n.Parse(content); ok && at == n.Clamp(at) {
				of = at
			}
			setTyped(draft{true, content, of})
			if of != value {
				k.Value.Set(of)
			}
		}},
		keys: func(ev *event.KeyEvent) bool {
			steps := stepsOf(ev)
			switch {
			case ev.Key == event.KeyEnter && ev.Mod == 0:
				if !p.Required || !isBlank(f.live.Value()) {
					settle()
				}
				return false // Let Enter propagate to submit an enclosing form.
			case steps == 0 || k.ReadOnly:
				return false
			}
			from := value
			if at, ok := n.Parse(f.live.Value()); ok {
				from = at
			} else if math.IsNaN(from) {
				from = n.Clamp(0)
			}
			put(n.Add(from, steps))
			return true
		},
	})
	f.props.OnBlur = widget.Then(f.props.OnBlur, func(*event.FocusEvent) { settle() })
	return k.Frame(f.line("NumberInput", p.Prefix, p.Suffix, numberCells))
}

// stepsOf maps unmodified vertical and page keys to step increments.
func stepsOf(ev *event.KeyEvent) int {
	if ev.Mod != 0 {
		return 0
	}
	switch ev.Key {
	case event.KeyUp:
		return 1
	case event.KeyDown:
		return -1
	case event.KeyPageUp:
		return pageSteps
	case event.KeyPageDown:
		return -pageSteps
	}
	return 0
}
