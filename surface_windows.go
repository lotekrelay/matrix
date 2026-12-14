//go:build windows

package matrix

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	winKernel32          = syscall.NewLazyDLL("kernel32.dll")
	winUser32            = syscall.NewLazyDLL("user32.dll")
	winGdi32             = syscall.NewLazyDLL("gdi32.dll")
	procGetConsoleWindow = winKernel32.NewProc("GetConsoleWindow")
	procGetModuleHandleW = winKernel32.NewProc("GetModuleHandleW")
	procRegisterClassExW = winUser32.NewProc("RegisterClassExW")
	procCreateWindowExW  = winUser32.NewProc("CreateWindowExW")
	procDestroyWindow    = winUser32.NewProc("DestroyWindow")
	procShowWindow       = winUser32.NewProc("ShowWindow")
	procSetWindowPos     = winUser32.NewProc("SetWindowPos")
	procGetClientRect    = winUser32.NewProc("GetClientRect")
	procClientToScreen   = winUser32.NewProc("ClientToScreen")
	procGetDC            = winUser32.NewProc("GetDC")
	procReleaseDC        = winUser32.NewProc("ReleaseDC")
	procGetMessageW      = winUser32.NewProc("GetMessageW")
	procTranslateMessage = winUser32.NewProc("TranslateMessage")
	procDispatchMessageW = winUser32.NewProc("DispatchMessageW")
	procPostMessageW     = winUser32.NewProc("PostMessageW")
	procDefWindowProcW   = winUser32.NewProc("DefWindowProcW")
	procIsWindowVisible  = winUser32.NewProc("IsWindowVisible")
	procStretchDIBits    = winGdi32.NewProc("StretchDIBits")
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type winPoint struct{ X, Y int32 }
type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}
type winWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}
type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type win32Overlay struct {
	mu     sync.Mutex
	hwnd   uintptr
	owner  uintptr
	width  int
	height int
	closed atomic.Bool
	events chan inputEvent
	bgra   []byte
}

var (
	winClassOnce sync.Once
	winWndProcCB uintptr
)

// openNativeSurface attaches a click-through borderless overlay strictly locked to
// the host console HWND (GetConsoleWindow). Never opens a standalone window, and
// declines Windows Terminal sessions (which use in-terminal pixels natively).
func openNativeSurface(_ nativeOverlayConfig, getenv func(string) string) (nativeSurface, error) {
	if getenv != nil && getenv("WT_SESSION") != "" {
		return nil, errNativeOverlayUnsupported
	}
	owner, _, _ := procGetConsoleWindow.Call()
	if owner == 0 {
		return nil, errNativeOverlayUnsupported
	}
	_, _, rw, rh, ok := winClientScreenRect(owner)
	if !ok || rw <= 0 || rh <= 0 {
		return nil, errNativeOverlayUnsupported
	}

	ws := &win32Overlay{
		owner:  owner,
		width:  int(rw),
		height: int(rh),
		events: make(chan inputEvent, 64),
	}

	ready := make(chan error, 1)
	go ws.runOverlayThread(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	go ws.trackOwnerLoop()
	return ws, nil
}

func (ws *win32Overlay) runOverlayThread(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hinst, _, _ := procGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("MatrixTerminalOverlay")

	winClassOnce.Do(func() {
		winWndProcCB = syscall.NewCallback(win32DefProc)
		wc := winWndClassEx{
			Size:      uint32(unsafe.Sizeof(winWndClassEx{})),
			WndProc:   winWndProcCB,
			Instance:  hinst,
			ClassName: className,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	})

	x, y, w, h, ok := winClientScreenRect(ws.owner)
	if !ok {
		ready <- errNativeOverlayUnsupported
		return
	}
	// Borderless, click-through, non-activating overlay owned by the terminal HWND.
	const style = 0x80000000 | 0x10000000                // WS_POPUP | WS_VISIBLE
	const exStyle = 0x00000080 | 0x08000000 | 0x00000020 // WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE | WS_EX_TRANSPARENT

	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		0,
		style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		ws.owner, 0, hinst, 0,
	)
	if hwnd == 0 {
		ready <- errors.New("matrix: CreateWindowExW failed: " + err.Error())
		return
	}
	ws.mu.Lock()
	ws.hwnd = hwnd
	ws.width, ws.height = int(w), int(h)
	ws.mu.Unlock()
	_, _, _ = procShowWindow.Call(hwnd, 4) // SW_SHOWNOACTIVATE
	ready <- nil

	var msg winMsg
	for !ws.closed.Load() {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func win32DefProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func winClientScreenRect(hwnd uintptr) (x, y, w, h int32, ok bool) {
	var rc winRect
	r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	if r == 0 || rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return 0, 0, 0, 0, false
	}
	pt := winPoint{X: rc.Left, Y: rc.Top}
	r, _, _ = procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	if r == 0 {
		return 0, 0, 0, 0, false
	}
	return pt.X, pt.Y, rc.Right - rc.Left, rc.Bottom - rc.Top, true
}

func (ws *win32Overlay) trackOwnerLoop() {
	ticker := time.NewTicker(16 * time.Millisecond)
	defer ticker.Stop()
	var lastX, lastY, lastW, lastH int32
	for !ws.closed.Load() {
		<-ticker.C
		if ws.owner == 0 || ws.hwnd == 0 {
			continue
		}
		vis, _, _ := procIsWindowVisible.Call(ws.owner)
		if vis == 0 {
			_, _, _ = procShowWindow.Call(ws.hwnd, 0)
			continue
		}
		x, y, w, h, ok := winClientScreenRect(ws.owner)
		if !ok {
			continue
		}
		if x != lastX || y != lastY || w != lastW || h != lastH {
			lastX, lastY, lastW, lastH = x, y, w, h
			_, _, _ = procSetWindowPos.Call(ws.hwnd, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x0010)
			ws.mu.Lock()
			changed := int(w) != ws.width || int(h) != ws.height
			ws.width, ws.height = int(w), int(h)
			ws.mu.Unlock()
			if changed {
				select {
				case ws.events <- nativePixelResizeEvent{WidthPx: int(w), HeightPx: int(h)}:
				default:
				}
			}
		}
	}
}

func (ws *win32Overlay) Present(fb *Framebuffer) error {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || ws.closed.Load() {
		return nil
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.hwnd == 0 {
		return nil
	}
	need := fb.Width * fb.Height * 4
	if cap(ws.bgra) < need {
		ws.bgra = make([]byte, need)
	}
	bgra := ws.bgra[:need]
	rgbaToBGRA(bgra, fb.Pix)

	hdc, _, _ := procGetDC.Call(ws.hwnd)
	if hdc == 0 {
		return nil
	}
	defer func() { _, _, _ = procReleaseDC.Call(ws.hwnd, hdc) }()

	bmi := winBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
		Width:       int32(fb.Width),
		Height:      -int32(fb.Height),
		Planes:      1,
		BitCount:    32,
		Compression: 0,
	}
	_, _, _ = procStretchDIBits.Call(
		hdc,
		0, 0, uintptr(ws.width), uintptr(ws.height),
		0, 0, uintptr(fb.Width), uintptr(fb.Height),
		uintptr(unsafe.Pointer(&bgra[0])),
		uintptr(unsafe.Pointer(&bmi)),
		0, 0x00CC0020,
	)
	return nil
}

func (ws *win32Overlay) Resize(w, h int) error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if w > 0 && h > 0 {
		ws.width, ws.height = w, h
	}
	return nil
}

func (ws *win32Overlay) Size() (int, int) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return ws.width, ws.height
}

func (ws *win32Overlay) Scale() int                { return 2 }
func (ws *win32Overlay) Backend() string           { return "win32-overlay" }
func (ws *win32Overlay) Events() <-chan inputEvent { return ws.events }

func (ws *win32Overlay) Close() error {
	if ws.closed.Swap(true) {
		return nil
	}
	ws.mu.Lock()
	hwnd := ws.hwnd
	ws.mu.Unlock()
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, 0x0012, 0, 0)
		_, _, _ = procDestroyWindow.Call(hwnd)
	}
	return nil
}
