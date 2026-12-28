// Package spring computes how a damped spring moves.
package spring

import (
	"math"
	"time"
)

const (
	maxSeconds = 0.1     // Time that a spring moves on by at once at the most, as after a pause.
	maxSteps   = 1 << 12 // Steps that this is divided into at the most.
)

// Params are what a spring is like. A field that is not above zero takes its value from a smooth spring of mass 1,
// which does not overshoot.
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

// Step moves the spring at value on by dt toward target. It returns where it is then, how fast it moves per second, and
// whether it has come to rest.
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
	// The integration is stable only while a step is short against both the damping and the stiffness per unit of mass,
	// so a heavily damped or a very light spring takes more of them.
	step := min(1.0/240, p.Mass/p.Damping, math.Sqrt(p.Mass/p.Stiffness))
	if n := math.Ceil(seconds / step); n > maxSteps {
		// Too stiff to follow step by step. One implicit step is stable for any spring, and still lets a heavily
		// overdamped one creep.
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
