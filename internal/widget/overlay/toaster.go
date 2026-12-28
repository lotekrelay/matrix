package overlay

import (
	"cmp"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
)

const (
	// historyKept is how many toasts are remembered if nothing is said about it.
	historyKept = 50

	// maxTimed is how many toasts that go by themselves are on the screen at once. Nothing else limits them while their
	// time stands still.
	maxTimed = 100
)

// Toaster is the toasts of a component.ToastProvider, and what is behind a component.ToastHandle. All methods can be
// called from any goroutine, and on a nil Toaster, which has no toasts.
type Toaster struct {
	toasts *state.Store[*toasts]
	clock  app.Clock
	limits atomic.Pointer[limits]
	last   atomic.Uint64 // Number of the last push.
}

// limits is what the props of the provider say.
type limits struct {
	duration time.Duration // Time to show toasts for that have none.
	history  int           // How many to keep once they are off the screen.
}

// toasts is all toasts at one time. It never changes: an update puts another one in its place.
type toasts struct {
	entries []entry // From the one that was pushed first to the last one.
	open    bool    // The list of all is open,
	at      string  // for the toast with this ID, if there is one.
	pointed bool    // The mouse is on the toasts.
	watch   stopwatch
}

// entry is a toast on the screen or in the history.
type entry struct {
	Toast
	key     string        // Stays the same for as long as the entry is there.
	push    uint64        // Number of the last push.
	expires time.Duration // When it goes, on the stopwatch.
	stays   bool          // It does not go by itself.
}

// stopwatch measures the time that the toasts have been on view. It stands still while someone reads them.
type stopwatch struct {
	ran   time.Duration // What it read at the time since.
	since time.Time
	held  bool
}

func (w stopwatch) read(now time.Time) time.Duration {
	if w.held {
		return w.ran
	}
	return w.ran + max(now.Sub(w.since), 0)
}

func newToaster(clock app.Clock, l limits) *Toaster {
	t := &Toaster{clock: clock}
	t.toasts = state.NewStore(&toasts{watch: stopwatch{since: clock.Now()}})
	t.limits.Store(&l)
	return t
}

// update has change work on a copy of the toasts, which takes their place if it returns true.
func (t *Toaster) update(change func(s *toasts) bool) {
	if t == nil {
		return
	}
	t.toasts.Update(func(prev *toasts) *toasts {
		next := *prev
		next.entries = slices.Clone(prev.entries)
		if !change(&next) {
			return prev
		}
		if held := next.open || next.pointed; held != next.watch.held {
			now := t.clock.Now()
			next.watch = stopwatch{ran: next.watch.read(now), since: now, held: held}
		}
		return &next
	})
}

// Push is component.ToastHandle.Push.
//
// A toast with the ID of another one takes its place, whether that is still on the screen or not. One without an
// ID that says the same as one on the screen counts as that. The Count starts over where a toast says something else.
func (t *Toaster) Push(toast Toast) (id string) {
	if t == nil {
		return ""
	}
	number, l := t.last.Add(1), t.limits.Load()
	toast.Time, toast.Active, toast.Count = t.clock.Now(), true, 1
	lasts := cmp.Or(toast.Duration, l.duration, toast.lasts())
	t.update(func(s *toasts) bool {
		e := entry{Toast: toast, push: number, stays: lasts < 0, expires: s.watch.read(toast.Time) + lasts}
		e.Unread = !s.open
		at := slices.IndexFunc(s.entries, func(o entry) bool {
			if toast.ID != "" {
				return o.ID == toast.ID
			}
			return o.Active && o.Action == nil && toast.Action == nil && o.says(&toast)
		})
		if at >= 0 {
			old := s.entries[at]
			e.key, e.ID = old.key, old.ID
			if old.says(&toast) {
				e.Count += old.Count
			}
			if toast.ID == "" && (old.stays || !e.stays && old.expires > e.expires) {
				e.stays, e.expires, e.Duration = old.stays, old.expires, old.Duration
			}
			s.entries = slices.Delete(s.entries, at, at+1)
		} else {
			e.key = "toast-" + strconv.FormatUint(number, 10)
			e.ID = cmp.Or(e.ID, e.key)
		}
		id = e.ID
		s.entries = append(s.entries, e)
		timed := 0
		for i := range s.entries {
			if o := &s.entries[i]; o.Active && !o.stays {
				timed++
			}
		}
		s.retire(l.history, func(o *entry) bool {
			if o.stays || timed <= maxTimed {
				return false
			}
			timed--
			return true
		})
		return true
	})
	return id
}

// retire takes the toasts that gone picks off the screen, and reports whether there are any. Of those that are off the
// screen it keeps the newest, as many as limit says.
func (s *toasts) retire(limit int, gone func(e *entry) bool) (changed bool) {
	extra := -max(limit, 0)
	for i := range s.entries {
		e := &s.entries[i]
		if e.Active && gone(e) {
			e.Active, changed = false, true
		}
		if !e.Active {
			extra++
		}
	}
	if extra <= 0 {
		return changed
	}
	s.entries = slices.DeleteFunc(s.entries, func(e entry) bool {
		if e.Active || extra <= 0 {
			return false
		}
		extra--
		return true
	})
	return true
}

func (t *Toaster) retire(gone func(e *entry) bool) {
	t.update(func(s *toasts) bool { return s.retire(t.limits.Load().history, gone) })
}

// Dismiss is component.ToastHandle.Dismiss.
func (t *Toaster) Dismiss(id string) { t.retire(func(e *entry) bool { return e.ID == id }) }

// Clear is component.ToastHandle.Clear.
func (t *Toaster) Clear() { t.retire(func(*entry) bool { return true }) }

// expire takes the toasts off the screen whose time is up. That is at least at the given time of the stopwatch, since a
// timer may be a little early.
func (t *Toaster) expire(at time.Duration) {
	t.update(func(s *toasts) bool {
		now := max(at, s.watch.read(t.clock.Now()))
		if s.watch.held {
			return false
		}
		return s.retire(t.limits.Load().history, func(e *entry) bool { return !e.stays && e.expires <= now })
	})
}

// drop forgets the toasts that match says.
func (t *Toaster) drop(match func(e entry) bool) {
	t.update(func(s *toasts) bool {
		before := len(s.entries)
		s.entries = slices.DeleteFunc(s.entries, match)
		return len(s.entries) != before
	})
}

// ClearHistory is component.ToastHandle.ClearHistory.
func (t *Toaster) ClearHistory() { t.drop(func(e entry) bool { return !e.Active }) }

// point tells whether the mouse is on the toasts.
func (t *Toaster) point(on bool) {
	t.update(func(s *toasts) bool {
		changed := s.pointed != on
		s.pointed = on
		return changed
	})
}

// show opens the list of all toasts at the one with an ID, which may be empty, or closes it. With that, all count as
// read.
func (t *Toaster) show(open bool, id string) {
	t.update(func(s *toasts) bool {
		if s.open == open {
			return false
		}
		s.open, s.at = open, id
		for i := range s.entries {
			s.entries[i].Unread = s.entries[i].Unread && !open
		}
		return true
	})
}

// next returns when the next toast goes by itself, on the stopwatch, and whether there is any.
func (s *toasts) next() (at time.Duration, ok bool) {
	for i := range s.entries {
		if e := &s.entries[i]; e.Active && !e.stays && (!ok || e.expires < at) {
			at, ok = e.expires, true
		}
	}
	return at, ok
}

// selected returns what pick makes of the toasts of t, or the zero value if t is nil.
func selected[R any](t *Toaster, pick func(s *toasts) R) state.Usable[R] {
	if t == nil {
		return usable.Func(func(*fiber.Render) (none R) { return none })
	}
	return state.Select(t.toasts, pick)
}

// HistoryAs returns the source for component.ToastHandle.History, whose type S is component.Toast.
func HistoryAs[S ToastShape[I], I ~string](t *Toaster) state.Usable[[]S] {
	return selected(t, func(s *toasts) []S {
		all := make([]S, 0, len(s.entries))
		for _, e := range slices.Backward(s.entries) {
			all = append(all, toastAs[S](e.Toast))
		}
		return all
	})
}

// Center is component.ToastHandle.Center.
func (t *Toaster) Center() state.Usable[state.Binding[bool]] {
	open := selected(t, func(s *toasts) bool { return s.open })
	return usable.Func(func(r *fiber.Render) state.Binding[bool] {
		return state.Bind(usable.Read(r, open), func(next bool) { t.show(next, "") })
	})
}
