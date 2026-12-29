package widget

import (
	"cmp"
	"math"
	"strconv"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// BadgeProps holds the props for component.Badge.
type BadgeProps struct {
	Props
	Icon  Icon
	Count int
	Max   int
}

// Badge implements component.Badge.
func Badge(p BadgeProps) *element.Element {
	label := p.Label
	if label == "" && (p.Icon == "" || p.Count != 0) {
		if label = strconv.Itoa(p.Count); p.Max > 0 && p.Count > p.Max {
			label = strconv.Itoa(p.Max) + "+"
		}
	}
	if icon := p.Icon.Glyph(); icon != "" && label != "" {
		label = icon + " " + label
	} else if icon != "" {
		label = icon
	}
	props := p.Dress(style.Style{
		Surface: style.Surface{Material: style.Tint, Tone: style.Primary}, Padding: style.XY(1, 0),
		FlexShrink: style.Off, TextWrap: style.WrapTruncate, TextAlign: style.Center, Ink: style.Ink{Attrs: style.Bold},
	})
	return RichText(props, text.Span{Text: label})
}

// SpinnerFrames mirrors component.SpinnerFrames and is directly convertible to it.
type SpinnerFrames struct {
	Glyphs []string
	Every  time.Duration
}

// spinnerDot is the default spinner frame sequence, matching component.SpinnerDot.
var spinnerDot = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// spinnerTime is the default duration of each spinner frame.
const spinnerTime = 80 * time.Millisecond

// renderGlyphs cycles through p.Glyphs, inheriting the surrounding foreground color.
func renderGlyphs(c *state.Ctx, p SpinnerFrames) element.Node {
	if len(p.Glyphs) == 0 {
		p.Glyphs = spinnerDot
	}
	widest := 0
	for _, glyph := range p.Glyphs {
		widest = max(widest, text.Width(glyph))
	}
	glyph := p.Glyphs[usePhase(c, true, cmp.Or(p.Every, spinnerTime), len(p.Glyphs))]
	return Text(glyph, style.Style{
		Width: style.Cells(widest), TextWrap: style.WrapNone, FlexShrink: style.Off, Ornament: style.On,
	})
}

// SpinnerProps holds the props for component.Spinner.
type SpinnerProps struct {
	Props
	Frames SpinnerFrames
}

// Spinner implements component.Spinner.
func Spinner(p SpinnerProps) *element.Element { return Render("Spinner", p.Key, renderSpinner, p) }

func renderSpinner(c *state.Ctx, p SpinnerProps) element.Node {
	th := UseTheme(c)
	var label element.Node
	if p.Label != "" {
		label = Line(p.Label, Quiet(th))
	}
	props := p.Dress(style.Style{
		FlexDirection: style.Row, Gap: 1, Ink: style.Ink{FG: Accent(th, p.Tone, style.Primary)},
	}).As("status")
	return Host("Spinner", props, Render("Frames", "", renderGlyphs, p.Frames), label)
}

// ProgressProps holds the props for component.Progress.
type ProgressProps struct {
	Props
	Value         float64
	Max           float64
	Buffer        float64
	Indeterminate bool
	ShowPercent   bool
	SyncWindow    bool
}

// Progress implements component.Progress.
func Progress(p ProgressProps) *element.Element { return Render("Progress", p.Key, renderProgress, p) }

const (
	slideSteps = 60                    // Total steps per cycle for an indeterminate progress bar.
	slideTime  = 50 * time.Millisecond // Duration of each animation step.
)

func renderProgress(c *state.Ctx, p ProgressProps) element.Node {
	th := UseTheme(c)
	most := p.Max
	if !(most > 0) {
		most = 1
	}
	done, loaded := share(p.Value/most), share(p.Buffer/most)
	phase := usePhase(c, p.Indeterminate, slideTime, slideSteps)
	if p.Indeterminate && phase == 0 {
		phase = slideSteps / 4 // Show a visible bar when motion is reduced or static.
	}
	revision := UseRevision(c, state.On(done, loaded, p.Indeterminate, phase, p.Tone))

	color := Accent(th, p.Tone, style.Primary)
	bars := []bar{{0, loaded, style.Mix(th.BG, color, 0.45)}, {0, done, color}}
	if p.Indeterminate {
		bars = slidingBars(float64(phase)/slideSteps, color)
	}
	track := Drawing("Track", Props{Style: style.Style{
		FlexGrow: 1, FlexBasis: style.Zero, MinWidth: 4, Height: 1, Ink: style.Ink{FG: th.Border},
	}}, dom.Picture{Revision: revision, Cells: func(b *graphics.Buffer) { drawTrack(b, bars) }})

	var window, label, percent element.Node
	if p.SyncWindow {
		window = Render("WindowStatus", "", renderStatus, statusOf(&p, done))
	}
	if p.Label != "" {
		label = Line(p.Label, Quiet(th))
	}
	if p.ShowPercent && !p.Indeterminate {
		content := strconv.Itoa(int(math.Floor(done*100+1e-9))) + "%"
		percent = Text(content, style.Style{
			Width: 4, TextAlign: style.End, FlexShrink: style.Off, TextWrap: style.WrapNone,
			Ink: style.Ink{FG: color, Attrs: style.Bold},
		})
	}
	look := style.Style{FlexDirection: style.Row, AlignItems: style.Center, Gap: 1}
	if Fills(&p.Style) {
		look.MinWidth = 12 // Prevent collapsing to zero width inside horizontal layouts.
	}
	return Host("Progress", p.Dress(look).As("progressbar"), window, label, track, percent)
}

// share clamps v to [0, 1], mapping NaN to 0.
func share(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	return min(v, 1)
}

// bar represents a colored segment along a progress track in normalized [0, 1] coordinates.
type bar struct {
	from, to float64
	color    style.Color
}

// slidingBars returns the two chasing segments of an indeterminate progress bar at normalized phase t.
func slidingBars(t float64, color style.Color) []bar {
	var long, short bar
	switch {
	case t < 0.1:
		long = bar{0, 4 * t, color}
	case t < 0.6:
		u := (t - 0.1) / 0.5
		long = bar{1.1 * u, 1.1*u + 0.4 + 0.2*u, color}
	}
	switch {
	case t < 0.4:
	case t < 0.6:
		short = bar{0, 3 * (t - 0.4), color}
	case t < 0.9:
		u := (t - 0.6) / 0.3
		short = bar{1.1 * u, 1.1*u + 0.6 - 0.5*u, color}
	}
	return []bar{long, short}
}

// drawTrack draws bars using heavy box-drawing lines over a thin baseline in the
// middle row of b so progress remains legible without color.
func drawTrack(b *graphics.Buffer, bars []bar) {
	y := (b.H - 1) / 2
	for x := range b.W {
		b.Set(style.Point{X: x, Y: y}, graphics.Cell{Text: "─", Width: 1})
	}
	for _, o := range bars {
		from, to := int(math.Round(share(o.from)*float64(b.W))), int(math.Round(share(o.to)*float64(b.W)))
		if to == from && o.to > o.from && o.from < 1 {
			to++ // Show at least one cell for non-zero progress.
		}
		if o.from == 0 && o.to < 1 && to == b.W {
			to-- // Leave the last cell unfilled until progress reaches 100%.
		}
		for x := from; x < to; x++ {
			b.Set(style.Point{X: x, Y: y}, graphics.Cell{Text: "━", Width: 1, Ink: style.Ink{FG: o.color}})
		}
	}
}

func statusOf(p *ProgressProps, done float64) app.Status {
	s := app.Status{State: app.StatusWorking, Message: p.Label, Progress: done}
	switch {
	case p.Indeterminate:
		s.Progress = 0
	case p.Tone == style.Danger:
		s.State = app.StatusError
	case done >= 1:
		s.State = app.StatusDone
	}
	return s
}

func renderStatus(c *state.Ctx, s app.Status) element.Node {
	// Memoize the pointer so identical status values do not trigger window updates.
	return app.Window(app.WindowProps{Status: state.UseMemo(c, func() *app.Status { return &s }, state.On(s))})
}

// LoadingMatrixProps holds the props for component.LoadingMatrix.
type LoadingMatrixProps struct {
	Props
	Size  int
	Every time.Duration
}

const (
	waveSteps = 24                    // Steps per wave cycle in [LoadingMatrix].
	waveTime  = 50 * time.Millisecond // Duration of each wave step.
)

// LoadingMatrix implements component.LoadingMatrix.
func LoadingMatrix(p LoadingMatrixProps) *element.Element {
	return Render("LoadingMatrix", p.Key, renderLoadingMatrix, p)
}

func renderLoadingMatrix(c *state.Ctx, p LoadingMatrixProps) element.Node {
	th := UseTheme(c)
	size := p.Size
	if size <= 0 {
		size = 3
	}
	phase := usePhase(c, true, cmp.Or(p.Every, waveTime), waveSteps)
	color := Accent(th, p.Tone, style.Primary)
	revision := UseRevision(c, state.On(phase, size, color))
	tiles := Drawing("Tiles", Props{Style: style.Style{
		Width: style.Cells(2*size - 1), Height: style.Cells(size), FlexShrink: style.Off,
	}}, dom.Picture{Revision: revision, Cells: func(b *graphics.Buffer) {
		for y := range size {
			for x := range size {
				tile := graphics.Cell{Text: "■", Width: 1, Ink: style.Ink{FG: color.Alpha(waveAt(phase, x, y, size))}}
				b.Set(style.Point{X: 2 * x, Y: y}, tile)
			}
		}
	}})
	var label element.Node
	if p.Label != "" {
		label = Line(p.Label, Quiet(th))
	}
	look := style.Style{AlignItems: style.Center, Gap: Gap(th), FlexShrink: style.Off}
	return Host("LoadingMatrix", p.Dress(look).As("status"), tiles, label)
}

// waveAt returns the alpha factor for tile (x, y) as the pulse wave sweeps diagonally from top-left to bottom-right.
func waveAt(phase, x, y, size int) float64 {
	const (
		length = 12   // Steps for the pulse wave to cross a single tile.
		least  = 0.18 // Minimum alpha at the trough of the wave.
	)
	way := 2 * (x + y)
	if size > 3 {
		way = 8 * (x + y) / (2 * (size - 1)) // Scale diagonal phase delay to keep total sweep duration constant.
	}
	t := float64(phase - way)
	if t < 0 || t >= length {
		return 1
	}
	return least + (1-least)*math.Abs(t-length/2)/(length/2)
}
