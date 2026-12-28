package overlay

import (
	"cmp"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/style"
)

// Toast is component.Toast.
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

// ToastShape is what component.Toast looks like, with component.Icon as I.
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

// ToastOf returns a component.Toast as a [Toast].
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

// toastAs returns t as a component.Toast.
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

// RenderAs returns render, which draws a component.Toast, for a [Toast]. It is nil if render is.
func RenderAs[S ToastShape[I], I ~string](
	render func(toast S, dismiss func()) element.Node,
) func(toast Toast, dismiss func()) element.Node {
	if render == nil {
		return nil
	}
	return func(toast Toast, dismiss func()) element.Node { return render(toastAs[S](toast), dismiss) }
}

// says reports whether t has the same message as o.
func (t *Toast) says(o *Toast) bool {
	return t.Tone == o.Tone && t.Title == o.Title && t.Body == o.Body && t.Detail == o.Detail && t.Icon == o.Icon
}

// tone returns the tone that t is drawn in.
func (t *Toast) tone() style.Tone {
	if t.Tone <= style.Neutral {
		return style.Primary
	}
	return t.Tone
}

// glyph returns the icon of t. Each tone has one of its own, so that they can be told apart without colors.
func (t *Toast) glyph() string {
	return cmp.Or(t.Icon, map[style.Tone]widget.Icon{
		style.Success: widget.IconCheck, style.Warning: "▲", style.Danger: "!",
	}[t.Tone], "●").Glyph()
}

// lasts returns how long t is on the screen if nothing is said about it. What went wrong takes longer to read.
func (t *Toast) lasts() time.Duration {
	switch t.Tone {
	case style.Danger:
		return 8 * time.Second
	case style.Warning:
		return 6 * time.Second
	}
	return 4 * time.Second
}

// urgency returns how much t asks for attention.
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

// isIssue reports whether t tells of something that is not as it should be.
func (t *Toast) isIssue() bool { return t.Tone == style.Danger || t.Tone == style.Warning }
