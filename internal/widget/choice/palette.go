package choice

import (
	"cmp"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/internal/widget/input"
	"github.com/lotekrelay/matrix/internal/widget/list"
	"github.com/lotekrelay/matrix/internal/widget/overlay"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const (
	paletteRows   = 8  // Default maximum visible command rows.
	groupedExtra  = 4  // Extra lines reserved for group headings when Grouped is true.
	leastNameCell = 12 // Minimum command name column width in grouped single-line layout.
	mostNameCell  = 28 // Maximum command name column width in grouped single-line layout.
)

// CommandPaletteProps holds the props for component.CommandPalette.
type CommandPaletteProps struct {
	widget.Props
	Open     state.Prop[bool]
	Commands []widget.Command
	Filter   widget.Filter
	Grouped  bool
	MaxRows  int
}

// CommandPalette renders a component.CommandPalette.
func CommandPalette(p CommandPaletteProps) *element.Element {
	return widget.Render("CommandPalette", p.Key, renderCommandPalette, p)
}

func renderCommandPalette(c *state.Ctx, p CommandPaletteProps) element.Node {
	open := state.UseBinding(c, p.Open)
	dialog := overlay.DialogProps{Props: p.Props, Open: open, NoClose: true}
	dialog.Label = cmp.Or(p.Label, widget.UseWords(c).TypeCommand)
	if dialog.Width == style.Auto {
		dialog.Width = style.Clamp(24, style.Full-6, 72)
	}
	// Render the inner palette only while open so search state resets on each open.
	return overlay.Dialog(dialog, widget.Render("Commands", "", renderPalette, palette{p, open}))
}

// palette holds props for the mounted inner command palette view.
type palette struct {
	CommandPaletteProps
	open state.Binding[bool]
}

func renderPalette(c *state.Ctx, p palette) element.Node {
	th, words := widget.UseTheme(c), widget.UseWords(c)
	marked, mark := state.UseState(c, "")
	query, field := useQuery(c, &p.Filter, mark)
	rowsRef := state.UseRef[*element.Host](c, nil)
	commands := p.Commands
	if commands == nil {
		commands = state.Use(c, widget.Commands)
	}
	r := useRows(c, sourceOf(commands, func(k *widget.Command) *widget.Item { return &k.Item }), &p.Filter,
		query.Get(), false)
	at := r.at(marked, -1)
	useTop(c, rowsRef, r, r.key(at))

	run := func(f list.Ranked) {
		k := &commands[f.Index]
		if !k.Runs() {
			return
		}
		// Close and flush synchronously before running so focus returns to the previous element first.
		state.FlushSync(func() { p.open.Set(false) })
		k.Run()
	}
	in := widget.Props{ID: widget.SuffixID(p.ID, "search"), Label: words.Search, AutoFocus: true}
	in.OnKeyDown = func(ev *event.KeyEvent) {
		switch {
		case widget.IsKey(ev, event.KeyEscape) && query.Get() != "":
			widget.Take(ev)
			query.Set("")
			mark(r.key(at))
		case widget.IsKey(ev, event.KeyEnter):
			widget.Take(ev)
			if !ev.Repeat && at >= 0 {
				run(r.found[at])
			}
		case widget.IsRowKey(ev):
			widget.Take(ev)
			list.Key(rowsRef.Current, ev)
		}
	}

	names, grouped := 0, false
	for i := range commands {
		names = max(names, text.Width(commands[i].Label))
		grouped = grouped || commands[i].Group != ""
	}
	general := ""
	if grouped {
		general = words.General
	}
	height := func(i int) int {
		if !p.Grouped && commands[i].Description != "" {
			return 2
		}
		return 1
	}
	look := style.Style{Height: style.Cells(p.lines(th, r, height, general))}
	if p.Height != style.Auto {
		look = style.Style{FlexGrow: 1, MinHeight: style.Zero}
	}

	var shown element.Node
	if len(r.found) == 0 && !p.Filter.Loading {
		shown = widget.Host("Rows", widget.Props{Style: look}, nothing(th, p.Filter.Empty, words.NoCommands))
	} else {
		shown = rowList{
			Props: widget.Props{Style: look}, handle: rowsRef, marked: r.key(at), mark: mark, passive: true,
			general: general, flat: !p.Grouped, height: height, activate: run,
			loading: p.Filter.Loading && len(r.found) == 0,
			draw: func(f list.Ranked, _ style.State) element.Node {
				return p.line(th, r, &commands[f.Index], f, min(max(names, leastNameCell), mostNameCell))
			},
		}.element(r)
	}
	return element.Fragment(input.SearchBar{
		Props: in, Tone: p.Tone, Query: field, Loading: p.Filter.Loading, Framed: true,
		Placeholder: cmp.Or(p.Filter.Placeholder, words.TypeCommand),
	}.Element(th, words), shown)
}

// lines computes the fixed row-area height from the full command list so the
// dialog does not resize while filtering.
func (p *palette) lines(th *style.Theme, r *rows, height func(i int) int, general string) int {
	most := cmp.Or(max(p.MaxRows, 0), paletteRows)
	if p.Grouped {
		n := r.lines(th)
		if general != "" {
			for i := range r.count {
				if r.item(i).Group == "" {
					n++ // Account for the fallback heading on ungrouped commands.
					break
				}
			}
		}
		return min(max(n, 1), list.Lines(th, most, 0, 1)+groupedExtra)
	}
	// Account for two-line rows when commands include descriptions.
	shown, more := min(r.count, most), 0
	for i := range shown {
		more += height(i) - 1
	}
	return max(list.Lines(th, shown, 0, 1)+more, 1)
}

// line renders a single command row with its shortcut aligned at the end.
func (p *palette) line(th *style.Theme, r *rows, k *widget.Command, f list.Ranked, names int) element.Node {
	quiet := widget.QuietIn(th, k.Disabled)
	var icon, badge, key, description, group element.Node
	if k.Icon != "" {
		icon = widget.Fixed(k.Icon.Glyph(), style.Ink{})
	}
	if k.Badge != "" {
		badge = widget.Fixed(k.Badge, quiet)
	}
	if len(k.Keys) > 0 {
		key = widget.Fixed(event.KeyName(k.Keys[0]), quiet)
	}
	name := style.Style{TextWrap: style.WrapTruncate}
	row := style.Style{FlexDirection: style.Row, Gap: 1, FlexGrow: 1, MinWidth: style.Zero}
	label := func() element.Node {
		return widget.RichText(widget.Props{Style: name}, text.Mark(k.Label, style.Ink{}, f.Matches...)...)
	}
	if p.Grouped {
		if k.Description != "" {
			name.Width = style.Cells(names) // Align descriptions across rows.
			description = widget.Text(k.Description, style.Style{
				Ink: quiet, TextWrap: style.WrapTruncate, FlexGrow: 1, FlexBasis: style.Zero, MinWidth: style.Zero,
			})
		} else {
			description = widget.Spacer()
		}
		return widget.Host("Command", widget.Props{Style: row},
			icon, label(), badge, description, groupOf(th, r, &k.Item), key)
	}
	if k.Group != "" {
		group = widget.Fixed(k.Group, quiet)
	}
	first := widget.Host("Command", widget.Props{Style: row},
		widget.ItemHead(th, &k.Item, style.Ink{}, f.Matches), widget.Spacer(), group, key)
	if k.Description == "" {
		return first
	}
	return element.Fragment(first, widget.Line(k.Description, quiet))
}
