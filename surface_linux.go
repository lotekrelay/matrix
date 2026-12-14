//go:build linux

package matrix

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// openNativeSurface attaches a lockstep X11 child-window pixel layer directly inside
// the host terminal's XID ($WINDOWID). On Wayland (where cross-client window anchoring
// is forbidden by the protocol) or when $WINDOWID is unavailable, it returns
// errNativeOverlayUnsupported rather than spawning a standalone desktop window.
func openNativeSurface(cfg nativeOverlayConfig, getenv func(string) string) (nativeSurface, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	disp := getenv("DISPLAY")
	termXID := parseTerminalWindowID(getenv("WINDOWID"))
	if disp == "" || termXID == 0 {
		return nil, errNativeOverlayUnsupported
	}
	cellW, cellH := cfg.CellW, cfg.CellH
	if cellW <= 0 {
		cellW = 10
	}
	if cellH <= 0 {
		cellH = 20
	}
	return openX11ChildOverlay(disp, termXID, cellW, cellH, getenv)
}

type x11ChildOverlay struct {
	mu          sync.Mutex
	conn        net.Conn
	closed      atomic.Bool
	events      chan inputEvent
	width       int
	height      int
	cellW       int
	cellH       int
	ridBase     uint32
	ridNext     uint32
	rootVisual  uint32
	rootDepth   uint8
	parentWin   uint32
	winID       uint32
	gcID        uint32
	bgraScratch []byte
}

func openX11ChildOverlay(disp string, termXID uint32, cellW, cellH int, getenv func(string) string) (nativeSurface, error) {
	dispNum := parseX11DisplayNum(disp)
	sock := fmt.Sprintf("/tmp/.X11-unix/X%d", dispNum)
	conn, err := net.DialTimeout("unix", sock, 300*time.Millisecond)
	if err != nil {
		return nil, err
	}

	authName, authData := readXAuthority(dispNum, getenv)
	setup, err := x11ConnectSetup(conn, authName, authData)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	xs := &x11ChildOverlay{
		conn:       conn,
		events:     make(chan inputEvent, 64),
		cellW:      cellW,
		cellH:      cellH,
		ridBase:    setup.ridBase,
		rootVisual: setup.rootVisual,
		rootDepth:  setup.rootDepth,
		parentWin:  termXID,
	}

	gw, gh, err := xs.getGeometry(termXID)
	if err != nil || gw <= 0 || gh <= 0 {
		_ = xs.Close()
		return nil, errNativeOverlayUnsupported
	}
	xs.width, xs.height = gw, gh

	xs.winID = xs.allocXID()
	xs.gcID = xs.allocXID()
	if err := xs.createChildWindow(xs.winID, termXID, gw, gh); err != nil {
		_ = xs.Close()
		return nil, err
	}
	if err := xs.createGC(xs.gcID, xs.winID); err != nil {
		_ = xs.Close()
		return nil, err
	}
	// Watch the parent terminal for ConfigureNotify so our child surface tracks resizes.
	_ = xs.selectParentResize(termXID)
	if err := xs.mapWindow(xs.winID); err != nil {
		_ = xs.Close()
		return nil, err
	}

	go xs.readLoop()
	return xs, nil
}

type x11SetupInfo struct {
	ridBase    uint32
	rootVisual uint32
	rootDepth  uint8
}

func parseX11DisplayNum(disp string) int {
	if idx := strings.LastIndexByte(disp, ':'); idx >= 0 {
		s := disp[idx+1:]
		if dot := strings.IndexByte(s, '.'); dot >= 0 {
			s = s[:dot]
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			return n
		}
	}
	return 0
}

func parseTerminalWindowID(s string) uint32 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseUint(s, 0, 32)
	if err != nil {
		return 0
	}
	return uint32(v)
}

func readXAuthority(dispNum int, getenv func(string) string) (string, []byte) {
	path := getenv("XAUTHORITY")
	if path == "" {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, ".Xauthority")
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil
	}
	dispStr := strconv.Itoa(dispNum)
	readStr := func(off int) (string, int, bool) {
		if off+2 > len(raw) {
			return "", off, false
		}
		n := int(binary.BigEndian.Uint16(raw[off : off+2]))
		off += 2
		if off+n > len(raw) {
			return "", off, false
		}
		return string(raw[off : off+n]), off + n, true
	}
	off := 0
	var fallbackName string
	var fallbackData []byte
	for off+2 <= len(raw) {
		off += 2 // family
		var ok bool
		if _, off, ok = readStr(off); !ok {
			break
		}
		num, next, ok := readStr(off)
		if !ok {
			break
		}
		name, next, ok := readStr(next)
		if !ok {
			break
		}
		data, next, ok := readStr(next)
		if !ok {
			break
		}
		off = next
		if name == "MIT-MAGIC-COOKIE-1" {
			if num == dispStr || num == "" {
				return name, []byte(data)
			}
			if fallbackName == "" {
				fallbackName, fallbackData = name, []byte(data)
			}
		}
	}
	return fallbackName, fallbackData
}

func x11ConnectSetup(conn net.Conn, authName string, authData []byte) (x11SetupInfo, error) {
	pad4 := func(n int) int { return (4 - (n % 4)) % 4 }
	var req bytes.Buffer
	req.WriteByte('l')
	req.WriteByte(0)
	_ = binary.Write(&req, binary.LittleEndian, uint16(11))
	_ = binary.Write(&req, binary.LittleEndian, uint16(0))
	_ = binary.Write(&req, binary.LittleEndian, uint16(len(authName)))
	_ = binary.Write(&req, binary.LittleEndian, uint16(len(authData)))
	_ = binary.Write(&req, binary.LittleEndian, uint16(0))
	req.WriteString(authName)
	req.Write(make([]byte, pad4(len(authName))))
	req.Write(authData)
	req.Write(make([]byte, pad4(len(authData))))
	if _, err := conn.Write(req.Bytes()); err != nil {
		return x11SetupInfo{}, err
	}

	var hdr [8]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return x11SetupInfo{}, err
	}
	extraLen := int(binary.LittleEndian.Uint16(hdr[6:8])) * 4
	body := make([]byte, extraLen)
	if _, err := io.ReadFull(conn, body); err != nil {
		return x11SetupInfo{}, err
	}
	if hdr[0] != 1 || len(body) < 32 {
		return x11SetupInfo{}, errors.New("matrix: x11 server rejected connection")
	}
	ridBase := binary.LittleEndian.Uint32(body[4:8])
	vendorLen := int(binary.LittleEndian.Uint16(body[16:18]))
	numFormats := int(body[21])
	screenOff := 32 + ((vendorLen + 3) &^ 3) + numFormats*8
	if screenOff+40 > len(body) {
		return x11SetupInfo{}, errors.New("matrix: truncated x11 screen descriptor")
	}
	return x11SetupInfo{
		ridBase:    ridBase,
		rootVisual: binary.LittleEndian.Uint32(body[screenOff+32 : screenOff+36]),
		rootDepth:  body[screenOff+38],
	}, nil
}

func (xs *x11ChildOverlay) allocXID() uint32 {
	xs.ridNext++
	return xs.ridBase | xs.ridNext
}

func (xs *x11ChildOverlay) createChildWindow(wid, parent uint32, w, h int) error {
	// Zero event mask on child so keyboard/mouse events propagate straight to the terminal.
	var buf [32]byte
	buf[0] = 1 // CreateWindow
	buf[1] = xs.rootDepth
	binary.LittleEndian.PutUint16(buf[2:4], 8)
	binary.LittleEndian.PutUint32(buf[4:8], wid)
	binary.LittleEndian.PutUint32(buf[8:12], parent)
	binary.LittleEndian.PutUint16(buf[16:18], uint16(max(1, w)))
	binary.LittleEndian.PutUint16(buf[18:20], uint16(max(1, h)))
	binary.LittleEndian.PutUint16(buf[22:24], 1) // InputOutput
	binary.LittleEndian.PutUint32(buf[24:28], xs.rootVisual)
	_, err := xs.conn.Write(buf[:])
	return err
}

func (xs *x11ChildOverlay) selectParentResize(parent uint32) error {
	var buf [16]byte
	buf[0] = 2 // ChangeWindowAttributes
	binary.LittleEndian.PutUint16(buf[2:4], 4)
	binary.LittleEndian.PutUint32(buf[4:8], parent)
	binary.LittleEndian.PutUint32(buf[8:12], 0x00000800)  // CWEventMask
	binary.LittleEndian.PutUint32(buf[12:16], 0x00020000) // StructureNotifyMask
	_, err := xs.conn.Write(buf[:])
	return err
}

func (xs *x11ChildOverlay) createGC(gcid, drawable uint32) error {
	var buf [16]byte
	buf[0] = 55 // CreateGC
	binary.LittleEndian.PutUint16(buf[2:4], 4)
	binary.LittleEndian.PutUint32(buf[4:8], gcid)
	binary.LittleEndian.PutUint32(buf[8:12], drawable)
	_, err := xs.conn.Write(buf[:])
	return err
}

func (xs *x11ChildOverlay) mapWindow(wid uint32) error {
	var buf [8]byte
	buf[0] = 8 // MapWindow
	binary.LittleEndian.PutUint16(buf[2:4], 2)
	binary.LittleEndian.PutUint32(buf[4:8], wid)
	_, err := xs.conn.Write(buf[:])
	return err
}

func (xs *x11ChildOverlay) getGeometry(drawable uint32) (int, int, error) {
	var req [8]byte
	req[0] = 14 // GetGeometry
	binary.LittleEndian.PutUint16(req[2:4], 2)
	binary.LittleEndian.PutUint32(req[4:8], drawable)
	if _, err := xs.conn.Write(req[:]); err != nil {
		return 0, 0, err
	}
	var rep [32]byte
	_ = xs.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	_, err := io.ReadFull(xs.conn, rep[:])
	_ = xs.conn.SetReadDeadline(time.Time{})
	if err != nil || rep[0] != 1 {
		return 0, 0, errors.New("matrix: x11 GetGeometry failed")
	}
	return int(binary.LittleEndian.Uint16(rep[16:18])), int(binary.LittleEndian.Uint16(rep[18:20])), nil
}

func (xs *x11ChildOverlay) Present(fb *Framebuffer) error {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || xs.closed.Load() {
		return nil
	}
	xs.mu.Lock()
	defer xs.mu.Unlock()
	w, h := fb.Width, fb.Height
	rowBytes := w * 4
	maxStripRows := max(1, (200*1024)/max(1, rowBytes))
	if cap(xs.bgraScratch) < maxStripRows*rowBytes {
		xs.bgraScratch = make([]byte, maxStripRows*rowBytes)
	}
	var hdr [24]byte
	for y := 0; y < h; y += maxStripRows {
		rows := min(maxStripRows, h-y)
		dataLen := rows * rowBytes
		strip := xs.bgraScratch[:dataLen]
		rgbaToBGRA(strip, fb.Pix[y*rowBytes:(y+rows)*rowBytes])
		hdr[0] = 72 // PutImage
		hdr[1] = 2  // ZPixmap
		binary.LittleEndian.PutUint16(hdr[2:4], uint16((24+dataLen)/4))
		binary.LittleEndian.PutUint32(hdr[4:8], xs.winID)
		binary.LittleEndian.PutUint32(hdr[8:12], xs.gcID)
		binary.LittleEndian.PutUint16(hdr[12:14], uint16(w))
		binary.LittleEndian.PutUint16(hdr[14:16], uint16(rows))
		binary.LittleEndian.PutUint16(hdr[16:18], 0)
		binary.LittleEndian.PutUint16(hdr[18:20], uint16(y))
		hdr[20] = 0
		hdr[21] = xs.rootDepth
		if _, err := xs.conn.Write(hdr[:]); err != nil {
			return err
		}
		if _, err := xs.conn.Write(strip); err != nil {
			return err
		}
	}
	return nil
}

func (xs *x11ChildOverlay) Resize(w, h int) error {
	xs.mu.Lock()
	defer xs.mu.Unlock()
	if w <= 0 || h <= 0 || xs.closed.Load() {
		return nil
	}
	var buf [20]byte
	buf[0] = 12 // ConfigureWindow
	binary.LittleEndian.PutUint16(buf[2:4], 5)
	binary.LittleEndian.PutUint32(buf[4:8], xs.winID)
	binary.LittleEndian.PutUint16(buf[8:10], 0x000C)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(w))
	binary.LittleEndian.PutUint32(buf[16:20], uint32(h))
	xs.width, xs.height = w, h
	_, err := xs.conn.Write(buf[:])
	return err
}

func (xs *x11ChildOverlay) Size() (int, int) {
	xs.mu.Lock()
	defer xs.mu.Unlock()
	return xs.width, xs.height
}

func (xs *x11ChildOverlay) Scale() int                { return 1 }
func (xs *x11ChildOverlay) Backend() string           { return "x11-child" }
func (xs *x11ChildOverlay) Events() <-chan inputEvent { return xs.events }

func (xs *x11ChildOverlay) readLoop() {
	var pkt [32]byte
	for !xs.closed.Load() {
		if _, err := io.ReadFull(xs.conn, pkt[:]); err != nil {
			return
		}
		if pkt[0]&0x7f == 22 { // ConfigureNotify on parent terminal
			nw := int(binary.LittleEndian.Uint16(pkt[20:22]))
			nh := int(binary.LittleEndian.Uint16(pkt[22:24]))
			if nw > 0 && nh > 0 {
				_ = xs.Resize(nw, nh)
				select {
				case xs.events <- nativePixelResizeEvent{WidthPx: nw, HeightPx: nh}:
				default:
				}
			}
		}
	}
}

func (xs *x11ChildOverlay) Close() error {
	if xs.closed.Swap(true) {
		return nil
	}
	return xs.conn.Close()
}
