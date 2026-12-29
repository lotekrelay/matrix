package fiber

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Result holds a snapshot of a [Resource]'s current value, error, and loading
// state. It mirrors state.Result.
type Result[T any] struct {
	Value   T
	Err     error
	Pending bool
}

// errExited is reported when a resource loader terminates via runtime.Goexit without returning.
var errExited = errors.New("state: the loader of a resource did not return")

// Resource manages an asynchronous value or stream and backs state.Resource.
type Resource[T any] struct {
	parent context.Context
	run    func(ctx context.Context, emit func(value T)) (last *T, err error)

	mu      sync.Mutex
	shell   any
	started bool
	attempt int // Generation counter; deliveries from older attempts are ignored.
	cancel  context.CancelFunc
	result  Result[T]
	has     bool          // True once at least one value has been produced.
	version uint64        // Incremented on every result change (including Pending transitions).
	news    uint64        // Incremented on value or error changes relevant to suspending readers.
	settled chan struct{} // Closed when result.Pending becomes false.
	waiting map[any]func()
	changes listeners
}

func newResource[T any](
	parent context.Context, run func(ctx context.Context, emit func(value T)) (last *T, err error),
) *Resource[T] {
	if parent == nil {
		parent = context.Background()
	}
	return &Resource[T]{
		parent: parent, run: run, result: Result[T]{Pending: true}, settled: make(chan struct{}),
	}
}

func fromLoad[T any](
	load func(ctx context.Context) (T, error),
) func(ctx context.Context, emit func(value T)) (last *T, err error) {
	return func(ctx context.Context, _ func(T)) (*T, error) {
		value, err := load(ctx)
		if err != nil {
			return nil, err
		}
		return &value, nil
	}
}

func fromStream[T any](
	stream func(ctx context.Context, emit func(value T)) error,
) func(ctx context.Context, emit func(value T)) (last *T, err error) {
	return func(ctx context.Context, emit func(T)) (*T, error) { return nil, stream(ctx, emit) }
}

// NewResource creates and immediately starts a [Resource] backed by load.
func NewResource[T any](ctx context.Context, load func(ctx context.Context) (T, error)) *Resource[T] {
	r := newResource(ctx, fromLoad(load))
	r.begin()
	return r
}

// NewStream creates and immediately starts a streaming [Resource] backed by run.
func NewStream[T any](ctx context.Context, run func(ctx context.Context, emit func(value T)) error) *Resource[T] {
	r := newResource(ctx, fromStream(run))
	r.begin()
	return r
}

// Shell returns the outer state.Resource wrapper (type S) for r, creating and
// caching it via wrap on first access.
func Shell[S, T any](r *Resource[T], wrap func(r *Resource[T]) *S) *S {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.shell == nil {
		r.shell = wrap(r)
	}
	return r.shell.(*S)
}

// begin starts the initial load attempt if it has not already started.
func (r *Resource[T]) begin() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.started {
		r.start()
	}
}

// start cancels any active attempt and launches a new loader goroutine. Caller must hold r.mu.
func (r *Resource[T]) start() {
	if r.cancel != nil {
		r.cancel()
	}
	ctx, cancel := context.WithCancel(r.parent)
	r.started, r.cancel = true, cancel
	r.attempt++
	attempt := r.attempt
	go func() {
		defer cancel()
		last, err := r.try(ctx, attempt)
		r.deliver(attempt, last, err, true)
	}()
}

// try executes r.run, converting panics and runtime.Goexit into errors.
func (r *Resource[T]) try(ctx context.Context, attempt int) (last *T, err error) {
	returned := false
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("state: the loader of a resource panicked: %w", recovered(v).err)
		} else if !returned {
			r.deliver(attempt, nil, errExited, true)
		}
	}()
	last, err = r.run(ctx, func(value T) { r.deliver(attempt, &value, nil, false) })
	returned = true
	return last, err
}

// deliver applies a value or terminal outcome from an attempt and notifies waiters and listeners.
func (r *Resource[T]) deliver(attempt int, value *T, err error, final bool) {
	r.mu.Lock()
	if attempt != r.attempt || !r.result.Pending {
		r.mu.Unlock()
		return
	}
	if value != nil {
		r.result.Value = *value
	}
	r.has = r.has || value != nil || final && err == nil
	r.result.Err = err
	r.version++
	if value != nil || err != nil || !final {
		r.news++
	}
	if final {
		r.result.Pending = false
		close(r.settled)
	}
	waiting := r.waiting
	r.waiting = nil
	r.mu.Unlock()
	for _, wake := range waiting {
		wake()
	}
	r.changes.tell()
}

// Reload cancels any in-flight attempt and starts a fresh load.
func (r *Resource[T]) Reload() {
	r.mu.Lock()
	if !r.result.Pending {
		r.settled = make(chan struct{})
		if r.result.Err != nil {
			r.news++
		}
		r.result.Pending, r.result.Err = true, nil
		r.version++
	}
	r.start()
	r.mu.Unlock()
	r.changes.tell()
}

// close cancels any active attempt and settles pending waiters with context.Canceled.
func (r *Resource[T]) close() {
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	r.attempt++
	r.version++
	r.news++
	r.started = true
	if r.result.Pending {
		r.result.Pending, r.result.Err = false, context.Canceled
		close(r.settled)
	}
	waiting := r.waiting
	r.waiting = nil
	r.mu.Unlock()
	for _, wake := range waiting {
		wake()
	}
}

// used reports whether any component is subscribed to or waiting on r.
func (r *Resource[T]) used() bool {
	r.mu.Lock()
	waits := len(r.waiting) > 0
	r.mu.Unlock()
	return waits || !r.changes.empty()
}

// Peek returns the current [Result] snapshot without starting the loader or subscribing.
func (r *Resource[T]) Peek() Result[T] {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.result
}

// Wait blocks until r finishes loading or ctx is canceled, starting the loader if needed.
func (r *Resource[T]) Wait(ctx context.Context) (T, error) {
	r.begin()
	for {
		r.mu.Lock()
		result, settled := r.result, r.settled
		r.mu.Unlock()
		if !result.Pending {
			return result.Value, result.Err
		}
		select {
		case <-settled:
		case <-ctx.Done():
			return result.Value, ctx.Err()
		}
	}
}

// OnReady implements [Waiter].
func (r *Resource[T]) OnReady(key any, wake func()) {
	r.mu.Lock()
	if r.has || !r.result.Pending {
		r.mu.Unlock()
		wake()
		return
	}
	if r.waiting == nil {
		r.waiting = make(map[any]func())
	}
	r.waiting[key] = wake
	r.mu.Unlock()
}

// Read implements [Source], returning the loaded value, throwing on error, or suspending while pending.
func (r *Resource[T]) Read(c *Render) T {
	if c.Peek() {
		return r.Peek().Value
	}
	r.begin()
	r.mu.Lock()
	result, has, news := r.result, r.has, r.news
	r.mu.Unlock()
	c.Subscribe(Subscription{Key: r, Start: r.changes.add, Changed: func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.news != news
	}})
	if result.Err != nil {
		c.Throw(result.Err, r.Reload)
	}
	if !has {
		c.Suspend(r)
	}
	return result.Value
}

// Result returns a non-suspending [Source] that reads the full [Result] state of r.
func (r *Resource[T]) Result() Source[Result[T]] {
	return SourceFunc[Result[T]](func(c *Render) Result[T] {
		if !c.Peek() {
			r.begin()
		}
		r.mu.Lock()
		result, version := r.result, r.version
		r.mu.Unlock()
		c.Subscribe(Subscription{Key: r, Start: r.changes.add, Changed: func() bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			return r.version != version
		}})
		return result
	})
}

// kept stores a component's committed resource alongside a pending replacement
// so speculative or suspended renders reuse the same in-flight load across retries.
type kept[T any] struct {
	current *Resource[T]
	deps    Deps
	next    *Resource[T]
	nextFor Deps
}

func (k *kept[T]) get(deps Deps, create func() *Resource[T]) *Resource[T] {
	if k.current != nil && k.deps.Same(deps) {
		return k.current
	}
	if k.next == nil || !k.nextFor.Same(deps) {
		if k.next != nil {
			k.next.close()
		}
		k.next, k.nextFor = create(), deps
	}
	return k.next
}

// keep commits r as the active resource, closing the previous resource if replaced.
func (k *kept[T]) keep(r *Resource[T]) {
	if k.next == r {
		if k.current != nil {
			k.current.close()
		}
		k.current, k.deps = k.next, k.nextFor
		k.next, k.nextFor = nil, Deps{}
	}
	r.begin()
}

func useResource[T any](
	c *Render, run func(ctx context.Context, emit func(value T)) (last *T, err error), deps Deps,
) *Resource[T] {
	k := UseOnce(c, func() *kept[T] { return new(kept[T]) })
	r := k.get(deps, func() *Resource[T] { return newResource(c.root.ctx, run) })
	f := c.fiber
	// Use an insertion effect so the resource stays alive while hidden by an Activity.
	c.Effect(EffectInsertion, func() func() {
		k.keep(r)
		return func() {
			if f.unmounted {
				r.close()
			}
		}
	}, Deps{Kept: true, Values: []any{r}})
	return r
}

// UseResource creates or reuses a component-scoped [Resource] keyed by deps.
func UseResource[T any](c *Render, load func(ctx context.Context) (T, error), deps Deps) *Resource[T] {
	return useResource(c, fromLoad(load), deps)
}

// UseStream creates or reuses a component-scoped streaming [Resource] keyed by deps.
func UseStream[T any](
	c *Render, run func(ctx context.Context, emit func(value T)) error, deps Deps,
) *Resource[T] {
	return useResource(c, fromStream(run), deps)
}

// Cache caches keyed [Resource] instances and backs state.Cache.
type Cache[K comparable, T any] struct {
	load func(ctx context.Context, key K) (T, error)

	mu      sync.Mutex
	entries map[K]*Resource[T]
}

// NewCache returns a [Cache] that loads missing entries with load.
func NewCache[K comparable, T any](load func(ctx context.Context, key K) (T, error)) *Cache[K, T] {
	return &Cache[K, T]{load: load, entries: make(map[K]*Resource[T])}
}

// Get returns the cached [Resource] for key, creating and starting it if absent.
func (h *Cache[K, T]) Get(key K) *Resource[T] {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.entries[key]
	if r == nil {
		r = NewResource(context.Background(), func(ctx context.Context) (T, error) { return h.load(ctx, key) })
		h.entries[key] = r
	}
	return r
}

// Invalidate reloads active entries for keys and evicts unused ones.
func (h *Cache[K, T]) Invalidate(keys ...K) {
	for _, key := range keys {
		if r := h.drop(key); r != nil {
			r.Reload()
		}
	}
}

// drop evicts and closes key's entry if unused, or returns it for reload if in use.
func (h *Cache[K, T]) drop(key K) *Resource[T] {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.entries[key]
	if r == nil || r.used() {
		return r
	}
	delete(h.entries, key)
	r.close()
	return nil
}

// Clear invalidates every entry currently in the cache.
func (h *Cache[K, T]) Clear() {
	h.mu.Lock()
	keys := make([]K, 0, len(h.entries))
	for key := range h.entries {
		keys = append(keys, key)
	}
	h.mu.Unlock()
	h.Invalidate(keys...)
}
