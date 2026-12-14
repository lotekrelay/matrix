package matrix

import (
	"bytes"
	"context"
	"io"
	"runtime"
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
	if e.writeErr != nil {
		return e.writeErr
	}
	if e.interrupted.Load() {
		return ErrInterrupted
	}
	return nil
}

func (e *Root) run() error {
	defer e.runDoneOnce.Do(func() { close(e.runDone) })
	select {
	case <-e.quitCh:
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

	if gate, ok := e.term.(OutputGate); ok {
		gate.GateOutputOnSuspend()
	}
	if err := e.term.EnterRaw(); err != nil {
		e.abortStart()
		return err
	}
	defer func() {
		_ = e.term.Restore()
	}()
	if e.opts.Title != "" {
		_ = e.term.SetTitle(e.opts.Title)
	}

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
	go e.inputLoop()

	// 2. Active DA1-fenced startup capability probing (preserves user input typed during probe).
	var earlyEvents []inputEvent
	if !e.opts.DisableProbe {
		earlyEvents = e.runActiveProbe()
	}
	e.probeDone.Store(true)

	// 3. Optional terminal-anchored pixel overlay (X11 child, Win32 console, or macOS terminal).
	e.openNativeSurfaceIfConfigured()

	// 4. Dedicated 1-slot pipelined terminal flusher for exact PTY backpressure.
	e.startFlusher()

	// 4. Off-UI passive effect runner goroutine (UseEffect never blocks paint).
	e.workerWG.Add(1)
	go func() {
		defer e.workerWG.Done()
		for {
			select {
			case <-e.quitCh:
				return
			case <-e.effectCh:
				e.reconciler.FlushPassiveEffects()
			}
		}
	}()

	// Initial synchronous paint so the screen appears immediately with probed capabilities/theme.
	e.step(0)

	if len(earlyEvents) > 0 {
		e.processEvents(earlyEvents)
		e.step(0)
	}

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

	backgroundCommitted := false
	stepIfReady := func() {
		e.processQueuedEvents(frameInterval)
		if !e.hasPendingActivity() || e.frameBackpressured() {
			return
		}
		now := time.Now()
		if wait := frameInterval - now.Sub(lastTick); wait > 0 {
			if ticker == nil {
				pace(wait)
			}
			return
		}
		if flushed, flushDur := e.stepFrame(now.Sub(lastTick)); flushed {
			lastFrameDone = time.Now()
			lastFlushDur = flushDur
			drainStaleTick()
		}
		lastTick = now
	}

	for {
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
				e.shutdown()
				return e.runResult()
			default:
			}
			if flushed, flushDur := e.stepFrame(0); flushed {
				lastFrameDone = time.Now()
				lastFlushDur = flushDur
				backgroundCommitted = true
			}
			continue
		}

		select {
		case <-e.quitCh:
			e.shutdown()
			return e.runResult()

		case req := <-e.execCh:
			stopTicker()
			err := e.runExecImmediate(req.cmd, req.fn)
			req.done <- err
			lastTick = time.Now()
			stepIfReady()

		case <-e.flushDoneCh:
			e.publishCompleted()
			lastFlushDur = time.Duration(e.lastWriteDur.Load())
			stepIfReady()

		case <-e.events.ready:
			backgroundCommitted = false
			urgent := e.processQueuedEvents(frameInterval)
			now := time.Now()
			minPace := max(frameInterval, max(lastFlushDur, time.Duration(e.lastWriteDur.Load())))
			if !e.frameBackpressured() && (urgent || lastFrameDone.IsZero() || now.Sub(lastFrameDone) >= minPace) {
				if flushed, flushDur := e.stepFrame(now.Sub(lastTick)); flushed {
					lastFrameDone = time.Now()
					lastFlushDur = flushDur
					drainStaleTick()
				}
				lastTick = now
			}

		case <-e.wakeCh:
			e.drainExecRequests()
			if !active && !e.frameBackpressured() {
				now := time.Now()
				if wait := frameInterval - now.Sub(lastTick); wait > 0 && !lastFrameDone.IsZero() {
					pace(wait)
					continue
				}
				if flushed, flushDur := e.stepFrame(0); flushed {
					lastFrameDone = time.Now()
					lastFlushDur = flushDur
					drainStaleTick()
				}
				lastTick = now
			}

		case now := <-paceCh:
			paceCh = nil
			if e.frameBackpressured() {
				e.skippedFrames.Add(1)
				continue
			}
			e.processQueuedEvents(frameInterval)
			if flushed, flushDur := e.stepFrame(now.Sub(lastTick)); flushed {
				lastFrameDone = time.Now()
				lastFlushDur = flushDur
			}
			lastTick = now

		case now := <-tickCh:
			backgroundCommitted = false
			if e.frameBackpressured() {
				e.skippedFrames.Add(1)
				continue
			}
			dt := now.Sub(lastTick)
			lastTick = now
			e.processQueuedEvents(frameInterval)
			if flushed, flushDur := e.stepFrame(dt); flushed {
				lastFrameDone = time.Now()
				lastFlushDur = flushDur
				if lastFrameDone.Sub(now) >= frameInterval {
					drainStaleTick()
				}
			}
		}
	}
}

func (e *Root) drainExecRequests() {
	for {
		select {
		case req := <-e.execCh:
			err := e.runExecImmediate(req.cmd, req.fn)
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
	start := time.Now()
	stats.BytesWritten, stats.WriteError = e.term.Write(frame.data)
	stats.FlushDuration = time.Since(start)
	e.termWriteMu.Unlock()
	e.lastWriteDur.Store(int64(stats.FlushDuration))
	if stats.WriteError == nil && stats.BytesWritten != len(frame.data) {
		stats.WriteError = io.ErrShortWrite
	}
	if stats.WriteError != nil {
		if e.writeErr == nil {
			e.writeErr = stats.WriteError
		}
		e.forceQuit()
	}
	return stats
}

func (e *Root) publishFrame(stats FrameStats) {
	e.mu.Lock()
	e.lastStats = stats
	e.mu.Unlock()
	if e.opts.OnFrameStats != nil {
		e.opts.OnFrameStats(stats)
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
			e.completed <- e.writeFrame(frame)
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

func (e *Root) abortStart() {
	e.mu.Lock()
	e.tornDown = true
	e.mu.Unlock()
	e.forceQuit()
	e.cancel()
	e.workerMu.Lock()
	e.workersClosed = true
	e.workerMu.Unlock()
	waitBounded(e.workerGrace, e.workerWG.Wait)
	waitBounded(e.unmountGrace, e.reconciler.Unmount)
	if e.nativeSurf != nil {
		_ = e.nativeSurf.Close()
		e.nativeSurf = nil
	}
	_ = e.term.Close()
	e.runDoneOnce.Do(func() { close(e.runDone) })
}

func (e *Root) shutdown() { e.teardown(false) }

func (e *Root) drainPendingQueries() {
	if !e.queryPending.Swap(false) || e.abandoned.Load() {
		return
	}
	caps := e.Capabilities()
	if caps.NoInput || !caps.Probed {
		return
	}
	e.termWriteMu.Lock()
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
		case <-timer.C:
			return
		}
	}
}

func (e *Root) teardown(afterPanic bool) {
	e.mu.Lock()
	e.tornDown = true
	e.mu.Unlock()
	if e.flushCh != nil {
		close(e.flushCh)
		e.flushWG.Wait()
		e.flushCh = nil
		if !afterPanic {
			e.publishCompleted()
		}
	}
	if !afterPanic {
		e.drainPendingQueries()
	}
	if !e.abandoned.Load() {
		e.setMouseShape(MouseShapeAuto)
		e.termWriteMu.Lock()
		_ = e.renderer.clearGraphics(e.term)
		e.resetWindowOverridesLocked()
		e.termWriteMu.Unlock()
	}
	e.cancel()
	if !e.abandoned.Load() {
		_ = e.term.Restore()
	}

	e.workerMu.Lock()
	e.workersClosed = true
	e.workerMu.Unlock()
	waitBounded(e.workerGrace, e.workerWG.Wait)
	unmount := e.reconciler.Unmount
	if afterPanic {
		unmount = func() {
			defer func() { _ = recover() }()
			e.reconciler.Unmount()
		}
	}
	waitBounded(e.unmountGrace, unmount)
	if e.nativeSurf != nil {
		_ = e.nativeSurf.Close()
		e.nativeSurf = nil
	}
	if afterPanic {
		return
	}
	_ = e.term.Close()
}

func waitBounded(grace time.Duration, fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
	}
}

func (e *Root) armEmergencyExit() {
	e.emergencyOnce.Do(func() {
		go func() {
			timer := time.NewTimer(e.emergencyGrace)
			defer timer.Stop()
			select {
			case <-e.runDone:
				return
			case <-timer.C:
			}
			e.abandoned.Store(true)
			_ = e.term.Close()
			_ = e.term.Restore()
		}()
	})
}

func (e *Root) step(dt time.Duration) {
	_, _ = e.stepFrame(dt)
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
			w.rec.FibersBailed += st.FibersBailed
			w.rec.Lanes |= st.Lanes
			w.rec.SlowComponents = append(w.rec.SlowComponents, st.SlowComponents...)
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
	rows := 0
	for _, ch := range container.children {
		if bottom := ch.rect.Y + ch.rect.H; bottom > rows {
			rows = bottom
		}
	}
	rows = max(1, min(rows, maxRows))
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
		if !e.loopActive.Load() {
			e.reconciler.FlushPassiveEffects()
		}
	}
}

func (e *Root) stepFrames(dt time.Duration) {
	if dt <= 0 || !e.hasFrameSubs.Load() {
		return
	}
	e.mu.Lock()
	if len(e.frameSubs) == 0 {
		e.frameClockActive = false
		e.mu.Unlock()
		return
	}
	first := !e.frameClockActive
	e.frameClockActive = true
	e.frameSubSnap = append(e.frameSubSnap[:0], e.frameSubs...)
	e.mu.Unlock()

	if first {
		frameInterval := time.Second / time.Duration(e.opts.TargetFPS)
		if dt > frameInterval {
			dt = frameInterval
		}
	}
	for _, sub := range e.frameSubSnap {
		sub.fn(dt)
	}
	clear(e.frameSubSnap)
	e.frameSubSnap = e.frameSubSnap[:0]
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
	if e.terminalReleased {
		e.mu.Unlock()
		return false, 0
	}
	forceFull := e.forceFull || screenSwitched
	needFrame := e.needFrame
	e.forceFull, e.needFrame = false, false
	th := e.theme
	var above []string
	if len(e.abovePending) > 0 {
		above = slices.Clone(e.abovePending)
		e.abovePending = e.abovePending[:0]
	}
	hl := e.debugHighlight
	e.mu.Unlock()

	if len(above) > 0 {
		e.renderer.queueAboveLines(above)
		needFrame = true
	}

	if !e.work.committed && !forceFull && !needFrame {
		return false, 0
	}

	committed := e.work.committed
	if committed || forceFull || needFrame {
		e.layoutFrame()
	}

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

	baseBG := DefaultColor
	baseFG := DefaultColor
	if th.initialized {
		if th.FG.IsSet() {
			baseFG = th.FG
		}
		if th.BG.IsSet() && !e.renderer.Inline {
			baseBG = th.BG
		}
	}

	if e.opts.DebugHighlight && container.frame != nil && len(container.frame.damage) > 0 {
		r := container.frame.damage[0]
		hl = &r
	}

	paintStart := time.Now()
	caps := e.Capabilities()
	activeRender := th.Render
	if activeRender == RenderAuto && e.opts.HasRenderMode {
		activeRender = e.opts.RenderMode
	}

	if e.nativeSurf != nil && activeRender == RenderText {
		_ = e.nativeSurf.Close()
		e.nativeSurf = nil
		forceFull = true
	}

	if e.nativeSurf != nil {
		e.mu.Lock()
		w, h := e.width, e.height
		e.mu.Unlock()
		fb, paintRes := e.compositor.CompositeTree(container, portals, w, h, baseBG, baseFG, hl)
		mirrorBufferCells(e.renderer.Front, e.compositor.workBG)
		paintDur := time.Since(paintStart)
		flushStart := time.Now()
		wErr := e.nativeSurf.Present(fb)
		presentDur := time.Since(flushStart)
		nBytes := 0
		if fb != nil {
			nBytes = len(fb.Pix)
		}
		stats := FrameStats{
			ReconcileDuration: recDur,
			LayoutDuration:    layoutDur,
			PaintDuration:     paintDur,
			FlushDuration:     presentDur,
			BytesWritten:      nBytes,
			CellsPainted:      paintRes.CellsPainted,
			LayoutVisited:     layoutVisited,
			WriteError:        wErr,
			SkippedFrames:     int(e.skippedFrames.Swap(0)),
		}
		e.publishFrame(stats)
		if !e.loopActive.Load() {
			e.reconciler.FlushPassiveEffects()
		} else if committed {
			select {
			case e.effectCh <- struct{}{}:
			default:
			}
		}
		return true, presentDur
	}

	wantFullPixel := shouldUseFullPixelFrame(e.opts.Inline, activeRender, caps, container, portals)
	if wantFullPixel {
		e.mu.Lock()
		w, h := e.width, e.height
		e.mu.Unlock()
		cw, ch := fullPixelCellSize(caps, w)
		if e.compositor == nil {
			e.compositor = newPixelCompositor(cw, ch)
		} else {
			e.compositor.SetCellSize(cw, ch)
		}
		fb, paintRes := e.compositor.CompositeTree(container, portals, w, h, baseBG, baseFG, hl)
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
			frame := outputFrame{data: raw, stats: stats}
			if e.flushCh == nil {
				stats = e.writeFrame(frame)
				flushDur = stats.FlushDuration
				e.publishFrame(stats)
			} else {
				e.flushInFlight.Add(1)
				select {
				case e.flushCh <- frame:
				case <-e.quitCh:
					e.flushInFlight.Add(-1)
				}
				flushDur = time.Duration(e.lastWriteDur.Load())
			}
			if !e.loopActive.Load() {
				e.reconciler.FlushPassiveEffects()
			} else if committed {
				select {
				case e.effectCh <- struct{}{}:
				default:
				}
			}
			return true, flushDur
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
	frame := outputFrame{data: raw, stats: stats}
	if e.flushCh == nil {
		stats = e.writeFrame(frame)
		flushDur = stats.FlushDuration
		e.publishFrame(stats)
	} else {
		if len(raw) > 0 {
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

	if !e.loopActive.Load() {
		e.reconciler.FlushPassiveEffects()
	} else if committed {
		select {
		case e.effectCh <- struct{}{}:
		default:
		}
	}
	return true, flushDur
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

func (e *Root) injectEvent(ev inputEvent) {
	e.reconciler.RunWithUrgentLane(func() {
		e.flushDiscreteUpdates()
		e.handleEvent(ev)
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
		e.step(dt)
		if !e.reconciler.HasPendingWork() {
			break
		}
	}
}

func (e *Root) inputLoop() {
	var parser inputParser
	readCh := make(chan []byte, 32)

	go func() {
		defer close(readCh)
		buf := make([]byte, 4096)
		for {
			select {
			case <-e.quitCh:
				return
			default:
			}
			n, err := e.term.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				select {
				case readCh <- chunk:
				case <-e.quitCh:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	var escTimer *time.Timer
	var escCh <-chan time.Time
	var lastCtrlC time.Time
	stalled := false

	push := func(ev inputEvent) {
		if ge, ok := ev.(kittyGraphicsEvent); ok && ge.ID > 0 && isKittyStoreImageID(uint32(ge.ID)) {
			e.queueGraphicsReply(ge)
			return
		}
		if ke, ok := ev.(KeyEvent); ok && !ke.Release && ke.Matches("ctrl+c") {
			now := time.Now()
			if now.Sub(lastCtrlC) < 400*time.Millisecond {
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
		patience := e.inputStallPatience
		if stalled {
			patience = 0
		}
		stalled = !e.events.offer(ev, e.quitCh, patience)
	}

	for {
		select {
		case <-e.quitCh:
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
			e.handleEvent(ev)
			if budget > 0 && e.events.pending() > 0 && !time.Now().Before(deadline) {
				e.events.signal()
				return
			}
		}
	})
	return urgent
}

func (e *Root) processEvents(batch []inputEvent) bool {
	if len(batch) == 0 {
		return false
	}
	urgent := false
	for _, ev := range batch {
		if !isMotion(ev) {
			urgent = true
			break
		}
	}
	e.reconciler.RunWithUrgentLane(func() {
		for _, ev := range batch {
			e.flushDiscreteUpdates()
			e.handleEvent(ev)
		}
	})
	return urgent
}

func (e *Root) acknowledgeResume() {
	gate, ok := e.term.(OutputGate)
	if !ok {
		return
	}
	e.waitFlusherIdle()
	gate.ResumeOutput()
}

func (e *Root) runActiveProbe() []inputEvent {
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

	var deferred []inputEvent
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
	e.mu.Lock()
	prevCaps := e.caps
	e.caps = caps
	autoTheme := e.opts.AutoTheme && !e.manualTheme
	curTheme := e.theme
	e.mu.Unlock()

	if applier, ok := e.term.(CapabilityApplier); ok {
		e.termWriteMu.Lock()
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
		desired := e.autoThemeFor(caps.BackgroundIsDark)
		if desired != curTheme {
			e.mu.Lock()
			if !e.manualTheme {
				e.theme = desired
				e.forceFull = true
				themeChanged = true
			}
			e.mu.Unlock()
		}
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
				fn()
			}
		}
	})
	return func() { cancel() }
}

type eventQueue struct {
	mu     sync.Mutex
	items  []inputEvent
	head   int
	weight int
	limit  int
	taken  uint64
	count  atomic.Int32
	ready  chan struct{}
	space  chan struct{}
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

func eventWeight(ev inputEvent) int {
	if pe, ok := ev.(PasteEvent); ok {
		return eventBaseWeight + len(pe.Text)
	}
	return eventBaseWeight
}

func (q *eventQueue) push(ev inputEvent) {
	q.mu.Lock()
	q.appendLocked(ev)
	q.mu.Unlock()
	q.signal()
}

func (q *eventQueue) offer(ev inputEvent, stop <-chan struct{}, patience time.Duration) bool {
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

func (q *eventQueue) coalescesLocked(ev inputEvent) bool {
	n := len(q.items)
	return n > q.head && coalesces(q.items[n-1], ev)
}

func (q *eventQueue) appendLocked(ev inputEvent) {
	if n := len(q.items); q.coalescesLocked(ev) {
		if rs, ok := ev.(ResizeEvent); ok {
			if prev, ok := q.items[n-1].(ResizeEvent); ok && prev.Resumed {
				rs.Resumed = true
				ev = rs
			}
		}
		q.weight += eventWeight(ev) - eventWeight(q.items[n-1])
		q.items[n-1] = ev
		return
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

func (q *eventQueue) pop() (inputEvent, bool) {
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
		if cap(q.items) > eventQueueKeepCap {
			q.items = nil
		}
	} else if q.head >= eventQueueCompactMin && q.head*2 >= len(q.items) {
		q.compactLocked()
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
		fresh := make([]inputEvent, live, max(2*live, eventQueueCompactMin))
		copy(fresh, q.items[q.head:])
		q.items = fresh
	} else {
		copy(q.items, q.items[q.head:])
		clear(q.items[live:])
		q.items = q.items[:live]
	}
	q.head = 0
}

func (q *eventQueue) drain() []inputEvent {
	q.mu.Lock()
	var batch []inputEvent
	if q.head < len(q.items) {
		batch = append(batch, q.items[q.head:]...)
		clear(q.items)
		q.items = q.items[:0]
		q.head = 0
		q.weight = 0
		q.count.Store(0)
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

func coalesces(prev, next inputEvent) bool {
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

func isMotion(ev inputEvent) bool {
	mm, ok := ev.(MouseEvent)
	return ok && (mm.Action == MouseMove || mm.Action == MouseDrag)
}
