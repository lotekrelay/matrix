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

// Default intrinsic text widths in cells when unconstrained by layout.
const (
	textCells   = 20
	numberCells = 8
)

// TextProps holds shared props for text fields (component.TextField).
type TextProps struct {
	widget.Field[string]
	Handle      state.Ref[*element.Host] // Host ref backing component.TextHandle, via [widget.HandleRef].
	Placeholder string
	MaxLength   int
	OnSubmit    func(value string)
	OnCaretMove func(Caret) // Adapted via [CaretFunc].
}

// InputProps holds the props for component.Input.
type InputProps struct {
	TextProps
	Prefix      string
	Suffix      string
	Name        string // Accessible name when distinct from the visible Label.
	Mask        rune
	Suggestions []string
}

// Input renders a component.Input.
func Input(p InputProps) *element.Element { return widget.Render("Input", p.Key, renderInput, p) }

// Search renders an embedded searchbox [Input] with a leading search icon.
// Props in p attach to the focusable input, with p.OnKeyDown running before
// default editing keys so enclosing widgets can intercept arrows and Enter.
// Label sets only the accessible name, and the field is detached from any
// surrounding form.
func Search(p widget.Props, query state.Prop[string], placeholder string) *element.Element {
	in := InputProps{Prefix: widget.IconSearch.Glyph(), Name: p.Label}
	p.Label = ""
	in.Props, in.Value, in.Placeholder = p.As("searchbox"), query, placeholder
	return widget.Apart(Input(in))
}

// SearchBar configures a filter bar combining a [Search] input with an optional
// loading spinner or match count at the trailing edge.
type SearchBar struct {
	widget.Props // Forwarded to the [Search] input; Label defaults to the localized filter label.
	Tone         style.Tone
	Query        state.Prop[string]
	Placeholder  string // Defaults to the localized filter placeholder when empty.
	Loading      bool   // Displays a spinner in place of the match count.
	Counts       bool   // Displays the number of matching items.
	Found        int
	Under        int  // Trailing cells reserved for overlapping sibling chrome.
	Framed       bool // Uses standard field padding instead of a compact single row when theme density allows.
}

// Element renders the search bar using th and words.
func (b SearchBar) Element(th *style.Theme, words widget.Words) *element.Element {
	framed := b.Framed && th.Density != style.Compact
	look := widget.WellStyle(th, style.Surface{Tone: b.Tone}, framed)
	if look.Padding.Right = style.Cells(1 + b.Under); framed {
		// Use right margin instead of padding so half-cell frame borders do not
		// extend under overlapping trailing elements.
		look.Padding.Right, look.Margin.Right = style.Zero, style.Cells(b.Under)
	}
	look.Padding.Left, look.FlexShrink = style.Zero, style.Off // Align search icon with list row content.
	b.Material, b.FlexGrow, b.Label = style.Plain, 1, cmp.Or(b.Label, words.Filter)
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
	k.Ref, k.Label = state.JoinRefs[*element.Host](k.Ref, p.Handle), cmp.Or(p.Name, k.Label)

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

// line renders a single-line text field with optional muted prefix and suffix
// adornments and an intrinsic text width of cells.
func (f *field) line(tag, prefix, suffix string, cells int) *element.Element {
	th := f.theme
	look := widget.WellStyle(th, f.props.Surface, !widget.IsSingle(th, &f.props.Style))
	var before, after element.Node
	if prefix != "" {
		before = widget.Fixed(prefix, widget.QuietIn(th, f.off))
	}
	if suffix != "" {
		after = widget.Fixed(suffix, widget.QuietIn(th, f.off))
	}
	view := f.box(style.Style{FlexGrow: 1, Width: style.Cells(cells), Height: 1}, f.row(&f.rows[0], style.NoColor))
	return f.element(tag, look, before, view, after)
}
