package runtime

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// surrounds is what the theme follows of the terminal.
type surrounds struct {
	scheme style.Scheme
	images bool // It can show images,
	under  bool // also under its text.
}

func surroundsOf(caps session.Caps, graphics screen.Graphics) surrounds {
	return surrounds{
		scheme: caps.Scheme,
		images: graphics != screen.GraphicsNone,
		under:  graphics == screen.GraphicsKitty,
	}
}

// grow returns the theme that seed grows into on a terminal, with nothing left open.
func (r *Root) grow(seed style.Seed, at surrounds) style.Theme {
	if seed.Scheme == style.SchemeAuto {
		seed.Scheme = at.scheme
	}
	pixels := seed.Render == style.RenderAuto && at.under || seed.Render == style.PixelMode && at.images
	seed.Render = style.TextMode
	if pixels {
		seed.Render = style.PixelMode
	}
	return style.NewTheme(seed)
}

// terminalOf returns what the writer has to know about a terminal, without the features that are not to be used.
func terminalOf(caps session.Caps, without session.Feature) screen.Terminal {
	t := screen.Terminal{
		Sync:          caps.SyncOutput && without&session.FeatureSyncOutput == 0,
		SyncHold:      caps.SyncHold,
		ScrollRegions: without&session.FeatureScrollRegions == 0,
		Links:         caps.OSC8,
		Clusters:      caps.UnicodeCore,
		KeyedGlyphs:   caps.ColorKeyedGlyphs,
		Tmux:          caps.InTmux,
		Screen:        caps.InScreen,
		BG:            caps.Background,
		Cell:          caps.Cell,
	}
	if caps.ColorProfile > session.ProfileAuto {
		t.Profile = screen.Profile(caps.ColorProfile - session.ProfileTrueColor)
	}
	switch {
	case caps.KittyGraphics:
		t.Graphics = screen.GraphicsKitty
	case caps.ITerm2Graphics:
		t.Graphics = screen.GraphicsITerm2
	case caps.Sixel:
		t.Graphics = screen.GraphicsSixel
	}
	return t
}

// capsChanged brings everything up to date with what the terminal can do and which colors it has.
func (r *Root) capsChanged() {
	r.writer.SetTerminal(terminalOf(r.shownCaps(), r.windows.modes.Without))
	r.surrounds.Set(surroundsOf(r.Caps(), r.writer.Graphics()))
	r.redraw = true
}

// Contexts of what is around a component.
var (
	Theme     = state.NewContext(style.NewTheme(style.Seed{Settings: style.Settings{Render: style.TextMode}}))
	ThemeSeed = state.NewContext(state.Bind(style.Seed{}, nil))
)

// top is the component at the top of the tree, around what the program shows. It has the theme.
type top struct{}

// topOf returns the element for node to be the tree of a root.
func topOf(node element.Node) *fiber.Elem {
	var t fiber.Taker
	element.New[*fiber.Taker](nil, &t, element.New[top](nil, top{}, node))
	return t.Elem
}

// Build implements [fiber.Builder].
func (top) Build() fiber.Elem {
	return fiber.Elem{
		Kind: fiber.KindComponent, Type: top{}, Name: "Root", Props: top{},
		Component: fiber.Func[*state.Ctx, top, element.Node](renderTop),
	}
}

func renderTop(c *state.Ctx, _ top) element.Node {
	r := Of(c)
	seed := state.UseBinding(c, state.Default(r.opts.Theme))
	theme := r.grow(seed.Get(), state.Use(c, r.surrounds))
	state.UseInsertionEffect(c, func() state.Cleanup {
		r.setTheme(seed.Get(), theme)
		return nil
	}, state.On(seed.Get(), theme))
	children := element.Children(c)
	inner := element.New[inside](nil, inside{r}, children...)
	return element.Provide(Theme, theme, element.Provide(ThemeSeed, seed, element.New[current](nil, current{r}, inner)))
}

func (r *Root) setTheme(seed style.Seed, theme style.Theme) {
	r.mu.Lock()
	r.seed = seed
	r.mu.Unlock()
	r.tree.SetTheme(&theme)
	r.windows.changed = true // Its colors may depend on the scheme.
	r.redraw = true
}

// current provides the value of app.Current, whose type this package cannot name.
type current struct{ root *Root }

// Build implements [fiber.Builder].
func (p current) Build() fiber.Elem {
	if p.root.opts.Current == nil {
		return fiber.Elem{Kind: fiber.KindFragment}
	}
	return fiber.Elem{Kind: fiber.KindProvider, Type: p.root.opts.Current, Props: p.root.app}
}

// inside is a fragment inside of everything that the root provides. Whoever reads something at the root reads it there.
type inside struct{ root *Root }

// Build implements [fiber.Builder].
func (p inside) Build() fiber.Elem {
	return fiber.Elem{Kind: fiber.KindFragment, Ref: p.root, Attach: func(f any) func() {
		p.root.host.inside = f.(*fiber.Fiber)
		return nil
	}}
}
