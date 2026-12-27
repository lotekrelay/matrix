package matrix

import (
	"math"
	"time"
)

// SpringConfig configures damped harmonic spring physics for [UseSpring] and [Spring].
type SpringConfig struct {
	Stiffness float64 // Spring stiffness constant; defaults to [SpringSmooth] when <= 0.
	Damping   float64 // Damping coefficient; defaults to [SpringSmooth] when <= 0.
	Mass      float64 // Mass of the animated value; defaults to 1 when <= 0.
	Precision float64 // Rest threshold for distance and velocity; defaults to 0.005 when <= 0.
}

// Built-in damped harmonic [SpringConfig] presets.
var (
	// SpringSnappy is crisp and responsive, suited for focus indicators, toggles, and active tabs.
	SpringSnappy = SpringConfig{Stiffness: 320, Damping: 28, Mass: 1, Precision: 0.005}
	// SpringSmooth is critically damped with zero overshoot, suited for drawers, progress bars, and splits.
	SpringSmooth = SpringConfig{Stiffness: 180, Damping: 26, Mass: 1, Precision: 0.005}
	// SpringBouncy adds physical overshoot for modals, cards, and notifications.
	SpringBouncy = SpringConfig{Stiffness: 240, Damping: 16, Mass: 1, Precision: 0.005}
	// SpringGentle moves slowly for background meters and ambient transitions.
	SpringGentle = SpringConfig{Stiffness: 120, Damping: 20, Mass: 1, Precision: 0.005}
)

// Spring simulates a 1D damped harmonic oscillator using semi-implicit Euler sub-stepping.
type Spring struct {
	Value    float64      // Current position.
	Velocity float64      // Current velocity in units per second.
	Target   float64      // Target position.
	Config   SpringConfig // Physics parameters.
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

// AtRest reports whether s has converged onto Target within Config.Precision.
func (s *Spring) AtRest() bool {
	return s.atRest(s.Config.normalized().Precision)
}

// Step integrates s forward by dt and returns the updated Value and whether it is at rest.
func (s *Spring) Step(dt time.Duration) (float64, bool) {
	cfg := s.Config.normalized()
	s.Config = cfg
	if s.atRest(cfg.Precision) {
		s.Value = s.Target
		s.Velocity = 0
		return s.Value, true
	}
	if dt <= 0 {
		return s.Value, false
	}
	sec := min(dt.Seconds(), 0.1)
	invMass := 1.0 / cfg.Mass
	// The integrator is stable only while a step is short against both the damping and the
	// stiffness per unit of mass, so a heavily damped or very light spring takes more of them.
	maxStep := min(1.0/240.0, cfg.Mass/cfg.Damping, math.Sqrt(cfg.Mass/cfg.Stiffness))
	if n := math.Ceil(sec / maxStep); n > 1<<12 {
		// Too stiff to follow step by step. One implicit step over the frame is stable for any
		// parameters, and still lets a heavily overdamped spring creep.
		s.Velocity = (cfg.Mass*s.Velocity - cfg.Stiffness*(s.Value-s.Target)*sec) /
			(cfg.Mass + cfg.Damping*sec + cfg.Stiffness*sec*sec)
		s.Value += s.Velocity * sec
	} else {
		h := sec / n
		for range int(n) {
			disp := s.Value - s.Target
			acc := (-cfg.Stiffness*disp - cfg.Damping*s.Velocity) * invMass
			s.Velocity += acc * h
			s.Value += s.Velocity * h
		}
	}
	if s.atRest(cfg.Precision) {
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
	animations := UseTheme(c).Animations
	val, setVal := UseState(c, target)
	active, setActive := UseState(c, false)
	spRef := UseRef(c, Spring{Value: target, Target: target, Config: sc})

	UseLayoutEffect(c, func() Cleanup {
		sp := &spRef.Current
		sp.Config = sc
		if !animations {
			*sp = NewSpring(target, sc)
			setVal(target)
			setActive(false)
			return nil
		}
		if math.Abs(sp.Target-target) > sc.Precision {
			sp.Target = target
			setActive(true)
		}
		return nil
	}, target, animations, sc)

	UseFrame(c, animations && active, func(dt time.Duration) {
		next, rest := spRef.Current.Step(dt)
		setVal(next)
		if rest {
			setActive(false)
		}
	})

	if !animations {
		return target
	}
	if !active && spRef.Current.AtRest() && math.Abs(spRef.Current.Value-target) <= sc.Precision {
		return target
	}
	return val
}

func (c SpringConfig) normalized() SpringConfig {
	if c.Stiffness <= 0 {
		c.Stiffness = SpringSmooth.Stiffness
	}
	if c.Damping <= 0 {
		c.Damping = SpringSmooth.Damping
	}
	if c.Mass <= 0 {
		c.Mass = 1
	}
	if c.Precision <= 0 {
		c.Precision = 0.005
	}
	return c
}

func (s *Spring) atRest(eps float64) bool {
	return math.Abs(s.Target-s.Value) <= eps && math.Abs(s.Velocity) <= eps
}
