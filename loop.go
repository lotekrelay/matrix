package matrix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/signal"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

func currentGoroutineID() uint64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	field := bytes.TrimPrefix(buf[:n], []byte("goroutine "))
	idx := bytes.IndexByte(field, ' ')
	if idx <= 0 {
		return 0
	}
	id, _ := strconv.ParseUint(string(field[:idx]), 10, 64)
	return id
}

func (e *Root) runResult() error {
	e.mu.Lock()
	writeErr := e.writeErr
	e.mu.Unlock()
	if writeErr != nil {
		return writeErr
	}
	if e.interrupted.Load() {
		return ErrInterrupted
	}
	return nil
}

// notify makes ch, which has a buffer of one, ready unless it already is.
func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// drive runs fn as the one goroutine that owns the tree, first waiting for another that does. While
// [Root.Run] owns it on another goroutine it returns false without running fn. A [Root.Unmount] asked
// for during fn happens once fn has returned.
func (e *Root) drive(fn func()) bool {
	gid := currentGoroutineID()
	if e.driverGID.Load() == gid {
		fn()
		return true
	}
	e.driveMu.Lock()
	defer e.driveMu.Unlock()
	if e.loopActive.Load() {
		return false
	}
	e.driverGID.Store(gid)
	defer e.driverGID.Store(0)
	defer func() {
		if e.unmountAsked.Load() {
			e.teardown(false)
		}
	}()
	fn()
	return true
}

// loopRequest is work the loop does between frames for another goroutine, which waits for it.
type loopRequest struct {
	run     func() error
	aborted error // What the caller gets when the root stops first.
	done    chan error
}

func (e *Root) serve(req loopRequest) {
	if e.isStopping() {
		req.done <- req.aborted
		return
	}
	req.done <- req.run()
}

// onLoop returns what fn returns, run by the goroutine that owns the tree and the terminal: the
// caller's, or that of an active [Root.Run]. It returns aborted if the root stops before running fn.
func (e *Root) onLoop(fn func() error, aborted error) (err error) {
	if e.drive(func() { err = fn() }) {
		return err
	}
	req := loopRequest{run: fn, aborted: aborted, done: make(chan error, 1)}
	select {
	case e.requests <- req:
	case <-e.quitCh:
		return aborted
	}
	select {
	case err := <-req.done:
		return err
	case <-e.runDone:
		select {
		case err := <-req.done:
			return err
		default:
			return aborted
		}
	}
}

// loopCall is an event that has the loop call it, after the input that was queued before it.
type loopCall func()

func (loopCall) isInputEvent() {}

func (e *Root) run() (retErr error) {
	e.driveMu.Lock()
	e.driverGID.Store(currentGoroutineID())
	e.loopActive.Store(true)
	e.driveMu.Unlock()
	defer func() {
		e.driveMu.Lock()
		e.loopActive.Store(false)
		e.driverGID.Store(0)
		e.driveMu.Unlock()
	}()
	defer func() {
		rec := recover()
		e.forceQuit()
		e.teardown(true)
		e.restoreTerm()
		if rec == nil {
			return
		}
		if e.opts.WithoutCatchPanics {
			panic(rec)
		}
		stack := debug.Stack()
		if err, ok := rec.(error); ok {
			retErr = fmt.Errorf("%w: %w\n%s", ErrPanic, err, stack)
		} else {
			retErr = fmt.Errorf("%w: %v\n%s", ErrPanic, rec, stack)
		}
	}()

	if e.job != nil {
		e.job.runUnder(e)
	}
	if !e.isStopping() {
		e.termWriteMu.Lock()
		err := e.enterRaw()
		e.termWriteMu.Unlock()
		if err != nil {
			return err
		}
		e.loop()
	}
	e.teardown(false)
	return e.runResult()
}

// loop reads input and draws frames until the root is asked to stop.
func (e *Root) loop() {
	go e.inputLoop()

	if e.opts.ProbeTimeout > 0 {
		e.runActiveProbe()
	}

	e.startFlusher()

	// Passive effects run on this goroutine after each frame is handed to the
	// flusher, so they never overlap render, commit or event handlers.

	// Initial synchronous paint so the screen appears immediately with probed capabilities/theme.
	e.markLoopBusy()
	_, _ = e.stepFrame(0)

	frameInterval := e.frameInterval()
	lastTick := time.Now()
	var ticker *time.Ticker
	var tickCh <-chan time.Time

	startTicker := func() {
		if ticker == nil {
			ticker = time.NewTicker(frameInterval)
			tickCh = ticker.C
			lastTick = time.Now()
		}
	}
	stopTicker := func() {
		if ticker != nil {
			ticker.Stop()
			ticker = nil
			tickCh = nil
		}
	}
	defer stopTicker()

	var lastFrameDone time.Time
	var lastFlushDur time.Duration

	var paceTimer *time.Timer
	var paceCh <-chan time.Time
	pace := func(wait time.Duration) {
		if paceCh != nil {
			return
		}
		if paceTimer == nil {
			paceTimer = time.NewTimer(wait)
		} else {
			paceTimer.Reset(wait)
		}
		paceCh = paceTimer.C
	}
	defer func() {
		if paceTimer != nil {
			paceTimer.Stop()
		}
	}()

	drainStaleTick := func() {
		if ticker != nil {
			ticker.Reset(frameInterval)
			select {
			case <-tickCh:
			default:
			}
		}
	}

	commitStep := func(dt time.Duration, drainTick bool) bool {
		flushed, flushDur := e.stepFrame(dt)
		if !flushed {
			return false
		}
		lastFrameDone = time.Now()
		lastFlushDur = flushDur
		if drainTick {
			drainStaleTick()
		}
		return true
	}

	// elapsed returns the time since the last tick and makes now the last tick.
	elapsed := func(now time.Time) time.Duration {
		if now.Before(lastTick) {
			return 0
		}
		dt := now.Sub(lastTick)
		lastTick = now
		return dt
	}

	consumeExecReset := func(now time.Time) bool {
		if e.resetTickAfterExec.Swap(false) {
			drainStaleTick()
			lastTick = now
			return true
		}
		return false
	}

	backgroundCommitted := false
	stepIfReady := func() {
		e.processQueuedEvents()
		now := time.Now()
		consumeExecReset(now)
		if !e.hasPendingActivity() || e.frameBackpressured() {
			return
		}
		if wait := frameInterval - now.Sub(lastTick); wait > 0 {
			if ticker == nil {
				pace(wait)
			}
			return
		}
		commitStep(elapsed(now), true)
	}
	tick := func(now time.Time) bool {
		if e.frameBackpressured() {
			return false
		}
		dt := elapsed(now)
		e.processQueuedEvents()
		if consumeExecReset(time.Now()) {
			dt = 0
		}
		return commitStep(dt, false)
	}

	for !e.isStopping() {
		consumeExecReset(time.Now())
		active := e.hasPendingActivity()
		switch {
		case paceCh != nil:
		case active:
			startTicker()
		default:
			stopTicker()
		}

		if e.canWorkAhead(backgroundCommitted) && len(tickCh) == 0 {
			e.markLoopBusy()
			if commitStep(0, false) {
				backgroundCommitted = true
			}
			continue
		}

		e.loopBusySince.Store(0)
		select {
		case <-e.quitCh:

		case req := <-e.requests:
			e.markLoopBusy()
			e.serve(req)
			e.markLoopBusy()
			stepIfReady()

		case <-e.flushDoneCh:
			e.markLoopBusy()
			lastFlushDur = time.Duration(e.lastWriteDur.Load())
			stepIfReady()

		case <-e.events.ready:
			e.markLoopBusy()
			backgroundCommitted = false
			urgent := e.processQueuedEvents()
			now := time.Now()
			consumeExecReset(now)
			minPace := max(frameInterval, max(lastFlushDur, time.Duration(e.lastWriteDur.Load())))
			if !e.frameBackpressured() && (urgent || lastFrameDone.IsZero() || now.Sub(lastFrameDone) >= minPace) {
				commitStep(elapsed(now), true)
			}

		case <-e.wakeCh:
			e.markLoopBusy()
			if !active && !e.frameBackpressured() {
				now := time.Now()
				if wait := frameInterval - now.Sub(lastTick); wait > 0 && !lastFrameDone.IsZero() {
					pace(wait)
					continue
				}
				elapsed(now)
				commitStep(0, true)
			}

		case now := <-paceCh:
			e.markLoopBusy()
			paceCh = nil
			tick(now)

		case now := <-tickCh:
			e.markLoopBusy()
			backgroundCommitted = false
			if tick(now) && lastFrameDone.Sub(lastTick) >= frameInterval {
				drainStaleTick()
			}
		}
	}
}

const loopStallThreshold = 500 * time.Millisecond

func (e *Root) markLoopBusy() {
	e.loopBusySince.Store(time.Now().UnixNano())
}

func (e *Root) isLoopStalled(now time.Time) bool {
	if busy := e.loopBusySince.Load(); busy != 0 && now.Sub(time.Unix(0, busy)) > loopStallThreshold {
		return true
	}
	if oldest := e.events.oldestAt.Load(); oldest != 0 && now.Sub(time.Unix(0, oldest)) > loopStallThreshold {
		return true
	}
	return false
}

func (e *Root) canWorkAhead(backgroundCommitted bool) bool {
	if e.frameBackpressured() || e.events.pending() > 0 || len(e.requests) > 0 {
		return false
	}
	if e.reconciler.HasYieldedWork() {
		return true
	}
	return !backgroundCommitted && e.reconciler.HasOnlyBackgroundWork()
}

func (e *Root) frameBackpressured() bool {
	return e.flushInFlight.Load() > 0
}

func (e *Root) waitFlusherIdle() {
	for deadline := time.Now().Add(250 * time.Millisecond); e.flushInFlight.Load() > 0 && time.Now().Before(deadline); {
		time.Sleep(250 * time.Microsecond)
	}
}

func (e *Root) writeFrame(data []byte) time.Duration {
	if len(data) == 0 || e.term == nil || e.abandoned.Load() {
		return 0
	}
	e.termWriteMu.Lock()
	if e.abandoned.Load() || e.terminalReleased.Load() {
		e.termWriteMu.Unlock()
		return 0
	}
	start := time.Now()
	written, writeErr := e.term.Write(data)
	flushDur := time.Since(start)
	e.termWriteMu.Unlock()
	e.lastWriteDur.Store(int64(flushDur))
	if writeErr == nil && written != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		e.mu.Lock()
		if e.writeErr == nil {
			e.writeErr = writeErr
		}
		e.mu.Unlock()
		e.forceQuit()
	}
	return flushDur
}

func (e *Root) startFlusher() {
	e.flushCh = make(chan []byte, 1)
	e.freeBufCh = make(chan []byte, 2)
	e.flushDoneCh = make(chan struct{}, 1)
	e.freeBufCh <- make([]byte, 0, 64*1024)
	e.freeBufCh <- make([]byte, 0, 64*1024)

	e.flushWG.Add(1)
	go func() {
		defer e.flushWG.Done()
		for data := range e.flushCh {
			e.writeFrame(data)
			if cap(data) > 0 && cap(data) <= 8<<20 {
				select {
				case e.freeBufCh <- data[:0]:
				default:
				}
			}
			if e.flushInFlight.Add(-1) == 0 {
				notify(e.flushDoneCh)
			}
		}
	}()
}

func (e *Root) restoreTerm() {
	if !e.termRestored.CompareAndSwap(false, true) {
		return
	}
	e.rawEntered.Store(false)
	e.resetOwnModes()
	if e.abandoned.Load() {
		waitBounded(defaultFlushGrace, func() { _ = e.term.Restore() })
		return
	}
	_ = e.term.Restore()
}

func (e *Root) stopWorkersAndUnmount(afterPanic bool) {
	e.stopBase()
	e.workerMu.Lock()
	e.workersClosed = true
	e.workerMu.Unlock()
	waitBounded(defaultWorkerGrace, e.workerWG.Wait)
	unmount := func() {
		// The cleanups run here, so for as long as they do this goroutine owns the tree.
		e.driverGID.Store(currentGoroutineID())
		if afterPanic {
			defer func() { _ = recover() }()
		}
		e.reconciler.Unmount()
	}
	waitBounded(defaultUnmountGrace, unmount)
}

func (e *Root) drainPendingQueries() {
	if e.queryPendingCount.Swap(0) <= 0 || e.abandoned.Load() || !e.rawEntered.Load() {
		return
	}
	select {
	case <-e.inputDone:
		return
	default:
	}
	caps := e.Capabilities()
	if caps.NoInput || !caps.Probed || caps.ColorProfile == ProfilePlain {
		return
	}
	if e.terminalReleased.Load() {
		return
	}
	e.events.drain()
	if !e.lockTermWrite() {
		return
	}
	_, err := e.term.Write([]byte(seqQueryDA1))
	e.termWriteMu.Unlock()
	if err != nil {
		return
	}
	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	for {
		for _, ev := range e.events.drain() {
			if _, ok := ev.(da1Event); ok {
				return
			}
		}
		select {
		case <-e.events.ready:
		case <-e.inputDone:
			return
		case <-timer.C:
			return
		}
	}
}

// teardown stops the root for good: it draws what is still to be drawn, takes the root's state off the
// terminal, restores and closes it, and unmounts the tree. Only the goroutine that owns the tree calls it.
func (e *Root) teardown(afterPanic bool) {
	if e.tornDown {
		return
	}
	if !afterPanic && e.rawEntered.Load() && e.hasPendingActivity() {
		// What changed or was printed right before Quit is what the program leaves behind.
		e.flushSync()
	}
	e.shuttingDown.Store(true)
	e.tornDown = true
	e.forceQuit()
	for len(e.requests) > 0 {
		e.serve(<-e.requests)
	}
	if e.flushCh != nil {
		close(e.flushCh)
		// A frame write that never returns (stalled PTY, SSH or pipe) must not
		// keep shutdown from restoring the terminal.
		if !waitBounded(defaultFlushGrace, e.flushWG.Wait) {
			e.abandoned.Store(true)
		}
		e.flushCh = nil
	}
	if !afterPanic {
		// Fence against any queryTerminal/requestClipboardRead goroutine that
		// passed the stopping check before shuttingDown was stored, so all
		// in-flight query writes finish and register before drainPendingQueries.
		if !e.abandoned.Load() && e.lockTermWrite() {
			e.termWriteMu.Unlock()
		}
		e.drainPendingQueries()
	}
	e.stopInput()
	if !e.terminalReleased.Load() {
		e.clearScreen()
	}
	e.stopBase()
	e.restoreTerm()
	signal.Stop(e.interrupts)
	e.stopWorkersAndUnmount(afterPanic)
	if afterPanic || e.abandoned.Load() {
		waitBounded(defaultFlushGrace, func() { _ = e.term.Close() })
		return
	}
	_ = e.term.Close()
}

// waitBounded runs fn and reports whether it returned within grace.
func waitBounded(grace time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

// lockTermWrite takes termWriteMu. It gives up only when the output has been
// abandoned, or when a root that is shutting down or has no input left has waited
// flushGrace behind a frame write that never returns, so a stalled terminal cannot
// wedge the render loop.
func (e *Root) lockTermWrite() bool {
	var endedAt time.Time
	for !e.abandoned.Load() {
		if e.termWriteMu.TryLock() {
			if !e.abandoned.Load() {
				return true
			}
			e.termWriteMu.Unlock()
			return false
		}
		ended := true
		select {
		case <-e.quitCh:
		case <-e.inputDone:
		default:
			ended = false
		}
		if ended {
			if endedAt.IsZero() {
				endedAt = time.Now()
			} else if time.Since(endedAt) >= defaultFlushGrace {
				return false
			}
		}
		time.Sleep(200 * time.Microsecond)
	}
	return false
}

// sendFrame hands raw to the flusher, waiting for it to take the frame before. A root that is
// shutting down or has no input left waits only flushGrace, and then abandons the output: the
// terminal has stopped reading.
func (e *Root) sendFrame(raw []byte) bool {
	if e.abandoned.Load() {
		return false
	}
	select {
	case e.flushCh <- raw:
		return true
	case <-e.quitCh:
	case <-e.inputDone:
	}
	timer := time.NewTimer(defaultFlushGrace)
	defer timer.Stop()
	select {
	case e.flushCh <- raw:
		return true
	case <-timer.C:
		e.abandoned.Store(true)
		return false
	}
}

func (e *Root) armEmergencyExit() {
	e.emergencyOnce.Do(func() {
		go func() {
			timer := time.NewTimer(defaultEmergencyGrace)
			defer timer.Stop()
			select {
			case <-e.runDone:
				return
			case <-timer.C:
			}
			e.abandoned.Store(true)
			e.stopInput()
			e.resetOwnModes()
			_ = e.term.Close()
			if e.termRestored.CompareAndSwap(false, true) {
				e.rawEntered.Store(false)
				_ = e.term.Restore()
			}
		}()
	})
}

func (e *Root) reconcile() bool {
	if e.drainFocus() {
		e.committed = true
	}
	slice := e.opts.TimeSlice
	if e.flushing {
		slice = 0
	}
	before := e.focus.Active()
	committed := e.reconciler.PerformWork(slice)
	if committed {
		e.committed = true
	}
	if e.host.takeFocusTargetsChanged() || e.focus.needsRepair(committed, !e.reconciler.HasPendingWork()) {
		e.focus.repair(e.host.Root, e.host.Portals, e.host.takeAutoFocusIDs(), before)
	}
	return committed
}

const (
	maxLayoutPasses = 4
	maxFramePasses  = 4
)

func (e *Root) layoutFrame() {
	e.mu.Lock()
	w, h := e.width, e.height
	inline := e.renderer.Inline
	e.mu.Unlock()
	container := e.host.Root
	runLayout := func() {
		container.style.Width = Cells(w)
		container.style.Height = Cells(h)
		e.reconciler.computeLayout(container, w, h)
		overlayH := h
		if inline {
			overlayH = e.fitInlineBlock(container, h)
		}
		for _, p := range e.host.Portals {
			e.reconciler.computeLayout(p, w, overlayH)
		}
	}
	runLayout()
	for pass := 0; pass < maxLayoutPasses; pass++ {
		// Wait for measured children to settle before scrolling. An
		// uncontrolled scroll only dirties layout; a controlled one may
		// also ask its owner to commit a new offset.
		if !e.reconciler.HasPendingUrgentWork() && !e.revealFocused() {
			break
		}
		if e.reconciler.HasPendingUrgentWork() && !e.reconcile() {
			break
		}
		runLayout()
	}
	e.syncTyping()
}

func (e *Root) fitInlineBlock(container *HostNode, maxRows int) int {
	rows := inlineBlockHeight(container, maxRows)
	e.renderer.setInlineHeight(rows)
	return rows
}

func (e *Root) flushDiscreteUpdates() {
	if !e.reconciler.HasPendingUrgentWork() {
		return
	}
	if e.reconcile() {
		e.syncWindows()
		e.layoutFrame()
		e.reconciler.FlushPassiveEffects()
	}
}

func (e *Root) frameInterval() time.Duration {
	if e.opts.TargetFPS <= 0 {
		return time.Second / 60
	}
	return max(time.Microsecond, time.Second/time.Duration(e.opts.TargetFPS))
}

func (e *Root) stepFrames(dt time.Duration) {
	if dt <= 0 || !e.hasFrameSubs.Load() {
		return
	}
	e.mu.Lock()
	if e.frameSubs.len() == 0 {
		e.frameClockActive = false
		e.mu.Unlock()
		return
	}
	first := !e.frameClockActive
	e.frameClockActive = true
	e.frameSubSnap = e.frameSubs.snapshot(e.frameSubSnap)
	e.mu.Unlock()

	if first {
		frameInterval := e.frameInterval()
		if dt > frameInterval {
			dt = frameInterval
		}
	}
	for _, fn := range e.frameSubSnap {
		fn(dt)
	}
	clear(e.frameSubSnap)
	e.frameSubSnap = e.frameSubSnap[:0]
}

func (e *Root) emitFrame(raw []byte, recycleRendererBuf bool) time.Duration {
	if len(raw) == 0 {
		e.reconciler.FlushPassiveEffects()
		return 0
	}
	var flushDur time.Duration
	if e.flushCh == nil {
		flushDur = e.writeFrame(raw)
	} else {
		if recycleRendererBuf {
			select {
			case nextBuf := <-e.freeBufCh:
				e.renderer.out = nextBuf[:0]
			default:
				e.renderer.out = make([]byte, 0, 64*1024)
			}
		}
		e.flushInFlight.Add(1)
		if !e.sendFrame(raw) {
			e.flushInFlight.Add(-1)
		}
		flushDur = time.Duration(e.lastWriteDur.Load())
	}
	e.reconciler.FlushPassiveEffects()
	return flushDur
}

func (e *Root) stepFrame(dt time.Duration) (flushed bool, flushDur time.Duration) {
	e.stepFrames(dt)
	e.healGraphics()
	// A render pass takes one priority, and input goes first and alone so that nothing holds
	// it up. The updates it leaves waiting, timers and this frame's animation ticks, belong
	// in the same frame. Put off to the next, they wait again behind whatever input has
	// arrived by then, and a steady stream of it, such as a drag, stalls every animation on
	// screen until the starved updates expire.
	for pass := 0; pass < maxFramePasses; pass++ {
		if !e.reconcile() || !e.reconciler.HasForegroundWork() {
			break
		}
	}
	if e.parked() {
		// What changes in the meantime stays pending until the terminal is back.
		return false, 0
	}
	screenSwitched := e.syncWindows()

	e.mu.Lock()
	forceFull := e.forceFull || screenSwitched
	needFrame := e.needFrame
	e.forceFull, e.needFrame = false, false
	th := e.theme
	var above []string
	if len(e.abovePending) > 0 {
		above = slices.Clone(e.abovePending)
		e.abovePending = e.abovePending[:0]
	}
	e.mu.Unlock()

	if len(above) > 0 && e.renderer.Inline {
		e.renderer.queueAboveLines(above)
		needFrame = true
	}

	if !e.committed && !forceFull && !needFrame {
		return false, 0
	}

	committed := e.committed
	e.layoutFrame()
	e.committed = false
	container := e.host.Root
	portals := e.host.Portals

	if forceFull {
		e.renderer.Back.externalDirty = true
	}
	caps := e.drawCaps()
	if caps.InTmux && e.renderer.Inline {
		// Where the inline region is on the outer terminal is not known; see [frameGraphics].
		caps.KittyGraphics = false
	}
	e.renderer.Back.Caps = caps

	baseBG, baseFG := themeBaseColors(th, e.renderer.Inline)

	var full *Framebuffer
	if shouldUseFullPixelFrame(e.renderer.Inline, th.RenderMode, caps, container, portals) {
		e.mu.Lock()
		w, h := e.width, e.height
		e.mu.Unlock()
		cw, ch := fullPixelCellSize(caps, w)
		full = e.ensureCompositor(cw, ch).CompositeTree(container, portals, w, h, baseBG, baseFG, caps)
	}
	if full.valid() {
		e.wasFullPixel = true
		if caps.ITerm2Graphics {
			front := e.compositor.workBG
			e.renderer.mirrorFront(front)
			e.pixelOut = iterm2AppendFrame(e.pixelOut[:0], full, front.Width, front.Height, caps, e.renderer.SyncOutput)
			return true, e.emitFrame(slices.Clone(e.pixelOut), false)
		}
	} else if e.wasFullPixel {
		// Transitioning from full-frame pixel rendering to text rendering: clear any
		// terminal image surface and repaint every text cell.
		e.wasFullPixel = false
		forceFull = true
		e.renderer.Back.externalDirty = true
	}

	paintRes := paintTree(container, portals, e.renderer.Back, baseBG, baseFG)
	e.renderer.Cursor = paintRes.Cursor
	e.renderer.skipScroll = paintRes.PixelsOnly && !committed
	if full.valid() {
		e.renderer.coverWithSixel(full)
	}

	raw, deferred := e.renderer.diffEncode(forceFull)
	if deferred {
		// The renderer held cells back; give it another frame to send them.
		e.mu.Lock()
		e.needFrame = true
		e.mu.Unlock()
	}
	return len(raw) > 0, e.emitFrame(raw, true)
}

const (
	graphicsHealDebounce    = 250 * time.Millisecond
	maxQueuedGraphicsErrors = 1024
)

func (e *Root) queueGraphicsReply(ev kittyGraphicsEvent) {
	if ev.OK || ev.ID <= 0 {
		return
	}
	e.mu.Lock()
	if len(e.gfxErrIDs) < maxQueuedGraphicsErrors {
		e.gfxErrIDs = append(e.gfxErrIDs, uint32(ev.ID))
	}
	e.mu.Unlock()
	e.wake()
}

func (e *Root) healGraphics() {
	e.mu.Lock()
	ids := e.gfxErrIDs
	e.gfxErrIDs = nil
	due := e.gfxHealDue
	e.gfxHealDue = false
	e.mu.Unlock()
	if due {
		e.gfxHealArmed = false
	}

	for _, id := range ids {
		e.renderer.reportGraphicsError(id)
	}
	if !e.renderer.graphicsLossPending() {
		return
	}

	now := e.clock.Now()
	if e.gfxHealed {
		if wait := graphicsHealDebounce - now.Sub(e.gfxHealAt); wait > 0 {
			if !e.gfxHealArmed {
				e.gfxHealArmed = true
				e.clock.AfterFunc(wait, func() {
					e.mu.Lock()
					e.gfxHealDue = true
					e.mu.Unlock()
					e.wake()
				})
			}
			return
		}
	}
	e.gfxHealed, e.gfxHealAt, e.gfxHealArmed = true, now, false
	e.renderer.invalidateGraphics()
	e.mu.Lock()
	e.forceFull = true
	e.mu.Unlock()
}

func (e *Root) filterEvent(ev Event) Event {
	if e.opts.EventFilter == nil {
		return ev
	}
	switch ev.(type) {
	case KeyEvent, MouseEvent, PasteEvent, ResizeEvent:
		return e.opts.EventFilter(ev)
	default:
		return ev
	}
}

func (e *Root) dispatchFiltered(ev Event) {
	rs, _ := ev.(ResizeEvent)
	ev = e.filterEvent(ev)
	if rs.Resumed {
		// A filter can drop or change the size, but the resume happened regardless.
		if out, ok := ev.(ResizeEvent); ok {
			out.Resumed = true
			ev = out
		} else {
			e.handleEvent(ResizeEvent{Resumed: true})
		}
	}
	if ev != nil {
		e.handleEvent(ev)
	}
}

func (e *Root) injectEvent(ev Event) {
	e.reconciler.RunWithUrgentLane(func() {
		e.flushDiscreteUpdates()
		e.dispatchFiltered(ev)
	})
}

// flushSync draws frames until no update is pending, or a component keeps making them. During a commit
// it does nothing: the frame the commit belongs to is still to be drawn.
func (e *Root) flushSync() {
	if e.flushing || e.reconciler.committing || e.shuttingDown.Load() {
		return
	}
	e.flushing = true
	defer func() { e.flushing = false }()
	for range 16 {
		var dt time.Duration
		if e.hasFrameSubs.Load() && !e.loopActive.Load() {
			now := e.clock.Now()
			e.mu.Lock()
			if !e.lastHeadlessFrame.IsZero() && now.After(e.lastHeadlessFrame) {
				dt = now.Sub(e.lastHeadlessFrame)
			}
			e.lastHeadlessFrame = now
			e.mu.Unlock()
		}
		_, _ = e.stepFrame(dt)
		if e.unmountAsked.Load() || !e.reconciler.HasPendingWork() {
			break
		}
	}
}

func (e *Root) inputLoop() {
	defer close(e.inputDone)
	term, _ := e.term.(interface{ pipedInput() bool })
	parser := inputParser{cursorPosInFlight: e.cursorPosPending, piped: term != nil && term.pipedInput()}
	type inputChunk struct {
		data   []byte
		at     time.Time // When data was read.
		events []Event
	}
	readCh := make(chan inputChunk, 32)
	eventReader, _ := e.term.(EventReader)

	go func() {
		defer close(readCh)
		buf := make([]byte, 4096)
		for {
			select {
			case <-e.inputStopCh:
				return
			default:
			}
			n, err := e.term.Read(buf)
			chunk := inputChunk{data: bytes.Clone(buf[:n]), at: time.Now()}
			if eventReader != nil {
				chunk.events = eventReader.ReadEvents()
			}
			if n > 0 || len(chunk.events) > 0 {
				select {
				case readCh <- chunk:
				case <-e.inputStopCh:
					return
				}
			}
			if err != nil {
				if errors.Is(err, ErrInputSignaled) {
					e.interrupted.Store(true)
					e.forceQuit()
				}
				return
			}
		}
	}()

	var escTimer *time.Timer
	var escCh <-chan time.Time
	var lastCtrlC time.Time
	stalled := false

	push := func(ev Event) {
		switch ev := ev.(type) {
		case cursorPositionEvent:
			e.deliverCursorPosition(ev)
			return
		case cursorColorEvent:
			e.deliverCursorColor(ev)
			return
		}
		if ge, ok := isKittyStoreReply(ev); ok {
			e.queueGraphicsReply(ge)
			return
		}
		ke, isKey := ev.(KeyEvent)
		if parser.piped && ke.lineFeed {
			ev = KeyEvent{Key: KeyEnter, Mod: ke.Mod &^ ModCtrl}
		}
		if isKey && !ke.Release && !ke.Repeat && ke.Matches("ctrl+c") {
			now := time.Now()
			// The loop answers Ctrl+C, with quit guards and handlers. Only one that is stuck is overruled.
			if (stalled || e.isLoopStalled(now)) && now.Sub(lastCtrlC) < 400*time.Millisecond {
				e.interrupted.Store(true)
				e.forceQuit()
				e.armEmergencyExit()
				return
			}
			lastCtrlC = now
		}
		if _, ok := ev.(ResizeEvent); ok {
			e.events.push(ev)
			return
		}
		patience := defaultInputStallPatience
		if stalled {
			patience = 0
		}
		stalled = !e.events.offer(ev, e.inputStopCh, patience)
	}

	resizeCh := e.term.ResizeCh()
	for {
		select {
		case <-e.inputStopCh:
			if escTimer != nil {
				escTimer.Stop()
			}
			return

		case rs, ok := <-resizeCh:
			if !ok {
				// A backend that closes its channel on disconnect would otherwise win every select.
				resizeCh = nil
				continue
			}
			rs.Width, rs.Height = e.viewportFor(rs.Width, rs.Height)
			push(rs)

		case chunk, ok := <-readCh:
			// Events beside the bytes leave an escape sequence that is still to be completed alone.
			if escTimer != nil && (!ok || len(chunk.data) > 0) {
				escTimer.Stop()
				escCh = nil
			}
			if !ok {
				if parser.hasPendingEscape() {
					for _, ev := range parser.feed(nil, time.Now(), true) {
						push(ev)
					}
				}
				e.events.push(loopCall(e.forceQuit))
				return
			}
			if len(chunk.data) > 0 {
				chunk.events = append(parser.feed(chunk.data, chunk.at, false), chunk.events...)
			}
			for _, ev := range chunk.events {
				push(ev)
			}
			if len(chunk.data) > 0 && parser.hasPendingEscape() {
				escTimer = time.NewTimer(25 * time.Millisecond)
				escCh = escTimer.C
			}

		case <-escCh:
			escCh = nil
			events := parser.feed(nil, time.Now(), true)
			for _, ev := range events {
				push(ev)
			}
		}
	}
}

// processQueuedEvents dispatches the queued events, leaving those it does not reach within a frame's
// time for the next turn, and reports whether any was more than pointer motion.
func (e *Root) processQueuedEvents() (urgent bool) {
	if e.events.pending() == 0 {
		return false
	}
	deadline := time.Now().Add(e.frameInterval())
	e.reconciler.RunWithUrgentLane(func() {
		for {
			ev, ok := e.events.pop()
			if !ok {
				return
			}
			if !isMotion(ev) {
				urgent = true
			}
			e.flushDiscreteUpdates()
			e.dispatchFiltered(ev)
			if e.events.pending() > 0 && !time.Now().Before(deadline) {
				notify(e.events.ready)
				return
			}
		}
	})
	return urgent
}

// runActiveProbe asks the terminal what it can do and waits for the answers, up to the DA1 reply that
// follows them. Input that arrives meanwhile stays queued.
func (e *Root) runActiveProbe() {
	base := e.Capabilities()
	seq := probeSequence(base)
	if seq == "" {
		return
	}
	e.probeState = newProbeState(base)
	e.termWriteMu.Lock()
	_, err := e.term.Write([]byte(seq))
	e.termWriteMu.Unlock()
	if err != nil {
		return
	}

	timer := time.NewTimer(e.opts.ProbeTimeout)
	defer timer.Stop()

	var deferred []Event
	for over := false; !over; {
		select {
		case <-e.quitCh:
			over = true
		case <-e.inputDone:
			over = true
		case <-timer.C:
			over = true
		case <-e.events.ready:
		}
		for _, ev := range e.events.drain() {
			consumed := false
			if !over {
				consumed, over = e.probeState.applyEvent(ev)
			}
			if !consumed {
				deferred = append(deferred, ev)
			}
		}
	}
	e.events.putBack(deferred)
	e.applyProbedCapabilities(e.probeState.finalize(), false)
}

func (e *Root) applyProbedCapabilities(caps Capabilities, scheduleRefresh bool) {
	if e.opts.HasCaps {
		preserved := e.opts.Caps
		preserved.setDefaultColors(caps)
		caps = preserved
	}
	e.opts.overrideColorProfile(&caps)
	e.mu.Lock()
	prevCaps := e.caps
	e.caps = caps
	themeChanged := e.resolveThemeLocked()
	e.mu.Unlock()

	if e.lockTermWrite() {
		if cn, ok := e.term.(CapabilityNegotiator); ok {
			cn.ApplyCapabilities(caps)
		}
		if e.ownModes != nil {
			e.writeOwnModes()
		}
		e.termWriteMu.Unlock()
	}

	e.renderer.SyncOutput = caps.SyncOutput && !e.opts.Without.has(FeatureSyncOutput)
	e.renderer.SyncHold = caps.SyncHold
	profileChanged := e.renderer.Profile != caps.ColorProfile
	if profileChanged {
		e.renderer.Profile = caps.ColorProfile
	}

	if scheduleRefresh && (themeChanged || profileChanged || caps != prevCaps) {
		if profileChanged {
			e.mu.Lock()
			e.forceFull = true
			e.mu.Unlock()
		}
		e.scheduleRootRefresh()
	}
}

func (e *Root) hasPendingActivity() bool {
	if e.hasFrameSubs.Load() || e.reconciler.HasPendingWork() || e.events.pending() > 0 || e.committed {
		return true
	}
	e.mu.Lock()
	force := e.forceFull || e.needFrame || len(e.abovePending) > 0 || len(e.gfxErrIDs) > 0 || e.gfxHealDue || len(e.focusQ) > 0
	e.mu.Unlock()
	return force
}

type engineRealClock struct {
	engine *Root
}

func (c *engineRealClock) Now() time.Time { return time.Now() }

func (c *engineRealClock) AfterFunc(d time.Duration, fn func()) Cleanup {
	if fn == nil {
		return func() {}
	}
	if d < 0 {
		d = 0
	}
	var stopped atomic.Bool
	t := time.AfterFunc(d, func() {
		if stopped.Load() || c.engine.baseStopped() {
			return
		}
		defer func() { _ = recover() }()
		fn()
	})
	return func() {
		stopped.Store(true)
		t.Stop()
	}
}

func (c *engineRealClock) Every(d time.Duration, fn func()) Cleanup {
	if fn == nil || d <= 0 {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.engine.spawnWorker(ctx, func(runCtx context.Context) {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				// Like AfterFunc, one panicking tick must not stop the ticker.
				func() {
					defer func() { _ = recover() }()
					fn()
				}()
			}
		}
	})
	return func() { cancel() }
}

type eventQueue struct {
	mu       sync.Mutex
	items    []Event
	head     int
	weight   int
	limit    int
	taken    uint64
	count    atomic.Int32
	oldestAt atomic.Int64
	ready    chan struct{}
	space    chan struct{}
}

const (
	defaultEventQueueLimit = 4 << 20
	eventBaseWeight        = 48
	eventQueueCompactMin   = 1024
	eventQueueKeepCap      = 4096
)

func newEventQueue() *eventQueue {
	return &eventQueue{
		limit: defaultEventQueueLimit,
		ready: make(chan struct{}, 1),
		space: make(chan struct{}, 1),
	}
}

func eventWeight(ev Event) int {
	if pe, ok := ev.(PasteEvent); ok {
		return eventBaseWeight + len(pe.Text)
	}
	return eventBaseWeight
}

func (q *eventQueue) push(ev Event) {
	q.mu.Lock()
	q.appendLocked(ev)
	q.mu.Unlock()
	notify(q.ready)
}

func (q *eventQueue) offer(ev Event, stop <-chan struct{}, patience time.Duration) bool {
	q.mu.Lock()
	var timer *time.Timer
	for q.weight >= q.limit && q.head < len(q.items) && !q.coalescesLocked(ev) {
		if patience <= 0 {
			q.mu.Unlock()
			return false
		}
		taken := q.taken
		q.mu.Unlock()
		if timer == nil {
			timer = time.NewTimer(patience)
			defer timer.Stop()
		}
		select {
		case <-q.space:
			q.mu.Lock()
			if q.taken != taken {
				timer.Reset(patience)
			}
			continue
		case <-stop:
			return false
		case <-timer.C:
		}
		q.mu.Lock()
		if q.taken == taken {
			q.mu.Unlock()
			return false
		}
		timer.Reset(patience)
	}
	q.appendLocked(ev)
	q.mu.Unlock()
	notify(q.ready)
	return true
}

func (q *eventQueue) coalescesLocked(ev Event) bool {
	n := len(q.items)
	return n > q.head && coalesces(q.items[n-1], ev)
}

func (q *eventQueue) appendLocked(ev Event) {
	if n := len(q.items); q.coalescesLocked(ev) {
		if rs, ok := ev.(ResizeEvent); ok {
			if prev, ok := q.items[n-1].(ResizeEvent); ok {
				ev = mergeResizeEvent(prev, rs)
			}
		}
		q.weight += eventWeight(ev) - eventWeight(q.items[n-1])
		q.items[n-1] = ev
		return
	}
	if q.head == len(q.items) {
		q.oldestAt.Store(time.Now().UnixNano())
	}
	q.items = append(q.items, ev)
	q.weight += eventWeight(ev)
	q.count.Add(1)
}

// putBack queues events that were taken from q again, before those that have arrived since.
func (q *eventQueue) putBack(evs []Event) {
	if len(evs) == 0 {
		return
	}
	q.mu.Lock()
	q.items = append(evs, q.items[q.head:]...)
	q.head = 0
	for _, ev := range evs {
		q.weight += eventWeight(ev)
	}
	q.count.Add(int32(len(evs)))
	q.oldestAt.Store(time.Now().UnixNano())
	q.mu.Unlock()
	notify(q.ready)
}

func (q *eventQueue) pop() (Event, bool) {
	q.mu.Lock()
	if q.head == len(q.items) {
		q.mu.Unlock()
		return nil, false
	}
	ev := q.items[q.head]
	q.items[q.head] = nil
	q.head++
	q.weight -= eventWeight(ev)
	q.count.Add(-1)
	if q.head == len(q.items) {
		q.items = q.items[:0]
		q.head = 0
		q.weight = 0
		q.oldestAt.Store(0)
		if cap(q.items) > eventQueueKeepCap {
			q.items = nil
		}
	} else {
		q.oldestAt.Store(time.Now().UnixNano())
		if q.head >= eventQueueCompactMin && q.head*2 >= len(q.items) {
			q.compactLocked()
		}
	}
	q.taken++
	q.mu.Unlock()
	notify(q.space)
	return ev, true
}

func (q *eventQueue) compactLocked() {
	live := len(q.items) - q.head
	if cap(q.items) > eventQueueKeepCap && live <= cap(q.items)/4 {
		fresh := make([]Event, live, max(2*live, eventQueueCompactMin))
		copy(fresh, q.items[q.head:])
		q.items = fresh
	} else {
		copy(q.items, q.items[q.head:])
		clear(q.items[live:])
		q.items = q.items[:live]
	}
	q.head = 0
}

func (q *eventQueue) drain() []Event {
	q.mu.Lock()
	var batch []Event
	if q.head < len(q.items) {
		batch = append(batch, q.items[q.head:]...)
		clear(q.items)
		q.items = q.items[:0]
		q.head = 0
		q.weight = 0
		q.count.Store(0)
		q.oldestAt.Store(0)
		q.taken++
	}
	q.mu.Unlock()
	if len(batch) > 0 {
		notify(q.space)
	}
	return batch
}

func (q *eventQueue) pending() int {
	return int(q.count.Load())
}

func coalesces(prev, next Event) bool {
	switch n := next.(type) {
	case MouseEvent:
		p, ok := prev.(MouseEvent)
		if !ok {
			return false
		}
		if n.Action == MouseMove && p.Action == MouseMove {
			return true
		}
		return n.Action == MouseDrag && p.Action == MouseDrag &&
			n.Button == p.Button && n.Mod == p.Mod
	case ResizeEvent:
		_, ok := prev.(ResizeEvent)
		return ok
	}
	return false
}

func isMotion(ev Event) bool {
	mm, ok := ev.(MouseEvent)
	return ok && (mm.Action == MouseMove || mm.Action == MouseDrag)
}
