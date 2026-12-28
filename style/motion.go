package style

import (
	"time"

	"github.com/lotekrelay/matrix/internal/spring"
)

// Motion is how something gets from one value to the next: over a set time, or on a spring. The zero Motion is not set.
type Motion struct {
	Duration  time.Duration // Time it takes; zero moves on the spring.
	Ease      Ease          // Curve of a timed move.
	Stiffness float64       // Pull of the spring; zero is no spring.
	Damping   float64       // Friction of the spring.
	Mass      float64       // Weight on the spring; zero is 1.
	Precision float64       // Distance at which the spring has arrived; zero is 0.005.
}

// Built-in motions.
var (
	Instant = Motion{Duration: -1}                // No movement: it is there at once.
	Snappy  = Motion{Stiffness: 320, Damping: 28} // Quick, with hardly any overshoot.
	Smooth  = Motion{Stiffness: 180, Damping: 26} // Even.
	Bouncy  = Motion{Stiffness: 240, Damping: 16} // Overshoots and swings back.
	Gentle  = Motion{Stiffness: 120, Damping: 20} // Slow.
)

// Ease is the curve of a timed [Motion].
type Ease uint8

// Easing curves.
const (
	EaseInOut Ease = iota // Slow at both ends.
	EaseIn                // Slow at the start.
	EaseOut               // Slow at the end.
	Linear                // The same speed throughout.
)

// Spring is a spring in motion, for animation that is driven by hand. Components have app.UseSpring for it.
type Spring struct {
	Value    float64 // Where it is.
	Velocity float64 // How fast it moves, per second.
	Target   float64 // Where it comes to rest.
	Motion   Motion  // Its stiffness, damping and mass.
}

// Step moves s on by dt and reports whether it has come to rest.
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

// Animation is how a view comes, goes or changes in a view transition.
type Animation struct {
	Effect Effect // What it does; not set, it is Fade.
	Side   Side   // Side that Slide and Wipe come from or go to.
	Motion Motion // How it moves; not set, it is Smooth.
}

// Effect is what an [Animation] does.
type Effect uint8

// Effects.
const (
	EffectAuto Effect = iota // Not set.
	EffectNone               // Changes at once.
	Fade                     // Fades the old view into the new one, or in or out where there is only one.
	Slide                    // Moves in or out past a side.
	Wipe                     // Uncovers or covers it from a side.
)
