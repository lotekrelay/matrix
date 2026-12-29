package component

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
)

// BadgeProps configures a [Badge].
type BadgeProps struct {
	Props
	Icon  Icon // Icon displayed before the label.
	Count int  // Numeric count displayed when Label is empty.
	Max   int  // Upper cap for Count before displaying a "+" suffix (for example, "99+"); zero means uncapped.
}

// Badge renders a short label or count inside a pill capsule.
func Badge(props BadgeProps) *element.Element {
	return widget.Badge(widget.BadgeProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Count: props.Count, Max: props.Max,
	})
}

// ProgressProps configures a [Progress] bar.
type ProgressProps struct {
	Props
	Value         float64 // Current progress, from 0 to Max.
	Max           float64 // Completion value; zero defaults to 1.
	Buffer        float64 // Secondary buffered progress value ahead of Value.
	Indeterminate bool    // Animates continuous activity without a known completion fraction.
	ShowPercent   bool    // Displays the completion percentage after the bar.
	SyncWindow    bool    // Mirrors progress to the terminal tab indicator via [app.Status].
}

// Progress renders a progress bar.
func Progress(props ProgressProps) *element.Element {
	return widget.Progress(widget.ProgressProps{
		Props: widget.Props(props.Props), Value: props.Value, Max: props.Max, Buffer: props.Buffer,
		Indeterminate: props.Indeterminate, ShowPercent: props.ShowPercent, SyncWindow: props.SyncWindow,
	})
}

// SpinnerFrames defines the frame sequence and cadence for a [Spinner].
type SpinnerFrames struct {
	Glyphs []string      // Frame strings cycled in order.
	Every  time.Duration // Duration per frame; zero defaults to 80ms.
}

// Built-in spinner animations.
var (
	SpinnerDot      = SpinnerFrames{Glyphs: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}}
	SpinnerLine     = SpinnerFrames{Glyphs: []string{"|", "/", "-", "\\"}}
	SpinnerMiniDot  = SpinnerFrames{Glyphs: []string{"⠋", "⠙", "⠚", "⠞", "⠖", "⠦", "⠴", "⠲", "⠳", "⠓"}}
	SpinnerPulse    = SpinnerFrames{Glyphs: []string{"█", "▓", "▒", "░", "▒", "▓"}}
	SpinnerPoints   = SpinnerFrames{Glyphs: []string{"∙∙∙", "●∙∙", "∙●∙", "∙∙●"}}
	SpinnerMeter    = SpinnerFrames{Glyphs: []string{"▱▱▱", "▰▱▱", "▰▰▱", "▰▰▰", "▰▰▱", "▰▱▱"}}
	SpinnerEllipsis = SpinnerFrames{Glyphs: []string{"   ", ".  ", ".. ", "..."}}
	SpinnerGlobe    = SpinnerFrames{Glyphs: []string{"🌍", "🌎", "🌏"}}
	SpinnerMoon     = SpinnerFrames{Glyphs: []string{"🌑", "🌒", "🌓", "🌔", "🌕", "🌖", "🌗", "🌘"}}
	SpinnerJump     = SpinnerFrames{Glyphs: []string{"⢄", "⢂", "⢁", "⡁", "⡈", "⡐", "⡠"}}
)

// SpinnerProps configures a [Spinner].
type SpinnerProps struct {
	Props
	Frames SpinnerFrames // Frame sequence to animate; zero defaults to [SpinnerDot].
}

// Spinner renders an animated activity indicator with an optional Label beside it.
func Spinner(props SpinnerProps) *element.Element {
	return widget.Spinner(widget.SpinnerProps{
		Props: widget.Props(props.Props), Frames: widget.SpinnerFrames(props.Frames),
	})
}

// LoadingMatrixProps configures a [LoadingMatrix].
type LoadingMatrixProps struct {
	Props
	Size  int           // Grid width and height in tiles; zero defaults to 3.
	Every time.Duration // Interval between animation steps; zero defaults to 50ms.
}

// LoadingMatrix renders a wave animation across a square grid of tiles with an optional Label below.
func LoadingMatrix(props LoadingMatrixProps) *element.Element {
	return widget.LoadingMatrix(widget.LoadingMatrixProps{
		Props: widget.Props(props.Props), Size: props.Size, Every: props.Every,
	})
}
