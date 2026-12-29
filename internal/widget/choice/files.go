package choice

import (
	"cmp"
	"context"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	pickerRows = 6  // Entries of a file picker where nothing says how high it is.
	pickerMore = 3  // Lines around them: the folder, the search and what is chosen.
	modeCells  = 10 // Cells of the permissions of a file.
)

// What can be chosen in a file picker. They are the values of component.Pick.
const (
	pickFiles = iota
	pickDirs
	pickAny
)

// FilePickerProps are the props of a component.FilePicker.
type FilePickerProps struct {
	widget.Field[string]
	Dir             state.Prop[string]
	Selected        state.Prop[string]
	Pick            int // A component.Pick.
	Extensions      []string
	ShowHidden      bool
	ShowSize        bool
	ShowPermissions bool
}

// FilePicker is component.FilePicker.
func FilePicker(p FilePickerProps) *element.Element {
	return widget.Render("FilePicker", p.Key, renderFilePicker, p)
}

// hiding is whether hidden files show, and what the caller had said when the user decided that.
type hiding struct{ asked, shown bool }

func renderFilePicker(c *state.Ctx, p FilePickerProps) element.Node {
	grows := p.FlexGrow > 0
	k := widget.UseField(c, p.Field, func(value string) bool { return value == "" })
	th, words := k.Theme, widget.UseWords(c)

	dir, selected := state.UseBinding(c, p.Dir), state.UseBinding(c, p.Selected)
	query, setQuery := state.UseState(c, "")
	hidden, setHidden := state.UseState(c, hiding{p.ShowHidden, p.ShowHidden})
	if hidden.asked != p.ShowHidden {
		hidden = hiding{p.ShowHidden, p.ShowHidden}
	}
	tries, setTries := state.UseState(c, 0) // Starts the path over that is typed.
	rowsRef, search := state.UseRef[*element.Host](c, nil), state.UseRef[*element.Host](c, nil)

	resource := state.UseResource(c, func(ctx context.Context) (*folder, error) {
		return readFolder(ctx, dir.Get()), nil
	}, state.On(dir.Get()))
	load := state.Use(c, resource.Result())
	last := state.UseRef(c, new(folder))
	now, pending := load.Value, load.Pending || load.Value == nil
	if pending {
		now = last.Current // What was there stays until there is something else.
	}
	state.UseLayoutEffect(c, func() state.Cleanup {
		last.Current = now
		return nil
	}, state.On(now))

	extensions := extensionsOf(p.Extensions)
	picks := func(f *file) bool {
		if f.isDir {
			return p.Pick != pickFiles
		}
		return p.Pick != pickDirs && hasExtension(f.name, extensions)
	}
	searching := strings.TrimSpace(query) != ""
	type listing struct {
		files []file
		items []widget.Item
		usual int // The first entry, or -1 if there is none.
	}
	seen := state.UseMemo(c, func() *listing {
		l := &listing{usual: -1}
		for _, f := range now.files {
			if f.hidden && !hidden.shown {
				continue
			}
			l.usual = 0
			l.files = append(l.files, f)
			l.items = append(l.items, widget.Item{ID: f.path, Label: f.name})
		}
		return l
	}, state.On(now, hidden.shown, searching))
	items := sourceOf(seen.items, func(i *widget.Item) *widget.Item { return i })
	r := useRows(c, items, &widget.Filter{}, query, false)
	at := -1
	if !pending {
		at = r.at(selected.Get(), seen.usual)
	}
	marked := r.key(at)
	state.UseEffect(c, func() state.Cleanup {
		if marked != "" && marked != selected.Get() {
			selected.Set(marked) // Nobody has gone there, but that is where the user is.
		}
		return nil
	}, state.On(marked, selected.Get()))

	// While a directory is read, the one before still shows, but the next step starts from where the user has gone.
	here := now.dir
	if pending && filepath.IsAbs(dir.Get()) {
		here = filepath.Clean(dir.Get())
	}
	open := func(path, from string) {
		dir.Set(path)
		selected.Set(from)
		setQuery("")
		setTries(tries + 1)
	}
	up := func() {
		if parent := filepath.Dir(here); here != "" && parent != here {
			open(parent, here)
		}
	}
	enter := func(f *file) { open(f.path, "") }
	take := func(row list.Ranked) {
		switch f := &seen.files[row.Index]; {
		case pending:
		case picks(f):
			k.Value.Set(f.path)
		case f.isDir:
			enter(f)
		}
	}
	find := finder{
		rows: r, field: search, control: rowsRef, id: p.ID, tone: p.Tone,
		query: state.Bind(query, func(next string) {
			if setQuery(next); strings.TrimSpace(next) != "" {
				selected.Set("") // The best match is where the user is now.
			}
		}),
		move: func(ev *event.KeyEvent) { list.Key(rowsRef.Current, ev) },
	}
	keys := func(ev *event.KeyEvent) {
		if ev.Target != ev.CurrentTarget {
			return
		}
		switch {
		case widget.IsKey(ev, event.KeyRight), ev.Matches("l"):
			widget.Take(ev)
			if at >= 0 && seen.files[r.index(at)].isDir {
				enter(&seen.files[r.index(at)])
			}
		case widget.IsKey(ev, event.KeyLeft), widget.IsKey(ev, event.KeyBackspace), ev.Matches("h"):
			widget.Take(ev)
			up()
		case ev.Matches("."):
			widget.Take(ev)
			setHidden(hiding{p.ShowHidden, !hidden.shown})
		case find.key(ev):
			widget.Take(ev)
		case widget.IsKey(ev, event.KeyEnter) && k.InForm() && at >= 0 && marked == k.Value.Get():
			widget.Take(ev)
			if !ev.Repeat {
				k.Submit() // There is nothing left to choose here.
			}
		}
	}

	// The panel is the control as a whole, which is what the user leaves. The list in it has the focus.
	panel, view := panelOf(&k.Props, th, grows)
	if k.Height == style.Auto && k.MaxHeight == style.Auto && panel.FlexGrow == 0 {
		panel.Height = style.Cells(list.Lines(th, pickerRows, 0, 1) + pickerMore + edges(th))
	}
	view.OnKeyDown = widget.Then(p.OnKeyDown, keys) // What the list does with Enter comes after that.

	path := input.InputProps{}
	path.ID, path.Key = widget.SuffixID(p.ID, "path"), strconv.Itoa(tries)
	path.Role, path.Label = "textbox", ""
	path.Value = state.Default(cmp.Or(here, dir.Get()))
	if here == "" {
		path.Key = "first"
	}
	path.Material, path.FlexGrow = style.Plain, 1
	path.OnSubmit = func(typed string) {
		open(resolvePath(typed, here), "")
		rowsRef.Current.Focus()
	}
	path.OnKeyDown = func(ev *event.KeyEvent) {
		if widget.IsKey(ev, event.KeyEscape) {
			widget.Take(ev)
			setTries(tries + 1)
			rowsRef.Current.Focus()
		}
	}
	var spinner element.Node
	if pending {
		spinner = widget.Spinner(widget.SpinnerProps{})
	}
	line := style.Style{FlexDirection: style.Row, Gap: 1, Height: 1, Padding: style.XY(1, 0), FlexShrink: style.Off}
	// The directory around is not an entry of the list: the button before the path goes there, as in a file dialog.
	back := widget.ButtonProps{Icon: widget.IconUp, Name: words.ParentFolder, NoFocus: true}
	back.ID = widget.SuffixID(p.ID, "up")
	back.Style = style.Style{
		Surface: style.Surface{Material: style.Plain}, Height: 1, Padding: style.All(0), FlexShrink: style.Off,
	}
	back.Disabled = here == "" || filepath.Dir(here) == here
	back.OnClick = func(*event.MouseEvent) { up() }
	header := widget.Host("Header", widget.Props{Style: style.Merge(line, style.Style{
		Ink: style.Ink{FG: th.FGHighlight, Attrs: style.Bold},
	})}, widget.Button(back), widget.Apart(input.Input(path)), spinner)

	// What there is to say about the directory is in the space that its entries leave, so that nothing moves for it.
	var note element.Node
	place := style.Style{Position: style.PositionAbsolute, Left: style.Zero, Right: 1}
	if len(r.found) <= 1 {
		place.Top = style.Cells(len(r.found))
	} else {
		place.Bottom = style.Zero
	}
	switch {
	case pending:
	case now.err != nil:
		place.BG = panel.BG
		place.Padding = style.XY(1, 0)
		note = widget.Host("Error", widget.Props{Role: "alert", Style: place},
			widget.Line(reasonOf(now.err).Error(), style.Ink{FG: th.Danger}))
	case len(r.found) == 0 && searching:
		note = widget.Host("Note", widget.Props{Style: place}, nothing(th, nil, words.NoFiles))
	case !searching && seen.usual < 0:
		note = widget.Host("Note", widget.Props{Style: place}, nothing(th, nil, words.EmptyFolder))
	}

	files := rowList{
		Props: view.As("listbox"), handle: rowsRef, marked: marked, mark: selected.Set, activate: take, flat: true,
		draw: func(row list.Ranked, _ style.State) element.Node {
			f := &seen.files[row.Index]
			props := widget.Props{}
			if f.isDir && picks(f) {
				props.OnDoubleClick = func(*event.MouseEvent) { enter(f) }
			}
			return p.line(th, &words, props, f, row.Matches, f.path == k.Value.Get(), f.isDir || picks(f))
		},
	}.element(r)

	var value, dots, kinds element.Node
	if chosen := k.Value.Get(); chosen != "" {
		accent := widget.Accent(th, p.Tone, style.Primary)
		value = widget.Line(widget.IconCheck.Glyph()+" "+chosen, style.Ink{FG: accent})
	}
	if hidden.shown {
		dots = widget.Fixed(".*", widget.Quiet(th))
	}
	if len(extensions) > 0 && p.Pick != pickDirs {
		kinds = widget.Fixed(strings.Join(extensions, " "), widget.Quiet(th))
	}
	footer := widget.Host("Footer", widget.Props{Style: line}, value, widget.Spacer(), dots, kinds)
	middle := widget.Host("Files", widget.Props{Style: style.Style{FlexGrow: 1, MinHeight: style.Zero}}, files, note)
	return k.Frame(widget.Host("FilePicker", panel, header, find.line(th, &words), middle, footer))
}

// line returns the row of a file. One that can neither be chosen nor opened is there only for orientation.
func (p *FilePickerProps) line(
	th *style.Theme, words *widget.Words, props widget.Props, f *file, matches []text.Range, chosen, able bool,
) element.Node {
	quiet, accent := widget.Quiet(th), style.Ink{FG: widget.Accent(th, p.Tone, style.Primary)}
	props.Style = style.Style{FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero}
	if !able {
		quiet, props.FG = style.Ink{}, th.FGDisabled
	}
	name := text.Mark(text.Strip(f.name), style.Ink{}, matches...)
	sign := " "
	if f.isDir {
		sign, name = widget.IconChevronRight.Glyph(), append(name, text.Span{Text: "/", Ink: quiet})
	}
	var mode, size element.Node
	if p.ShowPermissions {
		mode = widget.Text(f.mode, style.Style{
			Ink: quiet, TextWrap: style.WrapNone, FlexShrink: style.Off, Width: modeCells,
			When: style.When{style.MaxWidth(3 * modeCells): {Display: style.DisplayNone}},
		})
	}
	if p.ShowSize && !f.isDir {
		size = widget.Fixed(words.FileSize(f.size), quiet)
	}
	return widget.Host("File", props, checkMark(th, p.Tone, chosen, false), mode, widget.Fixed(sign, accent),
		widget.RichText(widget.Props{Style: style.Style{TextWrap: style.WrapTruncate, FlexGrow: 1}}, name...), size)
}
