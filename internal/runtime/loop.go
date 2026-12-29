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
	stallTime      = 500 * time.Millisecond // Duration before a busy loop or blocked queue counts as stalled.
	doubleTime     = 400 * time.Millisecond // Max interval between two Ctrl+C presses to force-exit a stalled program.
	emergencyGrace = 2 * time.Second        // Grace period before abandoning the terminal on forced exit.
	unmountGrace   = time.Second            // Timeout for unmount cleanup hooks.
	outputGrace    = 500 * time.Millisecond // Timeout for draining the final frame on shutdown.
)

// open opens and configures the terminal session. When ask is false, capability
// probing is disabled.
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

// Run opens the terminal and runs the event and frame loop until the program
// quits or ctx is canceled.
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

// live starts the terminal session and runs the main loop until shutdown.
// Any panic is captured as a fatal failure; the returned error is non-nil only
// if starting the terminal session fails.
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

	// Flush any final pending frame before shutting down so last-moment updates appear.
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

// loop runs the main event, frame pacing, and background rendering loop until r stops.
func (r *Root) loop() {
	due := time.NewTimer(0)
	due.Stop()
	defer due.Stop()
	var drawn time.Time // Wall-clock time of the last drawn frame for real-time pacing.
	first := true
	for !r.stopped() {
		r.busySince.Store(time.Now().UnixNano())
		r.handleAll()
		if r.stopped() {
			return
		}
		var wait <-chan time.Time
		if r.output.ready() && (first || r.pending() || r.more && !r.away || r.animating()) {
			// Pace frames to at most one per configured interval.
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

// workAhead processes background-priority fiber work until input arrives, the
// time slice expires, or the next animated frame is due.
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

// receiver returns the session input callback invoked on the session's reader
// goroutine.
func (r *Root) receiver() func(msg session.Message) {
	var pressed time.Time // Timestamp of the previous Ctrl+C press.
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
				patience = 0 // Drop subsequent backpressured input immediately while stalled.
			}
		}
	}
}

// stuck reports whether the main loop or input queue has been stalled longer
// than stallTime.
func (r *Root) stuck(now time.Time) bool {
	busy := r.busySince.Load()
	return busy != 0 && now.Sub(time.Unix(0, busy)) > stallTime || r.queue.stuck(stallTime)
}

// abandon forcibly restores the terminal if normal shutdown does not finish
// within emergencyGrace.
func (r *Root) abandon() {
	grace := time.NewTimer(emergencyGrace)
	defer grace.Stop()
	select {
	case <-r.ended:
	case <-grace.C:
		r.terminal.Abandon()
	}
}

// finish closes the terminal session and unmounts the component tree.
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

// unmount tears down animations, dispatchers, and fibers within unmountGrace.
func (r *Root) unmount() {
	if r.unmounted {
		return
	}
	r.unmounted = true
	mine := r.driver.Load()
	within(unmountGrace, func() {
		r.driver.Store(goroutineID())
		defer func() { _ = recover() }() // Ignore cleanup panics during shutdown.
		r.views.end(r, func(*animation) bool { return true })
		r.events.Close()
		r.fibers.Unmount()
	})
	r.driver.Store(mine)
}

// result resolves the final error returned by [Root.Run].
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

// print writes the failure message and any available stack traces to os.Stderr.
func (f *failure) print() {
	text := f.err.Error() + "\n"
	for _, part := range [...]string{f.info.ComponentStack, f.info.Stack} {
		if part != "" {
			text += "\n" + part + "\n"
		}
	}
	_, _ = os.Stderr.WriteString(text)
}

// Unmount stops the program, unmounts the tree, and restores the terminal.
// It blocks until teardown completes unless called reentrantly on r's goroutine.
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

// Drive starts r in synchronous mode without a background loop. Mutations and
// dispatched events execute and draw before returning. The caller must supply
// an [Options.Terminal]; terminal capability probing is skipped.
//
// Simulated time advances only via [Root.Step], and work posted from other
// goroutines waits for [Root.Step] or [Root.Flush]. Uncaught render errors
// unmount r and are reported by [Root.Err]; panics in event handlers propagate
// to the caller of [Root.Dispatch].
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
