package widget

import (
	"cmp"
	"context"
	"slices"
	"sync/atomic"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// ButtonProps are the props of a component.Button.
type ButtonProps struct {
	Props
	Icon    Icon
	Command *Command
	Action  state.Action
	Submit  bool
	Name    string // What it is called if that is not its Label, which shows, or else its Tooltip.
	NoFocus bool   // It never takes the focus, for a button on something that has only come up.
}

// Button is component.Button.
func Button(p ButtonProps, children ...element.Node) *element.Element {
	return Render("Button", p.Key, renderButton, p, children...)
}

func renderButton(c *state.Ctx, p ButtonProps) element.Node {
	th := UseTheme(c)
	in := state.Use(c, groupContext)
	grouped := in.is
	pending, start := state.UseTransition(c)
	running := state.UseMemo(c, func() *atomic.Bool { return new(atomic.Bool) }, state.OnMount)
	if k := p.Command; k != nil {
		p.Label, p.Icon = cmp.Or(p.Label, k.Label), cmp.Or(p.Icon, k.Icon)
		p.Disabled = p.Disabled || k.Disabled
	}
	var around *form
	if p.Submit {
		at := state.Use(c, state.Select(formScope, func(s scope) scope {
			return scope{form: s.form, pending: s.pending}
		}))
		around, pending = at.form, pending || at.pending
	}
	busy := pending || p.State.Has(style.Busy)

	clicked := p.OnClick
	p.OnClick = func(ev *event.MouseEvent) {
		if busy || running.Load() {
			Take(ev)
			return
		}
		if clicked != nil {
			if clicked(ev); ev.DefaultPrevented() {
				return
			}
		}
		if p.Command != nil && p.Command.Run != nil {
			p.Command.Run()
		}
		switch {
		case around != nil:
			around.submit(p.Action)
		case p.Action != nil:
			running.Store(true)
			start.Go(func(ctx context.Context) error {
				defer running.Store(false)
				return p.Action(ctx)
			})
		}
	}

	surface := p.Surface
	if surface.Material == style.MaterialAuto && grouped {
		surface.Material = style.Plain // The group has a surface for all of its buttons.
	}
	surface.Material = cmp.Or(surface.Material, style.Tint)
	if surface.Tone == style.ToneAuto {
		surface.Tone = style.Neutral
		if surface.Material == style.Solid {
			surface.Tone = style.Primary
		}
	}
	if !p.State.Has(style.Selected) { // That stands out by itself.
		surface.Elevation = cmp.Or(surface.Elevation, Above(c, th))
	}
	single := grouped || IsSingle(th, &p.Style) || surface.Material == style.Plain && p.Height == style.Auto
	look := *state.UseMemo(c, func() *style.Style {
		look := ButtonStyle(th, surface, single)
		return &look
	}, state.On(*th, surface, single))
	children := element.Children(c)
	icon := p.Icon.Glyph()
	var mark element.Node
	switch {
	case busy:
		mark = Render("Spinner", "", renderGlyphs, SpinnerFrames{})
		if icon == "" && look.Padding.Left > 1 {
			look.Padding.Left--
			look.Padding.Right--
		} else if icon == "" {
			look.Padding = style.XY(0, 0) // The spinner takes the space beside the label, so the width stays.
		}
	case icon != "":
		mark = Fixed(icon, style.Ink{})
	}
	var label element.Node
	if p.Label != "" {
		ink := style.Ink{}
		if surface.Material == style.Solid || p.State.Has(style.Selected) {
			ink.Attrs = style.Bold
		}
		label = Line(p.Label, ink)
	}

	props := p.Dress(look).As("button")
	props.Label = cmp.Or(p.Name, p.Label, p.Tooltip)
	if props.Shortcut == "" && p.Command != nil && len(p.Command.Keys) > 0 {
		props.Shortcut = p.Command.Keys[0]
	}
	props.Focusable = !p.NoFocus
	props.State |= style.Busy.If(busy)
	return Host("Button", props, append([]element.Node{mark, label}, children...)...)
}

// group is what a [ButtonGroup] tells the buttons in it, which has the surface for all of them then.
type group struct {
	is    bool
	lined bool // There are lines between the buttons.
}

var groupContext = state.NewContext(group{})

// ButtonGroup is component.ButtonGroup.
func ButtonGroup(p Props, children ...element.Node) *element.Element {
	return Render("ButtonGroup", p.Key, renderButtonGroup, p, separate(children, isVertical(p.FlexDirection))...)
}

// separate puts lines between children. Every child keeps its place, also when another one comes or goes.
func separate(children []element.Node, vertical bool) []element.Node {
	if vertical {
		return children
	}
	all := make([]element.Node, 2*len(children))
	started := false
	for i, child := range children {
		if IsNothing(child) {
			continue
		}
		if started {
			all[2*i] = Render("Divider", "", renderGroupLine, groupLine{})
		}
		all[2*i+1], started = child, true
	}
	return all
}

// IsNothing reports whether node shows nothing.
func IsNothing(node element.Node) bool {
	e, ok := node.(*element.Element)
	return node == nil || ok && e == nil
}

// HasNothing reports whether none of nodes shows anything.
func HasNothing(nodes []element.Node) bool {
	return !slices.ContainsFunc(nodes, func(node element.Node) bool { return !IsNothing(node) })
}

// groupLine is the props of the line between two parts of a group.
type groupLine struct{}

func renderGroupLine(c *state.Ctx, _ groupLine) element.Node {
	if in := state.Use(c, groupContext); !in.lined {
		return nil // The button that is in use is a surface of its own on that of the group, and shows where it ends.
	}
	return Divider(Props{Style: style.Style{FlexDirection: style.Column}})
}

func renderButtonGroup(c *state.Ctx, p Props) element.Node {
	th := UseTheme(c)
	surface := p.Surface
	pictured := th.Render == style.PixelMode
	if !pictured && surface.Material == style.MaterialAuto {
		// In Text Mode the group is a well, as a row of choices on a page is: the buttons in it are text, and the one
		// in use is raised from it.
		surface.Material, surface.Elevation = style.Panel, cmp.Or(surface.Elevation, -1)
	}
	surface.Material, surface.Tone = cmp.Or(surface.Material, style.Tint), cmp.Or(surface.Tone, style.Neutral)
	surface.Elevation = cmp.Or(surface.Elevation, Above(c, th))
	vertical := isVertical(p.FlexDirection)
	look := style.Style{
		Surface: surface, FlexDirection: style.Row, AlignItems: style.Center,
		AlignSelf: style.Start, When: Still(th, surface),
	}
	if vertical {
		look.AlignItems = style.Stretch
	}
	if !IsSingle(th, &p.Style) || vertical {
		look.Border.Frame = frameOf(surface)
	}
	in := group{is: true, lined: pictured || p.Border.Frame != ""}
	props := p.Dress(look).As("toolbar")
	return Host("ButtonGroup", props, OnSurface(th, &props.Style,
		element.Provide(groupContext, in, element.Children(c)...)))
}
