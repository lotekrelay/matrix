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
	// historyKept is the default maximum number of retired toasts kept in history.
	historyKept = 50

	// maxTimed caps concurrent auto-dismissing toasts to bound memory while timers are paused.
	maxTimed = 100
)

// Toaster manages toast state for a component.ToastProvider and backs
// component.ToastHandle. Its methods are safe for concurrent use and are
// no-ops on a nil receiver.
type Toaster struct {
	toasts *state.Store[*toasts]
	clock  app.Clock
	limits atomic.Pointer[limits]
	last   atomic.Uint64 // Monotonic push sequence counter.
}

// limits holds provider-configured toast defaults.
type limits struct {
	duration time.Duration // Default display duration when Toast.Duration is zero.
	history  int           // Maximum retired entries to keep in history.
}

// toasts is an immutable snapshot of all active and historical toasts.
type toasts struct {
	entries []entry // Ordered oldest to newest by push time.
	open    bool    // Whether the notification center is open.
	at      string  // Target toast ID to focus when opening the center.
	pointed bool    // Whether the pointer is hovering over the toast stack.
	watch   stopwatch
}

// entry represents an active or retired toast in the store.
type entry struct {
	Toast
	key     string        // Stable element key for the entry's lifetime.
	push    uint64        // Sequence number of the latest push.
	expires time.Duration // Expiration time on the toast stopwatch.
	stays   bool          // Persistent toast (negative duration); does not auto-dismiss.
}

// stopwatch tracks cumulative unpaused toast display time.
type stopwatch struct {
	ran   time.Duration // Elapsed duration accumulated before since.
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

// update runs change on a shallow copy of the snapshot and commits it if change returns true.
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

// Push implements component.ToastHandle.Push.
//
// A toast with an existing ID replaces that entry whether active or retired. A
// toast without an ID deduplicates against an active actionless toast with the
// same content, incrementing Count; changing content on a matching ID resets
// Count to 1.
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

// retire marks active entries matching gone as inactive, trims retired history
// to the newest limit entries, and reports whether s changed.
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

// Dismiss implements component.ToastHandle.Dismiss.
func (t *Toaster) Dismiss(id string) { t.retire(func(e *entry) bool { return e.ID == id }) }

// Clear implements component.ToastHandle.Clear.
func (t *Toaster) Clear() { t.retire(func(*entry) bool { return true }) }

// expire retires auto-dismissing toasts whose deadline has passed. It advances
// the check time to at least at in case the scheduled timer fires slightly early.
func (t *Toaster) expire(at time.Duration) {
	t.update(func(s *toasts) bool {
		now := max(at, s.watch.read(t.clock.Now()))
		if s.watch.held {
			return false
		}
		return s.retire(t.limits.Load().history, func(e *entry) bool { return !e.stays && e.expires <= now })
	})
}

// drop removes entries matching match from both active toasts and history.
func (t *Toaster) drop(match func(e entry) bool) {
	t.update(func(s *toasts) bool {
		before := len(s.entries)
		s.entries = slices.DeleteFunc(s.entries, match)
		return len(s.entries) != before
	})
}

// ClearHistory implements component.ToastHandle.ClearHistory.
func (t *Toaster) ClearHistory() { t.drop(func(e entry) bool { return !e.Active }) }

// point updates whether the pointer is hovering over the toast stack.
func (t *Toaster) point(on bool) {
	t.update(func(s *toasts) bool {
		changed := s.pointed != on
		s.pointed = on
		return changed
	})
}

// show opens or closes the notification center, optionally targeting toast id,
// and marks all entries as read when opening.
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

// next returns the earliest stopwatch expiration deadline among active
// auto-dismissing toasts.
func (s *toasts) next() (at time.Duration, ok bool) {
	for i := range s.entries {
		if e := &s.entries[i]; e.Active && !e.stays && (!ok || e.expires < at) {
			at, ok = e.expires, true
		}
	}
	return at, ok
}

// selected derives a reactive value from t's toast store, returning the zero
// value of R when t is nil.
func selected[R any](t *Toaster, pick func(s *toasts) R) state.Usable[R] {
	if t == nil {
		return usable.Func(func(*fiber.Render) (none R) { return none })
	}
	return state.Select(t.toasts, pick)
}

// HistoryAs returns the reactive toast history (newest first) backing
// component.ToastHandle.History, with S representing component.Toast.
func HistoryAs[S ToastShape[I], I ~string](t *Toaster) state.Usable[[]S] {
	return selected(t, func(s *toasts) []S {
		all := make([]S, 0, len(s.entries))
		for _, e := range slices.Backward(s.entries) {
			all = append(all, toastAs[S](e.Toast))
		}
		return all
	})
}

// Center implements component.ToastHandle.Center.
func (t *Toaster) Center() state.Usable[state.Binding[bool]] {
	open := selected(t, func(s *toasts) bool { return s.open })
	return usable.Func(func(r *fiber.Render) state.Binding[bool] {
		return state.Bind(usable.Read(r, open), func(next bool) { t.show(next, "") })
	})
}
