package matrix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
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

func (e *Root) run() (retErr error) {
	defer e.runDoneOnce.Do(func() { close(e.runDone) })
	defer func() {
		if rec := recover(); rec != nil {
			e.mu.Lock()
			already := e.tornDown
			e.mu.Unlock()
			if !already {
				e.forceQuit()
				e.teardown(true)
			}
			e.restoreTerm()
			if e.opts.WithoutCatchPanics {
				panic(rec)
			}
			stack := debug.Stack()
			if err, ok := rec.(error); ok {
				retErr = fmt.Errorf("%w: %w\n%s", ErrPanic, err, stack)
			} else {
				retErr = fmt.Errorf("%w: %v\n%s", ErrPanic, rec, stack)
			}
		}
	}()
	select {
	case <-e.quitCh:
		e.shuttingDown.Store(true)
		e.mu.Lock()
		already := e.tornDown
		e.tornDown = true
		e.mu.Unlock()
		if !already {
			e.abortStart()
		} else {
			_ = e.term.Close()
		}
		return e.runResult()
	default:
	}
	e.loopGID.Store(currentGoroutineID())
	e.loopActive.Store(true)
	defer func() {
		e.loopActive.Store(false)
		e.loopGID.Store(0)
	}()

	if gate, ok := e.term.(outputGate); ok {
		gate.GateOutputOnSuspend()
	}
	if err := func() error {
		e.termWriteMu.Lock()
		defer e.termWriteMu.Unlock()
		if err := e.term.EnterRaw(); err != nil {
			return err
		}
		e.termRestored.Store(false)
		e.rawEntered.Store(true)
		if e.opts.Title != "" && e.Capabilities().ColorProfile != ProfilePlain {
			_ = e.term.SetTitle(e.opts.Title)
		}
		return nil
	}(); err != nil {
		e.abortStart()
		return err
	}
	defer e.restoreTerm()

	defer func() {
		e.mu.Lock()
		already := e.tornDown
		e.mu.Unlock()
		if !already {
			e.forceQuit()
			e.teardown(true)
		}
	}()

	// 1. Dedicated non-blocking input reader goroutine.
	e.inputDone = make(chan struct{})
	go e.inputLoop()

	// 2. Active DA1-fenced startup capability probing (preserves user input typed during probe).
	var earlyEvents []Event
	if !e.opts.DisableProbe {
		earlyEvents = e.runActiveProbe()
	}

	// 3. Dedicated 1-slot pipelined terminal flusher for exact PTY backpressure.
	e.startFlusher()

	// Passive effects run on this goroutine after each frame is handed to the
	// flusher, so they never overlap render, commit or event handlers.

	// Initial synchronous paint so the screen appears immediately with probed capabilities/theme.
	e.markLoopBusy()
	_, _ = e.stepFrame(0)

	if len(earlyEvents) > 0 {
		e.processEvents(earlyEvents)
		_, _ = e.stepFrame(0)
	}
	e.lastLoopBeat.Store(time.Now().UnixNano())

	frameInterval := time.Second / time.Duration(e.opts.TargetFPS)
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
		e.processQueuedEvents(frameInterval)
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
		dt := max(0, now.Sub(lastTick))
		commitStep(dt, true)
		if !now.Before(lastTick) {
			lastTick = now
		}
	}

	for {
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
			select {
			case <-e.quitCh:
				e.teardown(false)
				return e.runResult()
			default:
			}
			e.markLoopBusy()
			if commitStep(0, false) {
				backgroundCommitted = true
			}
			continue
		}

		e.loopBusySince.Store(0)
		e.lastLoopBeat.Store(time.Now().UnixNano())
		select {
		case <-e.quitCh:
			e.teardown(false)
			return e.runResult()

		case req := <-e.execCh:
			if e.isStopping() {
				req.done <- ctrlAbortErr(req.kind)
				e.teardown(false)
				return e.runResult()
			}
			stopTicker()
			err := e.runCtrlRequest(req)
			req.done <- err
			if e.isStopping() {
				e.teardown(false)
				return e.runResult()
			}
			e.resetTickAfterExec.Store(false)
			lastTick = time.Now()
			e.markLoopBusy()
			stepIfReady()

		case <-e.flushDoneCh:
			e.markLoopBusy()
			e.publishCompleted()
			lastFlushDur = time.Duration(e.lastWriteDur.Load())
			stepIfReady()

		case <-e.events.ready:
			e.markLoopBusy()
			backgroundCommitted = false
			urgent := e.processQueuedEvents(frameInterval)
			now := time.Now()
			consumeExecReset(now)
			minPace := max(frameInterval, max(lastFlushDur, time.Duration(e.lastWriteDur.Load())))
			if !e.frameBackpressured() && (urgent || lastFrameDone.IsZero() || now.Sub(lastFrameDone) >= minPace) {
				dt := max(0, now.Sub(lastTick))
				commitStep(dt, true)
				if !now.Before(lastTick) {
					lastTick = now
				}
			}

		case <-e.wakeCh:
			if len(e.execCh) > 0 {
				stopTicker()
			}
			e.drainExecRequests()
			if e.isStopping() {
				e.teardown(false)
				return e.runResult()
			}
			consumeExecReset(time.Now())
			e.markLoopBusy()
			if !active && !e.frameBackpressured() {
				now := time.Now()
				if wait := frameInterval - now.Sub(lastTick); wait > 0 && !lastFrameDone.IsZero() {
					pace(wait)
					continue
				}
				commitStep(0, true)
				if !now.Before(lastTick) {
					lastTick = now
				}
			}

		case now := <-paceCh:
			e.markLoopBusy()
			paceCh = nil
			if e.frameBackpressured() {
				e.skippedFrames.Add(1)
				continue
			}
			e.processQueuedEvents(frameInterval)
			if consumeExecReset(time.Now()) {
				now = lastTick
			}
			var dt time.Duration
			if !now.Before(lastTick) {
				dt = now.Sub(lastTick)
				lastTick = now
			}
			commitStep(dt, false)

		case now := <-tickCh:
			e.markLoopBusy()
			backgroundCommitted = false
			if e.frameBackpressured() {
				e.skippedFrames.Add(1)
				continue
			}
			var dt time.Duration
			if !now.Before(lastTick) {
				dt = now.Sub(lastTick)
				lastTick = now
			} else {
				now = lastTick
			}
			e.processQueuedEvents(frameInterval)
			if consumeExecReset(time.Now()) {
				now = lastTick
				dt = 0
			}
			if commitStep(dt, false) && lastFrameDone.Sub(now) >= frameInterval {
				drainStaleTick()
			}
		}
	}
}

const loopStallThreshold = 500 * time.Millisecond

func (e *Root) markLoopBusy() {
	now := time.Now().UnixNano()
	e.lastLoopBeat.Store(now)
	e.loopBusySince.Store(now)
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

func (e *Root) runCtrlRequest(req execRequest) error {
	if e.isStopping() {
		return ctrlAbortErr(req.kind)
	}
	switch req.kind {
	case ctrlRelease:
		e.loopBusySince.Store(0)
		return e.releaseTerminalImmediate()
	case ctrlRestore:
		e.loopBusySince.Store(0)
		defer e.resetTickAfterExec.Store(true)
		return e.restoreTerminalImmediate()
	case ctrlSuspend:
		return e.suspendImmediate()
	default:
		return e.runExecImmediate(req.cmd)
	}
}

func (e *Root) cancelQueuedCtrlRequests() {
	for {
		select {
		case req := <-e.execCh:
			req.done <- ctrlAbortErr(req.kind)
		default:
			return
		}
	}
}

func (e *Root) drainExecRequests() {
	for range cap(e.execCh) {
		if e.isStopping() {
			e.cancelQueuedCtrlRequests()
			return
		}
		select {
		case req := <-e.execCh:
			if e.isStopping() {
				req.done <- ctrlAbortErr(req.kind)
				e.cancelQueuedCtrlRequests()
				return
			}
			err := e.runCtrlRequest(req)
			req.done <- err
		default:
			return
		}
	}
}

func (e *Root) canWorkAhead(backgroundCommitted bool) bool {
	if e.frameBackpressured() || e.events.pending() > 0 {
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

type outputFrame struct {
	data  []byte
	stats FrameStats
}

func (e *Root) writeFrame(frame outputFrame) FrameStats {
	stats := frame.stats
	if len(frame.data) == 0 || e.term == nil || e.abandoned.Load() {
		return stats
	}
	e.termWriteMu.Lock()
	if e.abandoned.Load() || e.terminalReleased.Load() {
		e.termWriteMu.Unlock()
		return stats
	}
	start := time.Now()
	stats.BytesWritten, stats.WriteError = e.term.Write(frame.data)
	stats.FlushDuration = time.Since(start)
	e.termWriteMu.Unlock()
	e.lastWriteDur.Store(int64(stats.FlushDuration))
	if stats.WriteError == nil && stats.BytesWritten != len(frame.data) {
		stats.WriteError = io.ErrShortWrite
	}
	if stats.WriteError != nil {
		e.mu.Lock()
		if e.writeErr == nil {
			e.writeErr = stats.WriteError
		}
		e.mu.Unlock()
		e.forceQuit()
	}
	return stats
}

func (e *Root) publishFrame(stats FrameStats) {
	if stats.BytesWritten == 0 && stats.CellsChanged == 0 && stats.RowsScrolled == 0 && !stats.PixelsOnlyPaint && stats.WriteError == nil {
		e.mu.Lock()
		if stats.SkippedFrames > 0 {
			e.totalSkipped += uint64(stats.SkippedFrames)
		}
		stats.Frames = e.totalFrames
		stats.TotalSkipped = e.totalSkipped
		stats.FPS = e.fpsEWMA
		e.lastStats = stats
		e.mu.Unlock()
		return
	}
	now := time.Now()
	if e.clock != nil {
		now = e.clock.Now()
	}

	e.mu.Lock()
	e.totalFrames++
	if stats.SkippedFrames > 0 {
		e.totalSkipped += uint64(stats.SkippedFrames)
	}
	if e.fpsWinStart.IsZero() {
		e.fpsWinStart = now
	} else {
		e.fpsWinFrames++
		if el := now.Sub(e.fpsWinStart); el >= 250*time.Millisecond {
			inst := float64(e.fpsWinFrames) / el.Seconds()
			if e.fpsEWMA == 0 {
				e.fpsEWMA = inst
			} else {
				e.fpsEWMA = e.fpsEWMA*0.6 + inst*0.4
			}
			e.fpsWinStart = now
			e.fpsWinFrames = 0
		}
	}
	stats.Frames = e.totalFrames
	stats.TotalSkipped = e.totalSkipped
	stats.FPS = e.fpsEWMA
	e.lastStats = stats

	var due []func(FrameStats)
	if e.frameStatsSubs.len() > 0 {
		for i := range e.frameStatsSubs.entries {
			sub := e.frameStatsSubs.entries[i].fn
			if sub.lastPush.IsZero() || now.Sub(sub.lastPush) >= sub.interval {
				sub.lastPush = now
				due = append(due, sub.fn)
			}
		}
	}
	e.mu.Unlock()

	if e.opts.OnFrameStats != nil {
		e.opts.OnFrameStats(stats)
	}
	for _, fn := range due {
		fn(stats)
	}
}

// At most two frames can be outstanding during startup. Keep callbacks on
// the render loop, where they can safely schedule application work.
func (e *Root) publishCompleted() {
	for {
		select {
		case stats := <-e.completed:
			e.publishFrame(stats)
		default:
			return
		}
	}
}

func (e *Root) startFlusher() {
	e.flushCh = make(chan outputFrame, 1)
	e.completed = make(chan FrameStats, 2)
	e.freeBufCh = make(chan []byte, 2)
	e.flushDoneCh = make(chan struct{}, 1)
	e.freeBufCh <- make([]byte, 0, 64*1024)
	e.freeBufCh <- make([]byte, 0, 64*1024)

	e.flushWG.Add(1)
	go func() {
		defer e.flushWG.Done()
		for frame := range e.flushCh {
			stats := e.writeFrame(frame)
			select {
			case e.completed <- stats:
			default:
				select {
				case e.completed <- stats:
				case <-e.quitCh:
				}
			}
			if b := frame.data; cap(b) > 0 && cap(b) <= 8<<20 {
				select {
				case e.freeBufCh <- b[:0]:
				default:
				}
			}
			if e.flushInFlight.Add(-1) == 0 {
				select {
				case e.flushDoneCh <- struct{}{}:
				default:
				}
			}
		}
	}()
}

func (e *Root) restoreTerm() {
	if !e.termRestored.CompareAndSwap(false, true) {
		return
	}
	e.rawEntered.Store(false)
	if e.abandoned.Load() {
		waitBounded(defaultFlushGrace, func() { _ = e.term.Restore() })
		return
	}
	_ = e.term.Restore()
}

func (e *Root) stopWorkersAndUnmount(afterPanic bool) {
	e.cancel()
	e.workerMu.Lock()
	e.workersClosed = true
	e.workerMu.Unlock()
	waitBounded(defaultWorkerGrace, e.workerWG.Wait)
	unmount := e.reconciler.Unmount
	if afterPanic {
		unmount = func() {
			defer func() { _ = recover() }()
			e.reconciler.Unmount()
		}
	}
	waitBounded(defaultUnmountGrace, unmount)
}

func (e *Root) abortStart() {
	e.shuttingDown.Store(true)
	e.cancelQueuedCtrlRequests()
	e.mu.Lock()
	e.tornDown = true
	e.mu.Unlock()
	e.forceQuit()
	e.stopInput()
	e.stopWorkersAndUnmount(false)
	_ = e.term.Close()
	e.runDoneOnce.Do(func() { close(e.runDone) })
}

func (e *Root) drainPendingQueries() {
	if e.queryPendingCount.Swap(0) <= 0 || e.abandoned.Load() || e.inputDone == nil {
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

func (e *Root) teardown(afterPanic bool) {
	e.shuttingDown.Store(true)
	e.cancelQueuedCtrlRequests()
	e.mu.Lock()
	e.tornDown = true
	e.mu.Unlock()
	if e.flushCh != nil {
		close(e.flushCh)
		// A frame write that never returns (stalled PTY, SSH or pipe) must not
		// keep shutdown from restoring the terminal.
		if !waitBounded(defaultFlushGrace, e.flushWG.Wait) {
			e.abandoned.Store(true)
		}
		e.flushCh = nil
		if !afterPanic {
			e.publishCompleted()
		}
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
	if !e.abandoned.Load() && !e.terminalReleased.Load() {
		e.setMouseShape(MouseShapeAuto)
		if e.lockTermWrite() {
			_ = e.renderer.clearGraphics(e.term)
			e.resetWindowOverridesLocked()
			e.termWriteMu.Unlock()
		}
	}
	e.cancel()
	e.restoreTerm()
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
// abandoned, or when shutdown has waited flushGrace behind a frame write that
// never returns, so a stalled terminal cannot wedge the render loop.
func (e *Root) lockTermWrite() bool {
	if e.abandoned.Load() {
		return false
	}
	var quitAt time.Time
	for !e.termWriteMu.TryLock() {
		if e.abandoned.Load() {
			return false
		}
		select {
		case <-e.quitCh:
			if quitAt.IsZero() {
				quitAt = time.Now()
			} else if time.Since(quitAt) >= defaultFlushGrace {
				return false
			}
		default:
		}
		time.Sleep(200 * time.Microsecond)
	}
	if e.abandoned.Load() {
		e.termWriteMu.Unlock()
		return false
	}
	return true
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
			_ = e.term.Close()
			if e.termRestored.CompareAndSwap(false, true) {
				e.rawEntered.Store(false)
				_ = e.term.Restore()
			}
		}()
	})
}

type frameWork struct {
	committed bool
	rec       renderStats
	layout    layoutStats
	layoutDur time.Duration
}

func (e *Root) reconcile() bool {
	if e.drainFocus() {
		e.work.committed = true
	}
	slice := e.opts.TimeSlice
	if e.flushing {
		slice = 0
	}
	before := e.focus.Active()
	committed, _ := e.reconciler.PerformWork(slice)
	w := &e.work
	if committed {
		st := e.reconciler.LastStats()
		if !w.committed {
			w.rec = st
		} else {
			w.rec.RenderDuration += st.RenderDuration
			w.rec.CommitDuration += st.CommitDuration
			w.rec.UnitsProcessed += st.UnitsProcessed
		}
		w.committed = true
	}
	autoFocusIDs := e.host.takeAutoFocusIDs()
	if committed && (len(autoFocusIDs) > 0 || e.host.takeFocusTargetsChanged() || e.focus.needsRepair()) {
		e.focus.repair(e.host.Root, e.host.Portals, autoFocusIDs, before)
	}
	return committed
}

const maxLayoutPasses = 4

func (e *Root) layoutFrame() {
	layoutStart := time.Now()
	e.mu.Lock()
	w, h := e.width, e.height
	inline := e.renderer.Inline
	e.mu.Unlock()
	container := e.host.Root
	runLayout := func() {
		container.style.Width = Cells(w)
		container.style.Height = Cells(h)
		ls := e.reconciler.computeLayout(container, w, h)
		e.work.layout.NodesVisited += ls.NodesVisited
		e.work.layout.NodesSkipped += ls.NodesSkipped
		overlayH := h
		if inline {
			overlayH = e.fitInlineBlock(container, h)
		}
		for _, p := range e.host.Portals {
			ps := e.reconciler.computeLayout(p, w, overlayH)
			e.work.layout.NodesVisited += ps.NodesVisited
			e.work.layout.NodesSkipped += ps.NodesSkipped
		}
	}
	runLayout()
	for pass := 0; pass < maxLayoutPasses && e.reconciler.HasPendingUrgentWork(); pass++ {
		if !e.reconcile() {
			break
		}
		runLayout()
	}
	e.work.layoutDur += time.Since(layoutStart)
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
		frameInterval := time.Second / time.Duration(e.opts.TargetFPS)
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

func (e *Root) emitFrame(raw []byte, stats FrameStats, recycleRendererBuf bool) time.Duration {
	if len(raw) == 0 {
		e.mu.Lock()
		if stats.SkippedFrames > 0 {
			e.totalSkipped += uint64(stats.SkippedFrames)
		}
		stats.Frames = e.totalFrames
		stats.TotalSkipped = e.totalSkipped
		stats.FPS = e.fpsEWMA
		e.lastStats = stats
		e.mu.Unlock()
		e.reconciler.FlushPassiveEffects()
		return 0
	}
	frame := outputFrame{data: raw, stats: stats}
	var flushDur time.Duration
	if e.flushCh == nil {
		stats = e.writeFrame(frame)
		flushDur = stats.FlushDuration
		e.publishFrame(stats)
	} else {
		if recycleRendererBuf && len(raw) > 0 {
			select {
			case nextBuf := <-e.freeBufCh:
				e.renderer.out = nextBuf[:0]
			default:
				e.renderer.out = make([]byte, 0, 64*1024)
			}
		}
		e.flushInFlight.Add(1)
		select {
		case e.flushCh <- frame:
		case <-e.quitCh:
			e.flushInFlight.Add(-1)
		}
		flushDur = time.Duration(e.lastWriteDur.Load())
	}
	e.reconciler.FlushPassiveEffects()
	return flushDur
}

func (e *Root) stepFrame(dt time.Duration) (flushed bool, flushDur time.Duration) {
	if e.flushCh != nil {
		e.publishCompleted()
	}
	e.stepFrames(dt)
	e.healGraphics()
	e.reconcile()
	screenSwitched := e.syncWindows()

	e.mu.Lock()
	if e.terminalReleased.Load() {
		e.mu.Unlock()
		return false, 0
	}
	forceFull := e.forceFull || screenSwitched
	needFrame := e.needFrame
	e.forceFull, e.needFrame = false, false
	th := e.theme
	userRenderMode := e.hasUserRenderMode
	var above []string
	if len(e.abovePending) > 0 {
		above = slices.Clone(e.abovePending)
		e.abovePending = e.abovePending[:0]
	}
	var hl *Rect
	e.mu.Unlock()

	if len(above) > 0 {
		e.renderer.queueAboveLines(above)
		needFrame = true
	}

	if !e.work.committed && !forceFull && !needFrame {
		return false, 0
	}

	committed := e.work.committed
	e.layoutFrame()

	recDur := e.work.rec.RenderDuration + e.work.rec.CommitDuration
	layoutDur := e.work.layoutDur
	layoutVisited := e.work.layout.NodesVisited
	e.work = frameWork{}
	container := e.host.Root
	portals := e.host.Portals

	if forceFull {
		e.renderer.Back.externalDirty = true
	}
	e.renderer.Back.Caps = e.Capabilities()

	baseBG, baseFG := themeBaseColors(th, e.renderer.Inline)

	if e.opts.DebugHighlight && container.frame != nil && len(container.frame.damage) > 0 {
		r := container.frame.damage[0]
		hl = &r
	}

	paintStart := time.Now()
	caps := e.Capabilities()
	activeRender := th.RenderMode
	if activeRender == RenderAuto && e.opts.HasRenderMode && !userRenderMode {
		activeRender = e.opts.RenderMode
	}

	wantFullPixel := shouldUseFullPixelFrame(e.opts.Inline, activeRender, caps, container, portals)
	if wantFullPixel {
		e.mu.Lock()
		w, h := e.width, e.height
		e.mu.Unlock()
		cw, ch := fullPixelCellSize(caps, w)
		fb, paintRes := e.ensureCompositor(cw, ch).CompositeTree(container, portals, w, h, baseBG, baseFG, hl)
		mirrorBufferCells(e.renderer.Front, e.compositor.workBG)
		paintDur := time.Since(paintStart)
		diffStart := time.Now()
		e.pixelSeq++
		if e.pixelSeq == 0 {
			e.pixelSeq = 1
		}
		encoded, ok := encodeFullPixelFrame(e.pixelOut[:0], fb, w, h, caps, e.pixelSeq)
		diffDur := time.Since(diffStart)
		if ok {
			e.wasFullPixel = true
			e.pixelOut = encoded
			raw := slices.Clone(encoded)
			stats := FrameStats{
				ReconcileDuration: recDur,
				LayoutDuration:    layoutDur,
				PaintDuration:     paintDur,
				DiffDuration:      diffDur,
				CellsPainted:      paintRes.CellsPainted,
				LayoutVisited:     layoutVisited,
				SkippedFrames:     int(e.skippedFrames.Swap(0)),
			}
			return true, e.emitFrame(raw, stats, false)
		}
	} else if e.wasFullPixel {
		// Transitioning from full-frame pixel rendering to text rendering: clear any
		// terminal image surface and repaint every text cell cleanly.
		e.wasFullPixel = false
		forceFull = true
		e.renderer.Back.externalDirty = true
	}

	paintRes := paintTree(container, portals, e.renderer.Back, baseBG, baseFG, hl)
	paintDur := time.Since(paintStart)
	e.renderer.Cursor = paintRes.Cursor
	e.renderer.skipScroll = paintRes.PixelsOnly && !committed

	raw, dStats := e.renderer.diffEncode(forceFull)
	stats := FrameStats{
		ReconcileDuration: recDur,
		LayoutDuration:    layoutDur,
		PaintDuration:     paintDur,
		DiffDuration:      dStats.DiffDuration,
		CellsPainted:      paintRes.CellsPainted,
		CellsChanged:      dStats.CellsChanged,
		RowsScrolled:      dStats.RowsScrolled,
		IncrementalPaint:  paintRes.Incremental,
		LayoutVisited:     layoutVisited,
		PixelsOnlyPaint:   paintRes.PixelsOnly,
		SkippedFrames:     int(e.skippedFrames.Swap(0)),
	}
	return len(raw) > 0, e.emitFrame(raw, stats, true)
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

func (e *Root) handleResume() {
	e.mu.Lock()
	e.forceFull = true
	inline := e.renderer.Inline
	resumeSubs := e.resumeSubs.clone()
	e.mu.Unlock()

	if inline {
		e.renderer.resetInline()
	}
	e.acknowledgeResume()
	e.host.Root.markDirty()
	for _, fn := range resumeSubs {
		fn()
	}
	e.scheduleRootRefresh()
}

func (e *Root) dispatchFiltered(ev Event) {
	origResumed := false
	if rs, ok := ev.(ResizeEvent); ok && rs.Resumed {
		origResumed = true
	}
	ev = e.filterEvent(ev)
	if ev == nil {
		if origResumed {
			e.handleResume()
		}
		return
	}
	if origResumed {
		if rs, ok := ev.(ResizeEvent); ok && rs.Width > 0 && rs.Height > 0 {
			rs.Resumed = true
			ev = rs
		} else {
			e.handleResume()
			if rs, ok := ev.(ResizeEvent); ok {
				rs.Resumed = false
				ev = rs
			}
		}
	}
	if e.opts.EventFilter != nil && e.loopActive.Load() {
		if ke, ok := ev.(KeyEvent); ok && !ke.Release && ke.Matches("ctrl+c") {
			now := time.Now()
			if now.Sub(e.lastFilteredCtrlC) < 400*time.Millisecond {
				e.interrupted.Store(true)
				e.forceQuit()
				e.armEmergencyExit()
				return
			}
			e.lastFilteredCtrlC = now
		}
	}
	e.handleEvent(ev)
}

func (e *Root) injectEvent(ev Event) {
	e.reconciler.RunWithUrgentLane(func() {
		e.flushDiscreteUpdates()
		e.dispatchFiltered(ev)
	})
}

func (e *Root) flushSync() {
	if e.flushing {
		return
	}
	e.flushing = true
	defer func() { e.flushing = false }()
	for range 16 {
		var dt time.Duration
		if e.hasFrameSubs.Load() && e.clock != nil {
			now := e.clock.Now()
			e.mu.Lock()
			if !e.lastHeadlessFrame.IsZero() && now.After(e.lastHeadlessFrame) {
				dt = now.Sub(e.lastHeadlessFrame)
			}
			e.lastHeadlessFrame = now
			e.mu.Unlock()
		}
		_, _ = e.stepFrame(dt)
		if !e.reconciler.HasPendingWork() {
			break
		}
	}
}

func (e *Root) inputLoop() {
	defer close(e.inputDone)
	parser := inputParser{
		expectCursorPos:   e.expectingCursorPosition,
		cursorPosInFlight: e.cursorPosPending,
	}
	readCh := make(chan []byte, 32)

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
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				select {
				case readCh <- chunk:
				case <-e.inputStopCh:
					return
				}
			}
			if err != nil {
				if errors.Is(err, errInputSignaled) {
					e.interrupted.Store(true)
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
		if ke, ok := ev.(KeyEvent); ok && !ke.Release && ke.Matches("ctrl+c") {
			now := time.Now()
			loopStalled := stalled || e.isLoopStalled(now)
			if e.opts.EventFilter == nil || loopStalled {
				if now.Sub(lastCtrlC) < 400*time.Millisecond {
					e.interrupted.Store(true)
					e.forceQuit()
					e.armEmergencyExit()
					return
				}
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

	for {
		select {
		case <-e.inputStopCh:
			if escTimer != nil {
				escTimer.Stop()
			}
			return

		case rs := <-e.term.ResizeCh():
			push(rs)

		case chunk, ok := <-readCh:
			if escTimer != nil {
				escTimer.Stop()
				escCh = nil
			}
			if !ok {
				if parser.hasPendingEscape() {
					for _, ev := range parser.feed(nil, true) {
						push(ev)
					}
				}
				e.forceQuit()
				return
			}
			events := parser.feed(chunk, false)
			for _, ev := range events {
				push(ev)
			}
			if parser.hasPendingEscape() {
				escTimer = time.NewTimer(25 * time.Millisecond)
				escCh = escTimer.C
			}

		case <-escCh:
			escCh = nil
			events := parser.feed(nil, true)
			for _, ev := range events {
				push(ev)
			}
		}
	}
}

func (e *Root) processQueuedEvents(budget time.Duration) (urgent bool) {
	if e.events.pending() == 0 {
		return false
	}
	var deadline time.Time
	if budget > 0 {
		deadline = time.Now().Add(budget)
	}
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
			if budget > 0 && e.events.pending() > 0 && !time.Now().Before(deadline) {
				e.events.signal()
				return
			}
		}
	})
	return urgent
}

func (e *Root) processEvents(batch []Event) {
	if len(batch) == 0 {
		return
	}
	e.reconciler.RunWithUrgentLane(func() {
		for _, ev := range batch {
			e.flushDiscreteUpdates()
			e.dispatchFiltered(ev)
		}
	})
}

func (e *Root) acknowledgeResume() {
	e.resetTickAfterExec.Store(true)
	gate, ok := e.term.(outputGate)
	if !ok {
		return
	}
	e.waitFlusherIdle()
	gate.ResumeOutput()
}

func (e *Root) runActiveProbe() []Event {
	base := e.Capabilities()
	seq := probeSequence(base)
	if seq == "" {
		return nil
	}
	e.probeState = newProbeState(base)
	e.termWriteMu.Lock()
	_, err := e.term.Write([]byte(seq))
	e.termWriteMu.Unlock()
	if err != nil {
		return nil
	}

	timeout := e.opts.ProbeTimeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var deferred []Event
	for {
		select {
		case <-e.quitCh:
			e.applyProbedCapabilities(e.probeState.finalize(), false)
			return deferred
		case <-timer.C:
			e.applyProbedCapabilities(e.probeState.finalize(), false)
			return deferred
		case <-e.events.ready:
			finished := false
			for _, ev := range e.events.drain() {
				if finished {
					deferred = append(deferred, ev)
					continue
				}
				consumed, done := e.probeState.applyEvent(ev)
				if !consumed {
					deferred = append(deferred, ev)
				}
				finished = done
			}
			if finished {
				e.applyProbedCapabilities(e.probeState.finalize(), false)
				return deferred
			}
		}
	}
}

func (e *Root) autoThemeFor(isDark bool) Theme {
	if isDark {
		if e.opts.DarkTheme.initialized {
			return e.opts.DarkTheme
		}
		return DefaultDarkTheme()
	}
	if e.opts.LightTheme.initialized {
		return e.opts.LightTheme
	}
	return DefaultLightTheme()
}

func (e *Root) applyProbedCapabilities(caps Capabilities, scheduleRefresh bool) {
	if e.opts.HasCaps {
		preserved := e.opts.Caps
		if caps.HasBackground {
			preserved.HasBackground = true
			preserved.BackgroundColor = caps.BackgroundColor
			preserved.BackgroundIsDark = caps.BackgroundIsDark
		}
		caps = preserved
	}
	if e.opts.HasColorProfile {
		caps.ColorProfile = e.opts.ColorProfile
	}
	sanitizePlainCapabilities(&caps)
	e.mu.Lock()
	prevCaps := e.caps
	e.caps = caps
	autoTheme := e.opts.AutoTheme && !e.manualTheme
	e.mu.Unlock()

	if applier, ok := e.term.(CapabilityApplier); ok && e.lockTermWrite() {
		applier.ApplyCapabilities(caps)
		e.termWriteMu.Unlock()
	}

	e.renderer.SyncOutput = e.opts.SyncOutput && caps.SyncOutput
	e.renderer.SyncHold = caps.SyncHold
	profileChanged := e.renderer.Profile != caps.ColorProfile
	if profileChanged {
		e.renderer.Profile = caps.ColorProfile
	}

	themeChanged := false
	if autoTheme && caps.HasBackground {
		base := e.autoThemeFor(caps.BackgroundIsDark)
		e.mu.Lock()
		if !e.manualTheme {
			desired := e.applyThemeAdjustmentsLocked(base)
			if desired != e.theme || base != e.themeBase {
				e.themeBase = base
				e.theme = desired
				e.forceFull = true
				themeChanged = true
			}
		}
		e.mu.Unlock()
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
	if e.hasFrameSubs.Load() || e.reconciler.HasPendingWork() || e.events.pending() > 0 || e.work.committed {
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
		if stopped.Load() || c.engine.baseCtx.Err() != nil {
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
	q.signal()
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
	q.signal()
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

func (q *eventQueue) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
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
	select {
	case q.space <- struct{}{}:
	default:
	}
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
		select {
		case q.space <- struct{}{}:
		default:
		}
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
