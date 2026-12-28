package input

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Cells that a field likes to have for its text where it does not get all there is.
const (
	textCells   = 20
	numberCells = 8
)

// TextProps is component.TextField.
type TextProps struct {
	widget.Field[string]
	Handle      state.Ref[*element.Host] // The Ref for a component.TextHandle, as of [widget.HandleRef].
	Placeholder string
	MaxLength   int
	OnSubmit    func(value string)
	OnCaretMove func(Caret) // As of [CaretFunc].
}

// InputProps are the props of a component.Input.
type InputProps struct {
	TextProps
	Prefix      string
	Suffix      string
	Mask        rune
	Suggestions []string
}

// Input is component.Input.
func Input(p InputProps) *element.Element { return widget.Render("Input", p.Key, renderInput, p) }

// Search returns the field to search in something: an [Input] with an icon, for a component that has it inside. The
// props are those of the element with the focus. A handler for keys in them comes before the field, so that a list can
// have the arrows and Enter. It is no control of a form around the component.
func Search(p widget.Props, query state.Prop[string], placeholder string) *element.Element {
	in := InputProps{Prefix: widget.IconSearch.Glyph()}
	in.Props, in.Value, in.Placeholder = p.As("searchbox"), query, placeholder
	return widget.Apart(Input(in))
}

// SearchBar is the line with a [Search] above what is searched, and with what has come of it at its end.
type SearchBar struct {
	widget.Props // Those of the field.
	Tone         style.Tone
	Query        state.Prop[string]
	Placeholder  string // If it is empty, that is the one for a filter.
	Loading      bool   // There is more to come, which shows in place of the count.
	Counts       bool   // Says how many were found.
	Found        int
}

// Element returns the line.
func (b SearchBar) Element(th *style.Theme, words widget.Words) *element.Element {
	accent := style.Style{Border: style.Border{Color: widget.Accent(th, b.Tone, style.Primary)}}
	look := widget.WellStyle(th, style.Surface{Tone: b.Tone}, false)
	look.When = style.When{style.FocusWithin: accent}
	look.Padding.Left, look.FlexShrink = style.Zero, style.Off // The icon is in line with what is in the rows.
	b.Material, b.FlexGrow = style.Plain, 1
	var end element.Node
	switch {
	case b.Loading:
		end = widget.Spinner(widget.SpinnerProps{})
	case b.Counts:
		end = widget.Fixed(words.Matches(b.Found), widget.Quiet(th))
	}
	return widget.Host("Filter", widget.Props{Style: look},
		Search(b.Props, b.Query, cmp.Or(b.Placeholder, words.Filter)), end)
}

func isBlank(value string) bool { return value == "" }

func renderInput(c *state.Ctx, p InputProps) element.Node {
	k := widget.UseField(c, p.Field, isBlank)
	k.Ref = state.JoinRefs[*element.Host](k.Ref, p.Handle)

	var f *field
	k.Keys(func(ev *event.KeyEvent) { f.press(ev) })
	f = useEditor(c, options{
		props: k.Props, theme: k.Theme, value: k.Value.Get(), values: p.Suggestions, placeholder: p.Placeholder,
		rules: edit.Rules{MaxLength: p.MaxLength, Single: true, ReadOnly: k.ReadOnly, Mask: p.Mask},
		calls: calls{set: k.Value.Set, moved: p.OnCaretMove},
		keys: func(ev *event.KeyEvent) bool {
			if ev.Key != event.KeyEnter || ev.Mod != 0 || p.OnSubmit == nil {
				return false
			}
			if !ev.Repeat {
				p.OnSubmit(f.live.Value())
			}
			return true
		},
	})
	return k.Frame(f.line("Input", p.Prefix, p.Suffix, textCells))
}

// line returns the element of a field with a single row, which has the text between two others. It likes to have as
// many cells for the text as are given.
func (f *field) line(tag, prefix, suffix string, cells int) *element.Element {
	th := f.theme
	look := widget.WellStyle(th, f.props.Surface, f.props.Height == 3)
	accent := style.Ink{FG: widget.Accent(th, f.props.Tone, style.Primary)}
	if f.off {
		accent = style.Ink{}
	}
	var before, after element.Node
	if prefix != "" {
		before = widget.Fixed(prefix, accent)
	}
	if suffix != "" {
		after = widget.Fixed(suffix, widget.QuietIn(th, f.off))
	}
	view := f.box(style.Style{FlexGrow: 1, Width: style.Cells(cells), Height: 1}, f.row(&f.rows[0], style.NoColor))
	return f.element(tag, look, before, view, after)
}
