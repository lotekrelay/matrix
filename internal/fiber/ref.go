package fiber

// Ref is a state.Ref.
type Ref[T any] interface {
	Attach(handle T) (detach func())
}

// Attacher returns the Attach of an [Elem] with ref, which may be nil. The function handle makes what ref gets out of
// the instance.
func Attacher[I, T any](ref Ref[T], handle func(instance I) T) func(instance any) (detach func()) {
	if ref == nil {
		return nil
	}
	return func(instance any) func() { return ref.Attach(handle(instance.(I))) }
}

// Holder keeps track of what a variable holds as a ref. The zero Holder is ready to use.
type Holder struct {
	turn int
}

// Hold puts handle into variable until detach is called, unless something else has been put there since.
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

// joinedRefs attaches to several refs. Two of them are the same ref if [Equal] says so.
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

// JoinRefs returns a ref for all of refs that are not nil. The type R is state.Ref[T].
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
