package fiber

import (
	"context"
	"errors"
	"sync"
)

// errDropped is the error of a run that never started, as one before it has failed.
var errDropped = errors.New("state: an action before this one has failed")

// actionQueue runs actions one after the other, each on the value that the one before has returned.
type actionQueue struct {
	owner   *Fiber // Component that errors belong to.
	pending *Queue // Counts the runs.
	result  *Queue // State that what the actions return is put in.

	mu      sync.Mutex
	latest  any
	waiting []*actionRun
	running bool
}

// action is what an [actionQueue] runs.
type action func(ctx context.Context, prev any) (next any, err error)

// actionRun is one run of an [action].
type actionRun struct {
	ctx        context.Context
	action     action
	transition *Transition
	watched    bool // Its error goes to whoever waits for it.
	err        error
	done       chan struct{}
}

// dispatch queues a run of do. It is part of the transition that this goroutine is in, or else one of its own.
func (a *actionQueue) dispatch(do action) {
	s := currentScope()
	run := &actionRun{ctx: a.owner.root.ctx}
	for o := s; o != nil; o = o.outer {
		if o.run != nil {
			run, o.run = o.run, nil
			break
		}
	}
	run.action = do
	run.transition = s.joinTransition(a.owner.root)
	a.pending.count(s, run.transition)

	a.mu.Lock()
	defer a.mu.Unlock()
	a.waiting = append(a.waiting, run)
	if !a.running {
		a.running = true
		go a.work()
	}
}

// Watch has dispatch make a run, and waits until that has ended or ctx has. It returns the error of the run, or nil if
// dispatch has made none.
func Watch(ctx context.Context, dispatch func()) error {
	run := &actionRun{ctx: ctx, watched: true, done: make(chan struct{})}
	s := scope{kind: scopeRun, run: run}
	func() {
		defer s.push().pop()
		dispatch()
	}()
	if s.run != nil {
		return nil
	}
	select {
	case <-run.done:
		return run.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *actionQueue) work() {
	for {
		a.mu.Lock()
		if len(a.waiting) == 0 {
			a.running = false
			a.waiting = nil
			a.mu.Unlock()
			return
		}
		run := a.waiting[0]
		a.waiting = a.waiting[1:]
		a.mu.Unlock()

		f := run.transition.act(a.owner, func() error {
			if err := run.ctx.Err(); err != nil {
				return err
			}
			next, err := run.action(run.ctx, a.latest)
			if err == nil {
				a.latest = next
				a.result.Dispatch(next)
			}
			return err
		})
		if f == nil {
			run.end(nil)
			continue
		}
		a.mu.Lock()
		dropped := a.waiting
		a.waiting = nil
		a.mu.Unlock()
		if !run.watched {
			a.owner.root.report(a.owner, f)
		}
		run.end(f.err)
		for _, later := range dropped {
			later.end(errDropped)
		}
	}
}

func (run *actionRun) end(err error) {
	run.err = err
	run.transition.release()
	if run.done != nil {
		close(run.done)
	}
}
