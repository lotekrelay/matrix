package runtime

import (
	"math"
	"reflect"
	"time"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Animatable is what app.Animatable is.
type Animatable interface {
	~int | ~float64 | style.Color | style.Point | style.Size | style.Rect
}

// UseSpring returns a value that moves to target whenever that changes.
func UseSpring[T Animatable](c *state.Ctx, target T, motion style.Motion) T {
	r, owner := Of(c), usable.Render(c).Fiber()
	theme := state.Use(c, Theme)
	gradual := moves(motion, theme.Motion)
	shown, show := state.UseState(c, target)
	s := state.UseMemo(c, func() *springs[T] {
		s := new(springs[T])
		s.jump(target)
		return s
	}, state.OnMount)

	state.UseLayoutEffect(c, func() state.Cleanup {
		s.dark = theme.Scheme != style.Light
		if !gradual || !s.head(target) {
			s.jump(target)
			show(target)
			return nil
		}
		var stop func()
		stop = r.frames.add(func(dt time.Duration) {
			r.fibers.Guard(owner, func() {
				value, arrived := s.step(motion, dt)
				show(value)
				if arrived {
					stop()
				}
			})
		})
		return stop
	}, state.On(target, motion, gradual))

	if !gradual {
		return target
	}
	return shown
}

// springs move a value by its components.
type springs[T Animatable] struct {
	target T
	parts  [4]glide
	count  int
	dark   bool // The scheme that colors are taken for.
}

// jump puts s at target, at rest.
func (s *springs[T]) jump(target T) {
	s.target = target
	parts, count, _ := s.split(target)
	s.count = count
	for i := range parts {
		s.parts[i].jump(parts[i])
	}
}

// head has s go to target from where it is. It reports false if there is no way between the two, or none to go.
func (s *springs[T]) head(target T) bool {
	parts, count, ok := s.split(target)
	if _, _, was := s.split(s.target); !ok || !was {
		return false
	}
	s.target, s.count = target, count
	away := false
	for i := range count {
		g := &s.parts[i]
		g.head(parts[i])
		away = away || g.value != g.target || g.speed != 0
	}
	return away
}

// step moves s on by dt. It returns where it is then, and whether that is the target.
func (s *springs[T]) step(m style.Motion, dt time.Duration) (value T, arrived bool) {
	arrived = true
	var at [4]float64
	for i := range s.count {
		g := &s.parts[i]
		if !g.step(m, dt) {
			arrived = false
		}
		at[i] = g.value
	}
	if arrived {
		return s.target, true
	}
	return join[T](at), false
}

// split returns the components of value. It reports false for a color that there is no way to or from, such as the
// terminal's own.
func (s *springs[T]) split(value T) (parts [4]float64, count int, ok bool) {
	switch v := any(value).(type) {
	case style.Color:
		c := pack.ForScheme(uint64(v), s.dark)
		if kind := pack.KindOf(c); c == 0 || kind == pack.ColorDefault || kind == pack.ColorTransparent {
			return parts, 4, false
		}
		// Hues go around in a circle, so a color moves on the plane that they are on.
		l, ch, h, a := style.Color(c).ToOKLCH()
		sin, cos := math.Sincos(h * math.Pi / 180)
		return [4]float64{l, ch * cos, ch * sin, a}, 4, true
	case style.Point:
		return [4]float64{float64(v.X), float64(v.Y)}, 2, true
	case style.Size:
		return [4]float64{float64(v.W), float64(v.H)}, 2, true
	case style.Rect:
		return [4]float64{float64(v.X), float64(v.Y), float64(v.W), float64(v.H)}, 4, true
	}
	if v := reflect.ValueOf(value); v.CanInt() {
		parts[0] = float64(v.Int())
	} else {
		parts[0] = v.Float()
	}
	return parts, 1, true
}

// join is the inverse of split.
func join[T Animatable](at [4]float64) (value T) {
	whole := func(i int) int { return int(math.Round(at[i])) }
	switch v := any(&value).(type) {
	case *style.Color:
		ch, h := math.Hypot(at[1], at[2]), math.Atan2(at[2], at[1])*180/math.Pi
		if h < 0 {
			h += 360
		}
		*v = style.OKLCH(min(max(at[0], 0), 1), ch, h).Alpha(min(max(at[3], 0), 1))
	case *style.Point:
		*v = style.Point{X: whole(0), Y: whole(1)}
	case *style.Size:
		*v = style.Size{W: max(whole(0), 0), H: max(whole(1), 0)}
	case *style.Rect:
		*v = style.Rect{
			Point: style.Point{X: whole(0), Y: whole(1)}, Size: style.Size{W: max(whole(2), 0), H: max(whole(3), 0)},
		}
	default:
		if to := reflect.ValueOf(&value).Elem(); to.CanInt() {
			to.SetInt(int64(whole(0)))
		} else {
			to.SetFloat(at[0])
		}
	}
	return value
}
