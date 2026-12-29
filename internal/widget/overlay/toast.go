package overlay

import (
	"cmp"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/style"
)

// Toast mirrors component.Toast for internal use within overlay.
type Toast struct {
	app.Notification
	Detail   string
	Icon     widget.Icon
	Action   element.Node
	Duration time.Duration
	Count    int
	Time     time.Time
	Active   bool
	Unread   bool
}

// ToastShape constrains types structurally identical to component.Toast,
// parameterized by icon type I.
type ToastShape[I ~string] interface {
	~struct {
		app.Notification
		Detail   string
		Icon     I
		Action   element.Node
		Duration time.Duration
		Count    int
		Time     time.Time
		Active   bool
		Unread   bool
	}
}

// ToastOf converts a component.Toast value into a [Toast].
func ToastOf[S ToastShape[I], I ~string](toast S) Toast {
	t := struct {
		app.Notification
		Detail   string
		Icon     I
		Action   element.Node
		Duration time.Duration
		Count    int
		Time     time.Time
		Active   bool
		Unread   bool
	}(toast)
	return Toast{
		t.Notification, t.Detail, widget.Icon(t.Icon), t.Action, t.Duration, t.Count, t.Time, t.Active, t.Unread,
	}
}

// toastAs converts a [Toast] back into a component.Toast value of type S.
func toastAs[S ToastShape[I], I ~string](t Toast) S {
	return S(struct {
		app.Notification
		Detail   string
		Icon     I
		Action   element.Node
		Duration time.Duration
		Count    int
		Time     time.Time
		Active   bool
		Unread   bool
	}{t.Notification, t.Detail, I(t.Icon), t.Action, t.Duration, t.Count, t.Time, t.Active, t.Unread})
}

// RenderAs adapts a component.Toast render callback to accept [Toast]. It
// returns nil if render is nil.
func RenderAs[S ToastShape[I], I ~string](
	render func(toast S, dismiss func()) element.Node,
) func(toast Toast, dismiss func()) element.Node {
	if render == nil {
		return nil
	}
	return func(toast Toast, dismiss func()) element.Node { return render(toastAs[S](toast), dismiss) }
}

// says reports whether t and o carry identical visible message content.
func (t *Toast) says(o *Toast) bool {
	return t.Tone == o.Tone && t.Title == o.Title && t.Body == o.Body && t.Detail == o.Detail && t.Icon == o.Icon
}

// tone returns the effective display tone for t, defaulting neutral or unset to Primary.
func (t *Toast) tone() style.Tone {
	if t.Tone <= style.Neutral {
		return style.Primary
	}
	return t.Tone
}

// glyph returns t's icon glyph, falling back to a distinct per-tone default so
// tones remain distinguishable without color.
func (t *Toast) glyph() string {
	return cmp.Or(t.Icon, map[style.Tone]widget.Icon{
		style.Success: widget.IconCheck, style.Warning: "▲", style.Danger: "!",
	}[t.Tone], "●").Glyph()
}

// lasts returns the default display duration for t based on its tone; warnings
// and errors stay longer.
func (t *Toast) lasts() time.Duration {
	switch t.Tone {
	case style.Danger:
		return 8 * time.Second
	case style.Warning:
		return 6 * time.Second
	}
	return 4 * time.Second
}

// urgency returns a numeric priority for t's tone (higher is more urgent).
func (t *Toast) urgency() int {
	switch t.Tone {
	case style.Danger:
		return 3
	case style.Warning:
		return 2
	case style.Success:
		return 1
	}
	return 0
}

// isIssue reports whether t represents a warning or error.
func (t *Toast) isIssue() bool { return t.Tone == style.Danger || t.Tone == style.Warning }
