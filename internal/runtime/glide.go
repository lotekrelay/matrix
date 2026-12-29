package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/internal/spring"
	"github.com/lotekrelay/matrix/style"
)

// glide interpolates a scalar value toward a target using either an easing
// curve or a spring simulation. The zero value is at rest at 0.
type glide struct {
	value  float64
	speed  float64 // Velocity in units per second for spring motion.
	target float64

	from  float64 // Starting value for duration-based easing.
	spent time.Duration
}

// jump moves g immediately to target with zero velocity.
func (g *glide) jump(target float64) { *g = glide{value: target, target: target} }

// head sets a new target starting from g's current value.
func (g *glide) head(target float64) {
	g.target, g.from, g.spent = target, g.value, 0
}

// step advances g by dt according to m and reports whether g has reached its target.
func (g *glide) step(m style.Motion, dt time.Duration) (arrived bool) {
	if m.Duration > 0 {
		g.spent += dt
		if g.spent >= m.Duration {
			g.jump(g.target)
			return true
		}
		g.value = g.from + (g.target-g.from)*spring.Ease(uint8(m.Ease), float64(g.spent)/float64(m.Duration))
		return false
	}
	g.value, g.speed, arrived = spring.Step(g.value, g.speed, g.target, spring.Params{
		Stiffness: m.Stiffness, Damping: m.Damping, Mass: m.Mass, Precision: m.Precision,
	}, dt)
	return arrived
}

// moves reports whether m animates gradually under the given motion preference.
func moves(m style.Motion, level style.MotionLevel) bool {
	return m != (style.Motion{}) && m.Duration >= 0 && level != style.MotionReduced
}
