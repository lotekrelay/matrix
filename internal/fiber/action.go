package fiber

import (
	"context"
	"errors"
	"sync"
)

// errDropped is returned to queued action runs canceled because an earlier run failed.
var errDropped = errors.New("state: an action before this one has failed")

// actionQueue executes actions serially, passing each action's return value to the next.
type actionQueue struct {
	owner   *Fiber // Component that receives uncaught action errors.
	pending *Queue // Tracks the number of pending runs.
	result  *Queue // Stores the latest action result.

	mu      sync.Mutex
	latest  any
	waiting []*actionRun
	running bool
}

type action func(ctx context.Context, prev any) (next any, err error)

type actionRun struct {
	ctx        context.Context
	action     action
	transition *Transition
	watched    bool // Deliver errors to the Watch caller instead of the error boundary.
	err        error
	done       chan struct{}
}

// dispatch queues a run of do in the current goroutine's transition, or creates a new transition.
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

// Watch invokes dispatch, captures the action run it queues, and waits for the
// run to complete or ctx to be canceled. It returns the run's error, ctx.Err(),
// or nil if dispatch did not queue an action.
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
