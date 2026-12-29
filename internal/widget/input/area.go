package input

import (
	"strconv"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/edit"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

const (
	areaRows   = 3    // Default visible rows when Rows is unset.
	activeWash = 0.08 // Accent alpha tint applied to the active line background.
	leastText  = 12   // Minimum text column width required to display the line-number gutter.
)

// TextAreaProps holds the props for component.TextArea.
type TextAreaProps struct {
	TextProps
	widget.Lines
	Rows           int
	MaxRows        int
	MaxLines       int
	ActiveLine     bool
	SubmitOnEnter  bool
	ExternalEditor bool
	OnEditorError  func(error)
}

// TextArea renders a component.TextArea.
func TextArea(p TextAreaProps) *element.Element {
	return widget.Render("TextArea", p.Key, renderTextArea, p)
}

// shown returns the number of visible rows to display for a document with all
// wrapped rows, clamped by Rows and MaxRows.
func (p *TextAreaProps) shown(all int) int {
	least := p.Rows
	if least <= 0 {
		least = areaRows
		if p.MaxRows > 0 {
			least = min(least, p.MaxRows)
		}
	}
	return max(least, min(all, p.MaxRows))
}

func renderTextArea(c *state.Ctx, p TextAreaProps) element.Node {
	program := state.Use(c, app.Current)
	k := widget.UseField(c, p.Field, isBlank)
	k.Ref = state.JoinRefs[*element.Host](k.Ref, p.Handle)

	var f *field
	// Handle keys directly instead of using k.Keys so form-level Enter
	// submission does not override SubmitOnEnter.
	k.OnKeyDown = widget.Then(p.OnKeyDown, func(ev *event.KeyEvent) { f.press(ev) })
	f = useEditor(c, options{
		props: k.Props, theme: k.Theme, value: k.Value.Get(), placeholder: p.Placeholder,
		rules: edit.Rules{MaxLength: p.MaxLength, MaxLines: p.MaxLines, ReadOnly: k.ReadOnly},
		calls: calls{set: k.Value.Set, moved: p.OnCaretMove},
		wrap:  k.TextWrap != style.WrapNone, rows: p.shown, highlights: p.Highlights,
		keys: func(ev *event.KeyEvent) bool {
			switch {
			case p.submits(ev):
				return p.submit(ev, &k, f.live.Value())
			case !k.ReadOnly && breaks(ev):
				f.act(func(e *edit.Editor) { e.Newline() })
				return true
			case p.ExternalEditor && !k.ReadOnly && ev.Matches("ctrl+g"):
				content, err := editWith(program.Exec, f.live.Value())
				if err == nil {
					f.act(func(e *edit.Editor) { e.Adopt(content) })
				} else if p.OnEditorError != nil {
					p.OnEditorError(err)
				}
				return true
			}
			return false
		},
	})
	return k.Frame(f.area(&p))
}

// submits reports whether ev should submit the text area. When SubmitOnEnter is
// false, both Ctrl+Enter and Alt+Enter submit because many terminals cannot
// distinguish Ctrl+Enter from plain Enter.
func (p *TextAreaProps) submits(ev *event.KeyEvent) bool {
	if p.SubmitOnEnter {
		return ev.Key == event.KeyEnter && ev.Mod == 0
	}
	return ev.Key == event.KeyEnter && (ev.Mod == event.ModCtrl || ev.Mod == event.ModAlt)
}

// breaks reports whether a non-submitting key inserts a newline. Ctrl+J is
// included because some terminals emit it for Shift+Enter.
func breaks(ev *event.KeyEvent) bool { return ev.Key == event.KeyEnter || ev.Matches("ctrl+j") }

// submit dispatches value to OnSubmit or submits the enclosing form, reporting
// whether either target exists.
func (p *TextAreaProps) submit(ev *event.KeyEvent, k *widget.Control[string], value string) bool {
	switch {
	case p.OnSubmit == nil && !k.InForm():
		return false
	case ev.Repeat:
	case p.OnSubmit != nil:
		p.OnSubmit(value)
	default:
		k.Submit()
	}
	return true
}

// area renders a multi-line text area element with optional gutter and scrolling.
func (f *field) area(p *TextAreaProps) *element.Element {
	th := f.theme
	framed := th.Density != style.Compact
	look := widget.WellStyle(th, f.props.Surface, framed)
	look.Height, look.FlexDirection, look.AlignItems = style.Auto, style.Column, style.Stretch
	if _, fixed := f.props.Height.Resolve(0); !fixed {
		look.FlexGrow = 1 // Give extra vertical space to the text viewport when height is not fixed.
	}

	accent := widget.Accent(th, f.props.Tone, style.Primary)
	lit := func(r *edit.Row) style.Color {
		if f.focused && r.Active && (p.ActiveLine || p.LineNumbers) {
			return accent.Alpha(activeWash)
		}
		return style.NoColor
	}
	rows := make([]element.Node, len(f.rows))
	for i := range f.rows {
		rows[i] = f.row(&f.rows[i], lit(&f.rows[i]))
	}

	var gutter element.Node
	if p.LineNumbers || p.Gutter != nil {
		width := len(strconv.Itoa(f.lines))
		before := make([]element.Node, len(f.rows))
		for i := range f.rows {
			before[i] = f.before(&f.rows[i], p, width, lit(&f.rows[i]))
		}
		gutter = widget.Host("Gutter", widget.Props{Style: style.Style{
			FlexShrink: style.Off, Overflow: style.OverflowHidden,
			When: style.When{style.MaxWidth(width + leastText): {Display: style.DisplayNone}},
		}}, before...)
	}

	content := style.Style{
		FlexDirection: style.Row, AlignItems: style.Stretch, FlexGrow: 1, MinHeight: style.Zero,
		Height: style.Cells(p.shown(f.all)),
	}
	if f.static {
		content.Height, content.MinHeight = style.Auto, content.Height
	}
	view := f.box(style.Style{FlexGrow: 1, Width: textCells}, rows...)
	f.props.OnWheel = widget.Then(f.props.OnWheel, func(ev *event.WheelEvent) {
		if f.live.Scroll(ev.Delta.Y) {
			widget.Take(ev)
			f.refresh(struct{}{})
		}
	})
	return f.element("TextArea", look, widget.Host("Content", widget.Props{Style: content}, gutter, view))
}

// before renders the gutter cells for r: a right-aligned line number padded to
// width and any custom gutter marker.
func (f *field) before(r *edit.Row, p *TextAreaProps, width int, ground style.Color) *element.Element {
	var number, mark element.Node
	if p.LineNumbers {
		ink, label := widget.Quiet(f.theme), ""
		if r.First {
			label = strconv.Itoa(r.Line + 1)
		}
		switch {
		case f.off:
			ink = style.Ink{}
		case ground != style.NoColor:
			ink.FG = widget.Accent(f.theme, f.props.Tone, style.Primary)
		}
		number = widget.Text(label, style.Style{
			Ink: ink, Width: style.Cells(width), TextAlign: style.End, TextWrap: style.WrapNone,
			FlexShrink: style.Off, Ornament: style.On,
		})
	}
	if p.Gutter != nil {
		var content element.Node
		if r.First {
			content = p.Gutter(r.Line)
		}
		// Reserve a minimum width on unmarked lines so text does not shift horizontally when scrolling.
		mark = widget.Host("Mark", widget.Props{Style: style.Style{MinWidth: 1, FlexShrink: style.Off}}, content)
	}
	return widget.Host("Before", widget.Props{Key: strconv.Itoa(r.Index), Style: style.Style{
		FlexDirection: style.Row, Gap: 1, Height: 1, FlexShrink: style.Off, Padding: style.Edges{Right: 1},
		Ink: style.Ink{BG: ground},
	}}, number, mark)
}
