package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/session"
)

const (
	stallTime      = 500 * time.Millisecond // How long the loop may be busy before the program counts as stuck.
	doubleTime     = 400 * time.Millisecond // Time between two presses of Ctrl+C that end a program that is.
	emergencyGrace = 2 * time.Second        // How long it then has to end by itself.
	unmountGrace   = time.Second            // How long the cleanups of a program may take that has ended.
	outputGrace    = 500 * time.Millisecond // How long the last frame may take.
)

// open gets the terminal ready to be started.
func (r *Root) open(ask bool) error {
	timeout := r.opts.ProbeTimeout
	if !ask {
		timeout = -1
	}
	s, err := r.opts.Open(r.opts.Terminal, session.Config{
		Size: r.opts.Size, Env: r.opts.Env, Caps: r.opts.Capabilities, Profile: r.opts.ColorProfile,
		ProbeTimeout: timeout, Modes: r.opts.Window.Modes,
		HandOver: func() []byte { return r.writer.HandOver(nil) },
		Signaled: r.opts.Errors.InputSignaled, NoClipboard: r.opts.Errors.NoClipboard,
	})
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.terminal = s
	r.mu.Unlock()
	r.windows.modes, r.windows.changed = s.Modes(), true
	r.viewport.Set(s.Size())
	return nil
}

// Run runs the program until it has quit or ctx has ended.
func (r *Root) Run(ctx context.Context) (err error) {
	if r.static {
		return errStatic
	}
	if !r.ran.CompareAndSwap(false, true) {
		return errRan
	}
	defer close(r.ended)
	if ctx == nil {
		ctx = context.Background()
	}
	if r.stopped() || ctx.Err() != nil {
		r.stop()
		r.beginLoop()
		defer r.endLoop()
		r.unmount()
		return ctx.Err()
	}
	defer context.AfterFunc(ctx, r.stop)()

	r.beginLoop()
	defer r.endLoop()
	r.mounted()
	if err := r.open(true); err != nil {
		r.stop()
		r.unmount()
		return err
	}
	leave := enterConsole(r)
	err = r.live()
	r.finish()
	leave()
	if err != nil {
		return err
	}
	return r.result(ctx)
}

// live runs the program up to the moment that it is to end. A panic ends it. The error is that of a terminal that
// cannot be started.
func (r *Root) live() error {
	defer func() {
		if v := recover(); v != nil {
			r.fail(&failure{
				value: v, err: asError(v), info: element.ErrorInfo{Stack: string(debug.Stack())}, panicked: true,
			})
		}
	}()
	if err := r.terminal.Start(r.receiver()); err != nil {
		r.stop()
		return err
	}
	r.terminal.Probe()
	r.capsChanged()
	r.output = startOutput(r.terminal, func(err error) {
		r.wrote(err)
		notify(r.wake)
	})
	r.loop()

	// What has changed just before the end is what the program leaves behind.
	r.terminal.Quit()
	r.mu.Lock()
	failed := r.failure != nil || r.writeErr != nil
	r.mu.Unlock()
	if !failed && (r.pending() || r.more) {
		r.output.wait(outputGrace)
		r.draw(0)
	}
	return nil
}

func asError(v any) error {
	if err, ok := v.(error); ok {
		return err
	}
	return fmt.Errorf("%v", v)
}

// loop handles input and draws until the program is to end.
func (r *Root) loop() {
	due := time.NewTimer(0)
	due.Stop()
	defer due.Stop()
	var drawn time.Time // When the last frame was made, by the time of the system, which is that of whoever looks at it.
	first := true
	for !r.stopped() {
		r.busySince.Store(time.Now().UnixNano())
		r.handleAll()
		if r.stopped() {
			return
		}
		var wait <-chan time.Time
		if r.output.ready() && (first || r.pending() || r.more && !r.away || r.animating()) {
			// A frame is due no earlier than an interval after the last one.
			left := r.opts.interval() - time.Since(drawn)
			if first || left <= 0 {
				first = false
				drawn = time.Now()
				r.draw(r.elapsed())
				continue
			}
			due.Reset(left)
			wait = due.C
		}
		if r.fibers.Next() == fiber.PriorityBackground && r.queue.empty() {
			r.workAhead(drawn)
			continue
		}
		r.busySince.Store(0)
		select {
		case <-r.quit:
		case <-r.queue.ready:
		case <-r.wake:
		case <-wait:
		}
	}
}

// workAhead renders in the background, until something else is to be done or a frame is due.
func (r *Root) workAhead(drawn time.Time) {
	until := time.Now().Add(r.opts.slice())
	if due := drawn.Add(r.opts.interval()); r.animating() && due.Before(until) {
		until = due
	}
	if committed, _ := r.fibers.Work(func() bool { return !r.queue.empty() || !time.Now().Before(until) }); committed {
		r.arrange()
	}
	if r.fibers.Dead() {
		r.stop()
	}
}

// receiver returns the function that takes what the terminal has sent, on a goroutine of the session.
func (r *Root) receiver() func(msg session.Message) {
	var pressed time.Time // When Ctrl+C was pressed last.
	patience := time.Second
	return func(msg session.Message) {
		if key, ok := msg.(*event.KeyEvent); ok && !key.Release && !key.Repeat && key.Matches("ctrl+c") {
			now := time.Now()
			if now.Sub(pressed) < doubleTime && r.stuck(now) {
				r.interrupted.Store(true)
				r.stop()
				go r.abandon()
				return
			}
			pressed = now
		}
		switch msg.(type) {
		case *event.ResizeEvent, session.InputEnded, session.SuspendAsked, session.CapsFound:
			r.queue.push(msg)
		default:
			if r.queue.offer(msg, patience, r.quit) {
				patience = time.Second
			} else {
				patience = 0 // The program is stuck, so nothing more will be taken for now.
			}
		}
	}
}

// stuck reports whether the program does not answer.
func (r *Root) stuck(now time.Time) bool {
	busy := r.busySince.Load()
	return busy != 0 && now.Sub(time.Unix(0, busy)) > stallTime || r.queue.stuck(stallTime)
}

// abandon gives the terminal back if the program does not get around to it.
func (r *Root) abandon() {
	grace := time.NewTimer(emergencyGrace)
	defer grace.Stop()
	select {
	case <-r.ended:
	case <-grace.C:
		r.terminal.Abandon()
	}
}

// finish gives the terminal back and unmounts the tree.
func (r *Root) finish() {
	if r.unmounted {
		return
	}
	r.waitForPulse(0)
	if s := r.terminal; s != nil {
		s.Quit()
		if r.output != nil {
			r.output.close(outputGrace)
		}
		if r.away {
			s.Close(nil)
		} else {
			s.Close(func() []byte { return r.writer.Release(nil, false) })
		}
	}
	r.unmount()
}

// unmount takes down the tree, which runs the cleanups of the program.
func (r *Root) unmount() {
	if r.unmounted {
		return
	}
	r.unmounted = true
	mine := r.driver.Load()
	within(unmountGrace, func() {
		r.driver.Store(goroutineID())
		defer func() { _ = recover() }() // The program has ended already, for whatever reason counts.
		r.views.end(r, func(*animation) bool { return true })
		r.events.Close()
		r.fibers.Unmount()
	})
	r.driver.Store(mine)
}

// result returns how the program has ended.
func (r *Root) result(ctx context.Context) error {
	r.mu.Lock()
	f, writeErr := r.failure, r.writeErr
	r.mu.Unlock()
	switch {
	case f != nil:
		if f.panicked && r.opts.Repanic {
			panic(f.value)
		}
		if r.opts.OnUncaughtError == nil {
			f.print()
		}
		if f.panicked {
			return fmt.Errorf("%w: %w", r.opts.Errors.Panic, f.err)
		}
		return f.err
	case r.interrupted.Load():
		return r.opts.Errors.Interrupted
	case writeErr != nil && !errors.Is(writeErr, session.ErrStalled):
		return writeErr
	}
	return ctx.Err()
}

// print writes what has gone wrong, and where, to the standard error.
func (f *failure) print() {
	text := f.err.Error() + "\n"
	for _, part := range [...]string{f.info.ComponentStack, f.info.Stack} {
		if part != "" {
			text += "\n" + part + "\n"
		}
	}
	_, _ = os.Stderr.WriteString(text)
}

// Unmount ends the program, unmounts the tree and gives the terminal back. It returns when that is done, unless it is
// called from inside of what the program is doing.
func (r *Root) Unmount() {
	r.stop()
	if r.mine() {
		return
	}
	r.mounted()
	if r.take(r.finish) {
		return
	}
	timeout := time.NewTimer(emergencyGrace + unmountGrace)
	defer timeout.Stop()
	select {
	case <-r.ended:
	case <-timeout.C:
	}
}

// Drive has r driven by hand from now on, without a loop: what it is told to do is done and drawn when the call
// returns. The terminal has to be one that is given. It is not asked what it can do.
//
// Time passes only with [Root.Step], and what other goroutines leave to do waits for that or for [Root.Flush]. An
// error that nothing catches unmounts r and is returned by [Root.Err], while a panic in an event handler goes to
// whoever sent the event.
func (r *Root) Drive() (err error) {
	if r.static {
		return errStatic
	}
	if !r.ran.CompareAndSwap(false, true) {
		return errRan
	}
	r.mounted()
	r.take(func() {
		if err = r.open(false); err != nil {
			return
		}
		r.last = r.clock.Now()
		if err = r.terminal.Start(r.receiver()); err != nil {
			return
		}
		r.terminal.Probe()
		r.capsChanged()
	})
	if err != nil {
		r.Unmount()
		return err
	}
	r.hand.Store(true)
	r.Flush()
	return nil
}
