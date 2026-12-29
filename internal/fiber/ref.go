package fiber

// Ref receives a host or imperative handle when mounted and returns an optional
// detach cleanup function. It mirrors state.Ref.
type Ref[T any] interface {
	Attach(handle T) (detach func())
}

// Attacher builds an [Elem] attach callback for ref, returning nil if ref is nil.
// The handle function converts a host instance of type I into the handle passed to ref.
func Attacher[I, T any](ref Ref[T], handle func(instance I) T) func(instance any) (detach func()) {
	if ref == nil {
		return nil
	}
	return func(instance any) func() { return ref.Attach(handle(instance.(I))) }
}

// Holder tracks generations of ref attachments to a variable so stale detach
// callbacks do not clear a newer value. The zero value is ready to use.
type Holder struct {
	turn int
}

// Hold assigns handle to *variable and returns a detach function that resets
// *variable to its zero value if no later Hold call has overwritten it.
func Hold[T any](h *Holder, variable *T, handle T) (detach func()) {
	h.turn++
	turn := h.turn
	*variable = handle
	return func() {
		if h.turn == turn {
			var zero T
			*variable = zero
		}
	}
}

// joinedRefs fans out Attach and detach across multiple refs. Equality is
// compared via [Equal].
type joinedRefs[T any, R Ref[T]] []R

func (j joinedRefs[T, R]) Attach(handle T) (detach func()) {
	cleanups := make([]func(), 0, len(j))
	for _, ref := range j {
		if detach := ref.Attach(handle); detach != nil {
			cleanups = append(cleanups, detach)
		}
	}
	return func() {
		for _, detach := range cleanups {
			detach()
		}
	}
}

// JoinRefs combines all non-nil entries in refs into a single ref of type R
// (state.Ref[T]), returning the zero R if none are non-nil.
func JoinRefs[T any, R Ref[T]](refs []R) R {
	joined := make(joinedRefs[T, R], 0, len(refs))
	for _, ref := range refs {
		if any(ref) != nil {
			joined = append(joined, ref)
		}
	}
	switch len(joined) {
	case 0:
		var none R
		return none
	case 1:
		return joined[0]
	}
	return any(joined).(R)
}
