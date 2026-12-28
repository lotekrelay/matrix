package component

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
)

// BadgeProps are the props of a [Badge].
type BadgeProps struct {
	Props
	Icon  Icon // Icon before the label.
	Count int  // Number to show if there is no Label.
	Max   int  // Highest number to show, with those above it as in "99+"; zero shows any.
}

// Badge is a short label or a number in a capsule.
func Badge(props BadgeProps) *element.Element {
	return widget.Badge(widget.BadgeProps{
		Props: widget.Props(props.Props), Icon: widget.Icon(props.Icon), Count: props.Count, Max: props.Max,
	})
}

// ProgressProps are the props of a [Progress].
type ProgressProps struct {
	Props
	Value         float64 // Progress so far, from 0 to Max.
	Max           float64 // Value at which it is complete; zero is 1.
	Buffer        float64 // Second value ahead of the first, such as what is loaded already.
	Indeterminate bool    // Shows activity without saying how much is done.
	ShowPercent   bool    // Shows the percentage after the bar.
	SyncWindow    bool    // Shows it on the terminal's tab as well, as the [app.Status] of a window does.
}

// Progress is a bar that fills up as something gets done.
func Progress(props ProgressProps) *element.Element {
	return widget.Progress(widget.ProgressProps{
		Props: widget.Props(props.Props), Value: props.Value, Max: props.Max, Buffer: props.Buffer,
		Indeterminate: props.Indeterminate, ShowPercent: props.ShowPercent, SyncWindow: props.SyncWindow,
	})
}

// SpinnerFrames is an animation for a [Spinner].
type SpinnerFrames struct {
	Glyphs []string      // Characters to show, one after the other.
	Every  time.Duration // Time to show each; zero is 80ms.
}

// Built-in animations.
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

// SpinnerProps are the props of a [Spinner].
type SpinnerProps struct {
	Props
	Frames SpinnerFrames // Its animation; zero is [SpinnerDot].
}

// Spinner is a small animation that shows activity, with its Label beside it.
func Spinner(props SpinnerProps) *element.Element {
	return widget.Spinner(widget.SpinnerProps{
		Props: widget.Props(props.Props), Frames: widget.SpinnerFrames(props.Frames),
	})
}

// LoadingMatrixProps are the props of a [LoadingMatrix].
type LoadingMatrixProps struct {
	Props
	Size  int           // Tiles on each side; zero is 3.
	Every time.Duration // Time between steps; zero is 50ms.
}

// LoadingMatrix shows activity as a wave across a square of tiles, with its Label below.
func LoadingMatrix(props LoadingMatrixProps) *element.Element {
	return widget.LoadingMatrix(widget.LoadingMatrixProps{
		Props: widget.Props(props.Props), Size: props.Size, Every: props.Every,
	})
}
