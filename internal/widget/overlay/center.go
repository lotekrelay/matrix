package overlay

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// copiedTime is how long a button says that it has copied something.
const copiedTime = 1500 * time.Millisecond

// center is the props of the list of all toasts.
type center struct{ toaster *Toaster }

func renderToastCenter(c *state.Ctx, p center) element.Node {
	t := p.toaster
	open := state.Use(c, state.Select(t.toasts, func(s *toasts) bool { return s.open }))
	props := DialogProps{
		Side: style.Right, Open: state.Bind(open, func(next bool) { t.show(next, "") }),
	}
	props.Label = widget.UseWords(c).Notifications
	props.Width = style.Clamp(46, style.Pct(45), 62)
	issues, setIssues := state.UseState(c, false)
	entries := state.Use(c, state.Select(t.toasts, func(s *toasts) []entry {
		if !s.open {
			return nil // Nobody sees them.
		}
		return s.entries
	}))
	last := state.UseRef(c, entries)
	state.UseLayoutEffect(c, func() state.Cleanup {
		if open {
			last.Current = entries
		} else {
			setIssues(false)
		}
		return nil
	}, state.On(open, entries))
	if !open {
		entries = last.Current // They stay on the list while that slides out.
	}
	entries = slices.Clone(entries)
	slices.Reverse(entries)
	props.Header = p.header(c, entries, issues, setIssues)
	if len(entries) > 0 {
		props.Footer = widget.Line(widget.UseWords(c).CloseHint, widget.Quiet(widget.UseTheme(c)))
		props.Actions = p.clear(c)
	}
	if issues {
		entries = slices.DeleteFunc(entries, func(e entry) bool { return !e.isIssue() })
	}
	return Dialog(props, widget.Render("ToastList", "", renderToastList, list{center: p, entries: entries}))
}

// header returns the title with the number of toasts, and below it what to list.
func (p *center) header(c *state.Ctx, entries []entry, issues bool, set func(issues bool)) element.Node {
	th, words := widget.UseTheme(c), widget.UseWords(c)
	bold := style.Ink{Attrs: style.Bold, FG: th.FGHighlight}
	if len(entries) == 0 {
		return widget.Line(words.Notifications, bold)
	}
	count := 0
	for i := range entries {
		if entries[i].isIssue() {
			count++
		}
	}
	choice := func(label string, n int, is bool, tone style.Tone) element.Node {
		b := widget.ButtonProps{}
		b.Label, b.Material, b.Tone, b.Height = label+" "+strconv.Itoa(n), style.Plain, tone, 1
		b.State, b.Disabled = style.Selected.If(is == issues), n == 0
		b.OnClick = func(*event.MouseEvent) { set(is) }
		return widget.Button(b)
	}
	return widget.Host("Heading", widget.Props{Style: style.Style{Gap: widget.Gap(th)}},
		widget.Line(words.Notifications, bold),
		widget.Host("Choices", widget.Props{
			Role: "toolbar", Style: style.Style{FlexDirection: style.Row, Gap: 1, Margin: style.Edges{Left: -1}},
		}, choice(words.All, len(entries), false, style.Neutral), choice(words.Issues, count, true, style.Danger)))
}

func (p *center) clear(c *state.Ctx) element.Node {
	b := widget.ButtonProps{}
	b.Label, b.Material, b.Height = widget.UseWords(c).ClearAll, style.Plain, 1
	b.When = style.When{style.Any(style.Hovered, style.FocusVisible): {Surface: style.Surface{Tone: style.Danger}}}
	b.OnClick = func(*event.MouseEvent) { p.toaster.drop(func(entry) bool { return true }) }
	return widget.Button(b)
}

// list is the props of what is in the list of all toasts.
type list struct {
	center
	entries []entry // The newest first.
}

// renderToastList shows a card for each toast. Up and Down go from one to the next, Enter copies what it says, and
// Delete takes it off the list.
func renderToastList(c *state.Ctx, p list) element.Node {
	th := widget.UseTheme(c)
	cards := state.UseMemo(c, func() map[string]*state.RefObject[*element.Host] {
		return make(map[string]*state.RefObject[*element.Host])
	}, state.OnMount)
	at := state.UseMemo(c, func() string { return p.toaster.toasts.Get().at }, state.OnMount)
	if len(p.entries) == 0 {
		return widget.Host("Empty", widget.Props{Style: style.Style{
			FlexGrow: 1, JustifyContent: style.Center, AlignItems: style.Center,
		}}, widget.Text(widget.UseWords(c).NoNotifications, style.Style{Ink: widget.Quiet(th)}))
	}
	first := max(slices.IndexFunc(p.entries, func(e entry) bool { return e.ID == at }), 0)
	focus := func(i int) bool {
		if i < 0 || i >= len(p.entries) {
			return false
		}
		ref := cards[p.entries[i].key]
		if ref != nil {
			ref.Current.Focus()
		}
		return ref != nil
	}
	nodes := make([]element.Node, len(p.entries))
	for i, e := range p.entries {
		if cards[e.key] == nil {
			cards[e.key] = new(state.RefObject[*element.Host])
		}
		nodes[i] = widget.Render("ToastRecord", e.key, renderToastRecord, record{
			toast: e.Toast, ref: cards[e.key], first: i == first,
			move: func(by int) bool { return focus(i + by) },
			remove: func() {
				if !focus(i + 1) {
					focus(i - 1)
				}
				delete(cards, e.key)
				p.toaster.drop(func(o entry) bool { return o.key == e.key })
			},
		})
	}
	return widget.Host("ToastList", widget.Props{Role: "list", Style: style.Style{Gap: 1}}, nodes...)
}

// record is the props of a toast on the list of all.
type record struct {
	toast  Toast
	ref    *state.RefObject[*element.Host]
	first  bool // It gets the focus when the list opens.
	move   func(by int) bool
	remove func()
}

func renderToastRecord(c *state.Ctx, p record) element.Node {
	words := widget.UseWords(c)
	clipboard := state.Use(c, app.Current).Clipboard()
	copied, setCopied := state.UseState(c, false)
	wait := time.Duration(-1)
	if copied {
		wait = copiedTime
	}
	state.UseTimeout(c, wait, func() { setCopied(false) })
	take := func() {
		says := slices.DeleteFunc([]string{p.toast.Title, p.toast.Body, p.toast.Detail}, func(s string) bool {
			return s == ""
		})
		setCopied(clipboard.Write(strings.Join(says, "\n")) == nil)
	}

	shown := p.toast
	shown.Active = false // Here it is one of those that were.
	shown.Title = cmp.Or(shown.Title, titleFor(&words, shown.Tone))
	b := widget.ButtonProps{}
	b.Label, b.Material, b.Height = words.Copy, style.Plain, 1
	b.Margin.Left = -1 // The bar at its side is in the space before the text.
	if copied {
		b.Label, b.Tone = words.Copied+" "+widget.IconCheck.Glyph(), style.Success
	}
	b.OnClick = func(*event.MouseEvent) { take() }
	shown.Action = widget.Host("Actions", widget.Props{Style: style.Style{
		FlexDirection: style.Row, Gap: 1, AlignItems: style.Center,
	}}, widget.Button(b), p.toast.Action)

	card := ToastCardProps{Toast: shown, MaxLines: -1, OnClose: p.remove}
	card.Ref, card.Focusable, card.AutoFocus = p.ref, true, p.first
	card.Width = style.Full
	card.Shadow = style.Off
	card.OnKeyDown = func(ev *event.KeyEvent) {
		own := ev.Target == ev.CurrentTarget
		switch {
		case ev.Mod != 0:
			return
		case ev.Key == event.KeyUp || ev.Key == event.KeyDown:
			by := 1
			if ev.Key == event.KeyUp {
				by = -1
			}
			if !p.move(by) {
				return
			}
		case own && (ev.Key == event.KeyEnter || ev.Key == event.KeySpace):
			take()
		case own && (ev.Key == event.KeyDelete || ev.Key == event.KeyBackspace):
			p.remove()
		default:
			return
		}
		widget.Take(ev)
	}
	return ToastCard(card)
}

// titleFor returns what to call a toast that has no title.
func titleFor(words *widget.Words, tone style.Tone) string {
	switch tone {
	case style.Success:
		return words.Success
	case style.Warning:
		return words.Warning
	case style.Danger:
		return words.Error
	}
	return words.Notice
}

// ToastTrigger is component.ToastTrigger. While there are unread toasts it has the tone of the most urgent one, and
// shows how many there are after its label.
func ToastTrigger(p widget.ButtonProps) *element.Element {
	return widget.Render("ToastTrigger", p.Key, renderToastTrigger, p)
}

// unread is what a trigger shows.
type unread struct {
	count int
	tone  style.Tone
	open  bool
}

func renderToastTrigger(c *state.Ctx, p widget.ButtonProps) element.Node {
	t := state.Use(c, toasterContext)
	news := state.Use(c, selected(t, func(s *toasts) unread {
		u, worst := unread{open: s.open}, -1
		for i := range s.entries {
			if e := &s.entries[i]; e.Unread {
				u.count++
				if e.urgency() > worst {
					u.tone, worst = e.tone(), e.urgency()
				}
			}
		}
		return u
	}))
	if p.Label == "" {
		p.Name = cmp.Or(p.Tooltip, widget.UseWords(c).Notifications)
	}
	icon := widget.Icon("○")
	if news.count > 0 {
		icon = "●"
		p.Label = strings.TrimSpace(p.Label + " " + strconv.Itoa(news.count))
		p.Tone = cmp.Or(p.Tone, news.tone)
	}
	p.Icon = cmp.Or(p.Icon, icon)
	p.MinWidth = cmp.Or(p.MinWidth, 7) // What is beside it does not move when a number appears.
	p.State |= style.Expanded.If(news.open)
	p.OnClick = widget.Then(p.OnClick, func(*event.MouseEvent) { t.show(!news.open, "") })
	return widget.Button(p)
}
