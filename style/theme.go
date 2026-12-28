package style

import (
	"cmp"

	"github.com/lotekrelay/matrix/internal/names"
	"github.com/lotekrelay/matrix/internal/theme"
)

// Settings are what there is to a theme beside its colors. A field at its zero value is not set, and inherits: from the
// theme around it, and at the root from the terminal.
type Settings struct {
	Scheme          Scheme      // Dark or light.
	Density         Density     // Space that components leave.
	Render          RenderMode  // What surfaces are drawn with.
	Motion          MotionLevel // Whether things move.
	Light           Side        // Corner that light falls from, such as Top|Left.
	ShadowIntensity float64     // How far shadows and elevation stand out, as a change in lightness.
}

// Seed is what a [Theme] grows from. Colors that are not set are inherited as well.
type Seed struct {
	Settings
	Background Color // Color of the page. One that suits the other scheme keeps its hue and takes a fitting lightness.
	Text       Color // Color of text.
	Primary    Color // Main accent.
	Secondary  Color // Second accent.
}

// Theme is what components are drawn with: settings with nothing left open, and the colors that a [Seed] has grown into,
// with enough contrast to read.
type Theme struct {
	Settings

	BG          Color // The page.
	BGSecondary Color // Panels on the page.
	BGInset     Color // Wells sunk into it, such as text fields.
	Backdrop    Color // Veil behind a dialog.

	FG          Color // Text.
	FGSecondary Color // Text of less weight.
	FGHighlight Color // Text of more weight.
	FGDisabled  Color // Text of what takes no input.
	Selection   Color // Background of selected text and items.

	Border        Color // Lines around things.
	BorderFocused Color // Lines around what has the focus.
	Scrollbar     Color // Thumb of a scrollbar.
	ShadowLight   Color // Lit side of a raised surface.
	ShadowDark    Color // Shaded side of a raised surface.

	Primary   Color // Main accent.
	Secondary Color // Second accent.
	Success   Color // What went well.
	Warning   Color // What needs attention.
	Danger    Color // What went wrong or destroys something.

	seed theme.Seed // Colors that it has grown from, for With to grow it again.
}

// NewTheme returns the theme that seed grows into on its own. What is not set is dark and has the built-in colors.
func NewTheme(seed Seed) Theme {
	return Theme{}.With(seed)
}

// With returns the theme that seed grows into inside t. What is not set stays as it is in t.
func (t Theme) With(seed Seed) Theme {
	was := theme.Look{Light: t.Scheme == Light, Depth: t.ShadowIntensity}
	t.Settings = Settings{
		Scheme:          cmp.Or(seed.Scheme, t.Scheme, Dark),
		Density:         cmp.Or(seed.Density, t.Density, Comfortable),
		Render:          cmp.Or(seed.Render, t.Render),
		Motion:          cmp.Or(seed.Motion, t.Motion, MotionFull),
		Light:           cmp.Or(seed.Light, t.Light, Top|Left),
		ShadowIntensity: cmp.Or(max(seed.ShadowIntensity, 0), t.ShadowIntensity, theme.DefaultDepth),
	}
	theme.Grow([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, &t.seed, was, theme.Look{Light: t.Scheme == Light, Depth: t.ShadowIntensity}, theme.Seed{
		Page:      uint64(seed.Background),
		Text:      uint64(seed.Text),
		Primary:   uint64(seed.Primary),
		Secondary: uint64(seed.Secondary),
	})
	return t
}

// Tone returns the color of tone.
func (t Theme) Tone(tone Tone) Color {
	return theme.Tone([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, t.Scheme == Light, uint8(tone))
}

// Paint returns the colors that s has in state: what it is filled with, the text on it, and its edge.
func (t Theme) Paint(s Surface, state State) (fill, ink, edge Color) {
	return theme.Paint([...]*Color{
		&t.BG, &t.BGSecondary, &t.BGInset, &t.Backdrop, &t.FG, &t.FGSecondary, &t.FGHighlight, &t.FGDisabled,
		&t.Selection, &t.Border, &t.BorderFocused, &t.Scrollbar, &t.ShadowLight, &t.ShadowDark,
		&t.Primary, &t.Secondary, &t.Success, &t.Warning, &t.Danger,
	}, t.Scheme == Light, theme.Surface{
		Material:  uint8(s.Material),
		Tone:      uint8(s.Tone),
		Elevation: int8(s.Elevation),
	}, uint16(state))
}

// Scheme is the polarity of a theme.
type Scheme uint8

// Schemes.
const (
	SchemeAuto Scheme = iota // That of the terminal, or of the theme around it.
	Dark                     // Light text on a dark page.
	Light                    // Dark text on a light page.
)

// Toggle returns the other scheme.
func (s Scheme) Toggle() Scheme {
	if s == Light {
		return Dark
	}
	return Light
}

// String returns "auto", "dark" or "light".
func (s Scheme) String() string {
	return names.Scheme(uint8(s))
}

// Density is how much space components leave.
type Density uint8

// Densities.
const (
	DensityAuto Density = iota // That of the theme around it.
	Comfortable                // The usual space.
	Compact                    // Little space, and controls of a single row.
	Spacious                   // More space.
)

// RenderMode is what surfaces and controls are drawn with.
type RenderMode uint8

// Render modes.
const (
	RenderAuto RenderMode = iota // Pixel Mode where the terminal can put images under its own text, else Text Mode.
	TextMode                     // Terminal cells, everywhere.
	PixelMode                    // Images, wherever the terminal can show any.
)

// String returns "auto", "text" or "pixel".
func (m RenderMode) String() string {
	return names.RenderMode(uint8(m))
}

// MotionLevel is whether things move, as a user prefers it.
type MotionLevel uint8

// Motion levels.
const (
	MotionAuto    MotionLevel = iota // That of the theme around it.
	MotionFull                       // Things move.
	MotionReduced                    // Things change at once.
)
