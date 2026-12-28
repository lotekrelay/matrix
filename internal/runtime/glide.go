package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/internal/spring"
	"github.com/lotekrelay/matrix/style"
)

// glide is a value on its way to another one. The zero glide is at rest at 0.
type glide struct {
	value  float64
	speed  float64 // Per second, on a spring.
	target float64

	from  float64 // Where a timed move has started,
	spent time.Duration
}

// jump puts g at target, at rest.
func (g *glide) jump(target float64) { *g = glide{value: target, target: target} }

// head has g go to target from where it is.
func (g *glide) head(target float64) {
	g.target, g.from, g.spent = target, g.value, 0
}

// step moves g on by dt as m has it, and reports whether it has arrived.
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

// moves reports whether a value goes gradually with m.
func moves(m style.Motion, level style.MotionLevel) bool {
	return m != (style.Motion{}) && m.Duration >= 0 && level != style.MotionReduced
}
