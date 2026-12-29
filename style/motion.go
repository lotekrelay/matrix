package style

import (
	"time"

	"github.com/lotekrelay/matrix/internal/spring"
)

// Motion configures how a value animates between states, using either a fixed duration or spring physics. The zero
// Motion means unset.
type Motion struct {
	Duration  time.Duration // Timed transition duration; zero selects spring physics.
	Ease      Ease          // Easing curve for timed transitions.
	Stiffness float64       // Spring stiffness; zero disables spring physics.
	Damping   float64       // Spring damping coefficient.
	Mass      float64       // Spring mass; zero defaults to 1.
	Precision float64       // Settlement threshold for spring physics; zero defaults to 0.005.
}

// Built-in motion presets.
var (
	Instant = Motion{Duration: -1}                // Snap immediately with no animation.
	Snappy  = Motion{Stiffness: 320, Damping: 28} // Fast spring with minimal overshoot.
	Smooth  = Motion{Stiffness: 180, Damping: 26} // Balanced spring without overshoot.
	Bouncy  = Motion{Stiffness: 240, Damping: 16} // Underdamped spring with visible overshoot.
	Gentle  = Motion{Stiffness: 120, Damping: 20} // Slow, soft spring.
)

// Ease specifies the timing curve of a duration-based [Motion].
type Ease uint8

// Easing curves.
const (
	EaseInOut Ease = iota // Slow start and slow end.
	EaseIn                // Slow start.
	EaseOut               // Slow end.
	Linear                // Constant rate.
)

// Spring tracks the state of a manually stepped spring animation. Components should use app.UseSpring instead.
type Spring struct {
	Value    float64 // Current position.
	Velocity float64 // Current velocity in units per second.
	Target   float64 // Target resting position.
	Motion   Motion  // Spring stiffness, damping, mass, and precision parameters.
}

// Step advances s by dt and reports the new position and whether the spring has settled.
func (s *Spring) Step(dt time.Duration) (value float64, resting bool) {
	if s.Motion.Duration < 0 {
		s.Value, s.Velocity = s.Target, 0
		return s.Value, true
	}
	s.Value, s.Velocity, resting = spring.Step(s.Value, s.Velocity, s.Target, spring.Params{
		Stiffness: s.Motion.Stiffness,
		Damping:   s.Motion.Damping,
		Mass:      s.Motion.Mass,
		Precision: s.Motion.Precision,
	}, dt)
	return s.Value, resting
}

// Animation configures how a view enters, exits, or updates during a view transition.
type Animation struct {
	Effect Effect // Transition effect; defaults to Fade when unset.
	Side   Side   // Edge direction used by Slide and Wipe effects.
	Motion Motion // Animation timing or spring; defaults to Smooth when unset.
}

// Effect selects the visual effect for an [Animation].
type Effect uint8

// Transition effects.
const (
	EffectAuto Effect = iota // Unset.
	EffectNone               // Switch immediately with no transition.
	Fade                     // Cross-fade between views, or fade in/out for a single view.
	Slide                    // Slide in from or out past a side.
	Wipe                     // Reveal or conceal from a side.
)
