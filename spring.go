package matrix

import (
	"math"
	"time"
)

// SpringConfig configures damped harmonic spring physics for [UseSpring] and [Spring].
type SpringConfig struct {
	Stiffness float64
	Damping   float64
	Mass      float64
	Precision float64
}

// Built-in damped harmonic [SpringConfig] presets (replacing external harmonica dependencies).
var (
	// SpringSnappy is crisp and responsive, ideal for focus indicators, toggles, and active tabs.
	SpringSnappy = SpringConfig{Stiffness: 320, Damping: 28, Mass: 1, Precision: 0.005}
	// SpringSmooth is critically damped with zero overshoot, ideal for drawers, progress bars, and splits.
	SpringSmooth = SpringConfig{Stiffness: 180, Damping: 26, Mass: 1, Precision: 0.005}
	// SpringBouncy gives tactile physical overshoot for modals, cards, and notifications.
	SpringBouncy = SpringConfig{Stiffness: 240, Damping: 16, Mass: 1, Precision: 0.005}
	// SpringGentle is calm and ambient for background meters and transitions.
	SpringGentle = SpringConfig{Stiffness: 120, Damping: 20, Mass: 1, Precision: 0.005}
)

func (cfg SpringConfig) normalized() SpringConfig {
	if cfg.Stiffness <= 0 {
		cfg.Stiffness = SpringSmooth.Stiffness
	}
	if cfg.Damping <= 0 {
		cfg.Damping = SpringSmooth.Damping
	}
	if cfg.Mass <= 0 {
		cfg.Mass = 1
	}
	if cfg.Precision <= 0 {
		cfg.Precision = 0.005
	}
	return cfg
}

// Spring simulates a 1D damped harmonic oscillator using semi-implicit Euler sub-stepping.
type Spring struct {
	Value    float64
	Velocity float64
	Target   float64
	Config   SpringConfig
}

// NewSpring constructs a [Spring] at initial with optional config (defaulting to [SpringSmooth]).
func NewSpring(initial float64, cfg ...SpringConfig) Spring {
	c := SpringSmooth
	if len(cfg) > 0 {
		c = cfg[0]
	}
	return Spring{
		Value:  initial,
		Target: initial,
		Config: c.normalized(),
	}
}

// AtRest reports whether the spring has converged onto Target within Config.Precision.
func (s *Spring) AtRest() bool {
	eps := s.Config.normalized().Precision
	return math.Abs(s.Target-s.Value) <= eps && math.Abs(s.Velocity) <= eps
}

// Step integrates the spring forward by dt and returns the updated Value and whether it is at rest.
func (s *Spring) Step(dt time.Duration) (float64, bool) {
	cfg := s.Config.normalized()
	s.Config = cfg
	if s.AtRest() {
		s.Value = s.Target
		s.Velocity = 0
		return s.Value, true
	}
	if dt <= 0 {
		return s.Value, false
	}
	sec := min(dt.Seconds(), 0.1)
	const maxStep = 1.0 / 240.0
	steps := max(1, int(math.Ceil(sec/maxStep)))
	h := sec / float64(steps)
	invMass := 1.0 / cfg.Mass
	for range steps {
		disp := s.Value - s.Target
		acc := (-cfg.Stiffness*disp - cfg.Damping*s.Velocity) * invMass
		s.Velocity += acc * h
		s.Value += s.Velocity * h
	}
	if s.AtRest() {
		s.Value = s.Target
		s.Velocity = 0
		return s.Value, true
	}
	return s.Value, false
}

// UseSpring animates a float64 smoothly toward target through real React VDOM state updates,
// automatically parking the frame clock at 0% CPU once settled.
func UseSpring(c *Ctx, target float64, cfg ...SpringConfig) float64 {
	sc := SpringSmooth
	if len(cfg) > 0 {
		sc = cfg[0].normalized()
	}
	val, setVal := UseState(c, target)
	spRef := UseRef(c, Spring{Value: target, Target: target, Config: sc})
	spRef.Current.Config = sc

	settled, setSettled := UseState(c, true)
	if !UseTheme(c).Animations {
		spRef.Current = NewSpring(target, sc)
		if !settled {
			setSettled(true)
		}
		settled = true
		val = target
	} else if math.Abs(spRef.Current.Target-target) > sc.Precision {
		spRef.Current.Target = target
		if settled {
			setSettled(false)
			val = spRef.Current.Value
			settled = false
		}
	}

	UseFrame(c, !settled, func(dt time.Duration) {
		next, rest := spRef.Current.Step(dt)
		setVal(next)
		if rest {
			setSettled(true)
		}
	})

	if settled {
		return target
	}
	return val
}
