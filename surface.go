package matrix

import (
	"errors"
	"os"
)

// errNativeOverlayUnsupported is returned internally when a strictly terminal-anchored
// pixel overlay cannot be attached in the current host environment.
var errNativeOverlayUnsupported = errors.New("matrix: terminal-anchored overlay unavailable in this environment")

type nativeOverlayConfig struct {
	CellW int
	CellH int
	Scale int
}

type nativePixelResizeEvent struct {
	WidthPx  int
	HeightPx int
}

func (nativePixelResizeEvent) isInputEvent() {}

// nativeSurface is implemented per OS strictly as a terminal-anchored overlay.
type nativeSurface interface {
	Present(fb *Framebuffer) error
	Resize(widthPx, heightPx int) error
	Size() (widthPx, heightPx int)
	Scale() int
	Backend() string
	Events() <-chan inputEvent
	Close() error
}

// rgbaToBGRA converts packed RGBA8888 pixels into little-endian ARGB8888/BGRA8888
// expected by X11 ZPixmap, Win32 DIB, and macOS CGImage.
func rgbaToBGRA(dst, src []byte) {
	n := min(len(dst), len(src)) &^ 3
	for i := 0; i < n; i += 4 {
		dst[i] = src[i+2]
		dst[i+1] = src[i+1]
		dst[i+2] = src[i]
		dst[i+3] = src[i+3]
	}
}

func (e *Root) openNativeSurfaceIfConfigured() {
	if e.opts.Inline {
		return
	}
	e.mu.Lock()
	caps := e.caps
	termCols, termRows := e.width, e.height
	renderMode := e.theme.Render
	if e.opts.HasRenderMode && renderMode == RenderAuto {
		renderMode = e.opts.RenderMode
	}
	e.mu.Unlock()

	// Only attempt an invisible terminal-anchored OS overlay when the developer explicitly
	// requested RenderPixels and the terminal itself has no in-terminal pixel capability.
	if renderMode != RenderPixels || caps.SupportsPixels() || caps.InVSCode || caps.InSSH {
		return
	}

	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = 10
	}
	if ch <= 0 {
		ch = 20
	}

	getenv := os.Getenv
	if e.opts.HasEnv {
		getenv = EnvLookup(e.opts.Env)
	}
	surf, err := openNativeSurface(nativeOverlayConfig{CellW: cw, CellH: ch, Scale: 1}, getenv)
	if err != nil {
		return
	}

	// Match the overlay's pixel-per-cell geometry to the host terminal grid so mouse
	// coordinates coming from the terminal align 1:1 with rendered controls.
	if sw, sh := surf.Size(); sw > 0 && sh > 0 {
		if termCols > 0 && termRows > 0 {
			if caps.CellWidthPx <= 0 {
				cw = max(4, sw/termCols)
			}
			if caps.CellHeightPx <= 0 {
				ch = max(8, sh/termRows)
			}
		} else {
			cols := max(10, sw/cw)
			rows := max(4, sh/ch)
			e.mu.Lock()
			e.width, e.height = cols, rows
			e.mu.Unlock()
		}
	}

	physScale := max(1, surf.Scale())
	e.compositor = newPixelCompositor(cw*physScale, ch*physScale)
	e.nativeSurf = surf

	evCh := surf.Events()
	go func() {
		for {
			select {
			case <-e.quitCh:
				return
			case ev, ok := <-evCh:
				if !ok {
					return
				}
				e.events.push(ev)
			}
		}
	}()
}

// RenderFramebuffer composites the current mounted UI tree directly into a
// HiDPI RGBA [Framebuffer] using Matrix's unified pixel renderer, regardless
// of the host terminal's display capabilities.
func (e *Root) RenderFramebuffer(cellW, cellH int) *Framebuffer {
	if e == nil {
		return nil
	}
	e.flushSync()
	e.mu.Lock()
	w, h := e.width, e.height
	th := e.theme
	e.mu.Unlock()
	if cellW <= 0 {
		cellW = 10
	}
	if cellH <= 0 {
		cellH = 20
	}
	if e.compositor == nil {
		e.compositor = newPixelCompositor(cellW, cellH)
	} else {
		e.compositor.SetCellSize(cellW, cellH)
	}
	baseBG := DefaultColor
	baseFG := DefaultColor
	if th.initialized {
		if th.FG.IsSet() {
			baseFG = th.FG
		}
		if th.BG.IsSet() {
			baseBG = th.BG
		}
	}
	fb, _ := e.compositor.CompositeTree(e.host.Root, e.host.Portals, w, h, baseBG, baseFG, nil)
	return fb
}

func shouldUseFullPixelFrame(inline bool, mode SurfaceRenderMode, caps Capabilities, root *HostNode, portals []*HostNode) bool {
	if inline || mode == RenderText || caps.KittyGraphics {
		return false
	}
	if caps.ITerm2Graphics {
		return true
	}
	if caps.Sixel && treeHasMorphSurface(root, portals) {
		return mode == RenderPixels || caps.CellHeightPx <= 0 || caps.CellHeightPx%6 != 0
	}
	return false
}

func fullPixelCellSize(caps Capabilities, cols int) (int, int) {
	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = 10
	}
	if ch <= 0 {
		ch = 20
	}
	if caps.ITerm2Graphics && cols > 0 && cols*cw <= 1100 && cw <= 12 {
		cw *= 2
		ch *= 2
	}
	return cw, ch
}

func nodeHasMorphSurface(n *HostNode) bool {
	if n == nil {
		return false
	}
	if n.style.Morph {
		return true
	}
	for _, c := range n.children {
		if nodeHasMorphSurface(c) {
			return true
		}
	}
	return false
}

func treeHasMorphSurface(root *HostNode, portals []*HostNode) bool {
	if nodeHasMorphSurface(root) {
		return true
	}
	for _, p := range portals {
		if nodeHasMorphSurface(p) {
			return true
		}
	}
	return false
}

func mirrorBufferCells(dst, src *Buffer) {
	if dst == nil || src == nil || src.Width <= 0 || src.Height <= 0 {
		return
	}
	if dst.Width != src.Width || dst.Height != src.Height {
		dst.Resize(src.Width, src.Height)
	}
	copy(dst.Cells, src.Cells)
}
