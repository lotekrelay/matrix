// Package spring implements damped harmonic spring physics and cubic easing curves.
package spring

import (
	"math"
	"time"
)

const (
	maxSeconds = 0.1     // Maximum simulated duration per Step call to clamp pauses.
	maxSteps   = 1 << 12 // Maximum explicit substeps before switching to an implicit step.
)

// Params configures a damped spring. Non-positive fields default to
// Stiffness 180, Damping 26, Mass 1, and Precision 0.005.
type Params struct {
	Stiffness, Damping, Mass, Precision float64
}

func (p Params) settled() Params {
	for _, f := range [...]struct {
		value *float64
		unset float64
	}{{&p.Stiffness, 180}, {&p.Damping, 26}, {&p.Mass, 1}, {&p.Precision, 0.005}} {
		if *f.value <= 0 {
			*f.value = f.unset
		}
	}
	return p
}

// Step advances the spring from value and velocity toward target over dt.
// It returns the updated position, velocity in units per second, and whether
// the spring has settled within p.Precision.
func Step(value, velocity, target float64, p Params, dt time.Duration) (newValue, newVelocity float64, resting bool) {
	p = p.settled()
	arrived := func() bool { return math.Abs(target-value) <= p.Precision && math.Abs(velocity) <= p.Precision }
	if arrived() {
		return target, 0, true
	}
	if dt <= 0 {
		return value, velocity, false
	}
	seconds := min(dt.Seconds(), maxSeconds)
	// Semi-implicit Euler requires a timestep small relative to both mass/damping
	// and sqrt(mass/stiffness) to remain stable.
	step := min(1.0/240, p.Mass/p.Damping, math.Sqrt(p.Mass/p.Stiffness))
	if n := math.Ceil(seconds / step); n > maxSteps {
		// Use a single unconditionally stable implicit Euler step when explicit
		// substepping would exceed maxSteps.
		velocity = (p.Mass*velocity - p.Stiffness*(value-target)*seconds) /
			(p.Mass + p.Damping*seconds + p.Stiffness*seconds*seconds)
		value += velocity * seconds
	} else {
		step = seconds / n
		for range int(n) {
			velocity -= (p.Stiffness*(value-target) + p.Damping*velocity) / p.Mass * step
			value += velocity * step
		}
	}
	if arrived() {
		return target, 0, true
	}
	return value, velocity, false
}
