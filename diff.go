package matrix

import (
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type diffStats struct {
	CellsChanged int
	DiffDuration time.Duration
	RowsScrolled int
}

type prevSixelState struct {
	ID   uint32
	Rect Rect
	Hash uint64
	Src  pixelRect
}

type dirtyRun struct {
	x0, x1 int
}

type diffRenderer struct {
	Front           *Buffer
	Back            *Buffer
	Profile         ColorProfile
	SyncOutput      bool
	SyncHold        bool
	Cursor          cursorState
	Inline          bool
	NoScrollRegions bool
	Now             func() time.Time

	out                  []byte
	hasRender            bool
	syncHeld             bool
	cursorShown          bool
	cursorAt             cursorState
	cursorStyled         bool
	cursorColored        bool
	cursorColor          Color
	kitty                kittyStore
	prevSixel, nextSixel map[uint32]prevSixelState
	scrollBlocked        []bool
	sixelStale           bool

	inlineRows  int
	inlineRow   int
	inlineErase bool
	aboveLines  []string

	runs     []dirtyRun
	rowStart []int

	scrollVotes []uint8
	scrollCost  []int32
	skipScroll  bool

	binds [1024]uint32

	ansi16Cache map[ansi16PairKey]ansi16PairColors

	inlineMove func(buf []byte, row, col int) []byte
}

func newDiffRenderer(w, h int, profile ColorProfile) *diffRenderer {
	return &diffRenderer{
		Front:      newBuffer(w, h),
		Back:       newBuffer(w, h),
		Profile:    profile,
		SyncOutput: true,
		out:        make([]byte, 0, 64*1024),
	}
}

func (d *diffRenderer) resize(w, h int) {
	d.Front.resize(w, h)
	d.Back.resize(w, h)
	d.hasRender = false
	d.inlineErase = d.Inline && d.inlineRows > 0
	d.invalidateGraphics()
}

func (d *diffRenderer) setInlineHeight(h int) {
	if h < 1 {
		h = 1
	}
	if h == d.Back.Height {
		return
	}
	w := d.Back.Width
	d.Front.resize(w, h)
	d.Back.resize(w, h)
	d.hasRender = false
}

func (d *diffRenderer) resetInline() {
	d.inlineRows, d.inlineRow, d.inlineErase = 0, 0, false
	d.hasRender = false
}

func (d *diffRenderer) queueAboveLines(lines []string) {
	if len(lines) == 0 {
		return
	}
	d.aboveLines = append(d.aboveLines, lines...)
}

func (d *diffRenderer) appendMove(buf []byte, row, col int) []byte {
	if !d.Inline {
		return appendCursorPos(buf, row, col)
	}
	if dy := (row - 1) - d.inlineRow; dy > 0 {
		for ; dy > 0; dy-- {
			buf = append(buf, '\n')
		}
	} else if dy < 0 {
		buf = append(buf, '\x1b', '[')
		buf = strconv.AppendInt(buf, int64(-dy), 10)
		buf = append(buf, 'A')
	}
	d.inlineRow = row - 1
	if col <= 1 {
		return append(buf, '\r')
	}
	buf = append(buf, '\x1b', '[')
	buf = strconv.AppendInt(buf, int64(col), 10)
	return append(buf, 'G')
}

func (d *diffRenderer) appendInlineLayout(buf []byte, height int) []byte {
	if d.inlineErase {
		if d.Profile != ProfilePlain {
			buf = append(buf, seqResetSGR...)
		}
		buf = d.appendMove(buf, 1, 1)
		buf = append(buf, "\x1b[J"...)
		for i := 1; i < height; i++ {
			buf = append(buf, '\n')
		}
		d.inlineRow, d.inlineRows, d.inlineErase = height-1, height, false
		return buf
	}
	switch {
	case d.inlineRows == 0:
		buf = append(buf, '\r')
		for i := 1; i < height; i++ {
			buf = append(buf, '\n')
		}
		d.inlineRow = height - 1
	case height > d.inlineRows:
		buf = d.appendMove(buf, d.inlineRows, 1)
		for i := d.inlineRows; i < height; i++ {
			buf = append(buf, '\n')
		}
		d.inlineRow = height - 1
	case height < d.inlineRows:
		if d.Profile != ProfilePlain {
			buf = append(buf, seqResetSGR...)
		}
		for row := height; row < d.inlineRows; row++ {
			buf = d.appendMove(buf, row+1, 1)
			buf = append(buf, "\x1b[2K"...)
		}
	}
	d.inlineRows = height
	return buf
}

func (d *diffRenderer) invalidateGraphics() {
	d.kitty.invalidate()
	d.sixelStale = true
}

func (d *diffRenderer) reportGraphicsError(imageID uint32) bool {
	return d.kitty.reportError(imageID, d.clock())
}

func (d *diffRenderer) graphicsLossPending() bool {
	return d.kitty.lossPending
}

func (d *diffRenderer) clock() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *diffRenderer) demoteRejectedImages(now time.Time) {
	kept := d.Back.images[:0]
	for i := range d.Back.images {
		img := d.Back.images[i]
		if kittyValidPlacement(&img) && d.kitty.rejected(kittyPlanUpload(&img).Key, now) {
			d.Back.blitPlacementCells(img, img.rect)
			continue
		}
		kept = append(kept, img)
	}
	clear(d.Back.images[len(kept):])
	d.Back.images = kept
	d.Back.imgIdx.n = -1
}

func (d *diffRenderer) keepSixelOffLastRow() {
	last := d.Back.Height - 1
	if last < 0 {
		return
	}
	for i := range d.Back.images {
		if img := &d.Back.images[i]; img.protocol == GraphicsSixel && img.rect.Y+img.rect.H > last {
			d.Back.occludeProtocolImagesInRect(Rect{X: 0, Y: last, W: d.Back.Width, H: 1}, GraphicsSixel)
			return
		}
	}
}

func (d *diffRenderer) clearGraphics(w io.Writer) error {
	clear(d.prevSixel)
	buf := d.out[:0]
	if d.syncHeld {
		buf = append(buf, seqEndSyncOutput...)
		d.syncHeld = false
	}
	if d.cursorColored && w != nil {
		buf = append(buf, seqResetCursorColor...)
		d.cursorColored = false
		d.cursorColor = NoColor
	}
	if d.cursorStyled && w != nil {
		buf = append(buf, seqResetCursorStyle...)
		d.cursorStyled = false
	}
	if !d.kitty.active() || w == nil {
		d.kitty.reset()
	} else {
		buf = d.kitty.free(buf)
	}
	if d.Inline && d.inlineRows > 0 && w != nil {
		if d.Profile != ProfilePlain {
			buf = append(buf, seqResetSGR...)
		}
		buf = d.appendMove(buf, d.inlineRows, 1)
		buf = append(buf, "\r\n"...)
		d.inlineRows, d.inlineRow = 0, 0
		d.hasRender = false
	}
	d.out = buf
	if len(buf) == 0 || w == nil {
		return nil
	}
	_, err := w.Write(buf)
	return err
}

func appendDECSCUSR(buf []byte, shape CursorShape, blink bool) []byte {
	switch shape {
	case CursorBar:
		if blink {
			return append(buf, "\x1b[5 q"...)
		}
		return append(buf, "\x1b[6 q"...)
	case CursorUnderline:
		if blink {
			return append(buf, "\x1b[3 q"...)
		}
		return append(buf, "\x1b[4 q"...)
	default:
		if blink {
			return append(buf, "\x1b[1 q"...)
		}
		return append(buf, "\x1b[2 q"...)
	}
}

func (d *diffRenderer) diffEncode(forceFull bool) ([]byte, diffStats) {
	skipScroll := d.skipScroll
	d.skipScroll = false
	start := time.Now()
	if !d.hasRender {
		forceFull = true
	}

	d.syncFrontLinks()

	buf := d.out[:0]
	width := d.Back.Width
	height := d.Back.Height

	hold := d.SyncOutput && d.SyncHold
	if d.SyncOutput && !hold {
		buf = append(buf, seqBeginSyncOutput...)
	}
	if forceFull || d.cursorShown {
		buf = append(buf, seqHideCursor...)
	}

	plainProfile := d.Profile == ProfilePlain
	aboveEmitted := false
	if len(d.aboveLines) > 0 {
		lines := d.aboveLines
		d.aboveLines = nil
		if d.Inline {
			if d.inlineRows > 0 {
				buf = d.appendMove(buf, 1, 1)
				if !plainProfile {
					buf = append(buf, seqResetSGR...)
				}
				buf = append(buf, "\x1b[J"...)
			} else {
				buf = append(buf, '\r')
			}
			if d.kitty.active() {
				buf = d.kitty.free(buf)
			}
			for _, raw := range lines {
				for _, seg := range strings.Split(raw, "\n") {
					seg = strings.TrimSuffix(seg, "\r")
					if plainProfile {
						buf = append(buf, sanitizeANSI(seg, false)...)
					} else {
						buf = append(buf, sanitizeAboveLine(seg)...)
						buf = append(buf, seqResetSGR...)
					}
					buf = append(buf, "\r\n"...)
				}
			}
			d.inlineRows, d.inlineRow, d.inlineErase = 0, 0, false
			forceFull = true
			aboveEmitted = true
		}
	}

	inlineRowBefore, inlineRowsBefore, inlineEraseBefore := d.inlineRow, d.inlineRows, d.inlineErase
	fullRedraw := forceFull
	if d.Inline {
		buf = d.appendInlineLayout(buf, height)
		if forceFull {
			if !plainProfile {
				buf = append(buf, seqResetSGR...)
			}
			blank := blankCell(DefaultColor)
			for y := 0; y < height; y++ {
				buf = d.appendMove(buf, y+1, 1)
				buf = append(buf, "\x1b[2K"...)
				fillCells(d.Front.Cells[y*width:(y+1)*width], blank)
				d.Back.dirtyRows[y] = true
			}
			if len(d.prevSixel) > 0 {
				d.sixelStale = true
			}
			forceFull = false
		}
	} else if forceFull {
		if !plainProfile {
			buf = append(buf, seqResetSGR...)
		}
		buf = append(buf, "\x1b[H"...)
	}

	now := d.clock()
	if d.kitty.rejectCount() > 0 && len(d.Back.images) > 0 {
		d.demoteRejectedImages(now)
	}
	d.keepSixelOffLastRow()

	hasGraphics := len(d.Back.images) > 0 || d.kitty.pending() || len(d.prevSixel) > 0
	graphicsEmitted := false
	if hasGraphics {
		clear(d.nextSixel)
		for i := range d.Back.images {
			img := &d.Back.images[i]
			if img.protocol != GraphicsSixel {
				continue
			}
			if d.nextSixel == nil {
				d.nextSixel = make(map[uint32]prevSixelState)
			}
			d.nextSixel[img.id] = prevSixelState{ID: img.id, Rect: img.rect, Hash: img.hash, Src: normalizeSourceRect(img.pixels, img.src)}
		}
		if !forceFull {
			for id, old := range d.prevSixel {
				if d.nextSixel[id] != old {
					d.invalidateFrontRect(old.Rect)
				}
			}
		}
		if cap(d.rowStart) < height+1 {
			d.rowStart = make([]int, height+1)
		}
		d.rowStart = d.rowStart[:height+1]
		d.runs = d.runs[:0]
	}

	rowsScrolled := 0
	if !forceFull && !d.Inline && !plainProfile && !d.NoScrollRegions && !scrollRegionsOff && !skipScroll {
		buf, rowsScrolled = d.appendScrolls(buf)
	}

	dc := diffCursor{termX: -1, termY: -1}
	if !d.Inline && forceFull {
		dc.termX, dc.termY = 0, 0
		if !plainProfile {
			dc.curFG, dc.curBG = DefaultColor, DefaultColor
			dc.sgrFG, dc.sgrBG = DefaultColor, DefaultColor
			dc.sgrKnown = true
		}
	}
	for y := 0; y < height; y++ {
		if hasGraphics {
			d.rowStart[y] = len(d.runs)
		}
		if !forceFull && !d.Back.dirtyRows[y] {
			continue
		}
		rowBase := y * width
		back := d.Back.Cells[rowBase : rowBase+width]
		front := d.Front.Cells[rowBase : rowBase+width]
		for x := 0; x < width; x++ {
			nc := &back[x]
			if !forceFull && sameCell(nc, &front[x]) {
				continue
			}
			if nc.Width == 0 {
				front[x] = *nc
				continue
			}
			if !d.Inline && !hasGraphics && width-x >= 4 && isELBlank(nc) {
				if diffN := trailingELRun(back[x:], front[x:], forceFull, nc.BG); diffN >= 4 {
					buf = dc.emitEraseToEOL(d, buf, y, x, width, back, nc.BG, diffN)
					copy(front[x:width], back[x:width])
					break
				}
			}
			buf = dc.emitCell(d, buf, y, x, rowBase+x, back, nc, hasGraphics)
		}
		d.Back.dirtyRows[y] = false
	}
	changed := dc.changed

	if !plainProfile && dc.curLink != 0 {
		buf = append(buf, "\x1b]8;;\x1b\\"...)
	}

	if hasGraphics {
		d.rowStart[height] = len(d.runs)

		var kittyEmitted bool
		d.kitty.Move = nil
		if d.Inline {
			if d.inlineMove == nil {
				d.inlineMove = d.appendMove
			}
			d.kitty.Move = d.inlineMove
		}
		buf, kittyEmitted = d.kitty.encode(buf, d.Back.images, 0, now, d.cellsTouched)
		graphicsEmitted = graphicsEmitted || kittyEmitted

		for i := range d.Back.images {
			img := &d.Back.images[i]
			if img.protocol != GraphicsSixel {
				continue
			}
			if !forceFull && !d.sixelStale && d.prevSixel[img.id] == d.nextSixel[img.id] && !d.cellsTouched(img.rect) {
				continue
			}
			cw, ch := subcellDimensions(GraphicsSixel, d.Back.Caps)
			px := img.resolvePixels(img.rect.W*cw, img.rect.H*ch)
			if px == nil || px.Width <= 0 || px.Height <= 0 {
				continue
			}
			buf = d.appendMove(buf, img.rect.Y+1, img.rect.X+1)
			if d.Inline {
				buf = append(buf, seqSaveCursor...)
				buf = sixelAppendImage(buf, px)
				buf = append(buf, seqRestoreCursor...)
			} else {
				buf = sixelAppendImage(buf, px)
			}
			graphicsEmitted = true
		}
		d.prevSixel, d.nextSixel = d.nextSixel, d.prevSixel
		d.sixelStale = false

		clear(d.Front.images)
		d.Front.images = append(d.Front.images[:0], d.Back.images...)
	}

	wantCursor := d.Cursor.Visible && d.Cursor.X >= 0 && d.Cursor.Y >= 0 && d.Cursor.X < width && d.Cursor.Y < height
	if d.Inline && d.inlineRows > 0 {
		buf = d.appendMove(buf, d.inlineRows, 1)
		buf = append(buf, seqSaveCursor...)
	}

	nextColored := d.cursorColored
	nextColor := d.cursorColor
	cursorColorEmitted := false
	wantColor := NoColor
	if wantCursor && d.Profile != ProfileNone && d.Profile != ProfilePlain {
		if c := d.Cursor.Color.toCellColor(); c.IsSet() && !c.IsDefault() {
			wantColor = c
		}
	}
	if wantColor.IsSet() {
		if !d.cursorColored || d.cursorColor != wantColor {
			buf = append(buf, formatOSCColor(12, wantColor)...)
			cursorColorEmitted = true
		}
		nextColored, nextColor = true, wantColor
	} else if d.cursorColored {
		buf = append(buf, seqResetCursorColor...)
		cursorColorEmitted = true
		nextColored, nextColor = false, NoColor
	}
	if wantCursor {
		buf = appendDECSCUSR(buf, d.Cursor.Shape, d.Cursor.Blink)
		buf = d.appendMove(buf, d.Cursor.Y+1, d.Cursor.X+1)
		buf = append(buf, seqShowCursor...)
	}

	cursorChanged := wantCursor != d.cursorShown || cursorColorEmitted ||
		(wantCursor && (d.Cursor.X != d.cursorAt.X || d.Cursor.Y != d.cursorAt.Y ||
			d.Cursor.Shape != d.cursorAt.Shape || d.Cursor.Blink != d.cursorAt.Blink))

	if d.SyncOutput {
		buf = append(buf, seqEndSyncOutput...)
		if hold {
			buf = append(buf, seqBeginSyncOutput...)
		}
	} else if d.syncHeld {
		buf = append(buf, seqEndSyncOutput...)
	}

	d.out = buf
	d.hasRender = true

	var out []byte
	if len(buf) > 0 && (changed > 0 || rowsScrolled > 0 || fullRedraw || aboveEmitted || cursorChanged || graphicsEmitted || d.syncHeld != hold) {
		out = buf
		d.syncHeld = hold
		d.cursorShown = wantCursor
		d.cursorAt = d.Cursor
		d.cursorColored = nextColored
		d.cursorColor = nextColor
		if wantCursor {
			d.cursorStyled = true
		}
	} else {
		d.inlineRow, d.inlineRows, d.inlineErase = inlineRowBefore, inlineRowsBefore, inlineEraseBefore
	}

	stats := diffStats{
		CellsChanged: changed,
		DiffDuration: time.Since(start),
		RowsScrolled: rowsScrolled,
	}
	return out, stats
}

func isPaletteOrRGB(c Color) bool {
	return c.kind == colorRGB || c.kind == colorOKLCH || c.kind == colorANSI256 || c.kind == colorANSI16
}

func graphemePrintable(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f || (c == 0xc2 && i+1 < len(s) && s[i+1] >= 0x80 && s[i+1] <= 0x9f) {
			return false
		}
	}
	return true
}

// sanitizeAboveLine keeps a line printed above the inline block from driving the terminal
// while preserving safe SGR (\x1b[...m) and OSC 8 (\x1b]8;...) styling sequences.
func sanitizeAboveLine(s string) string {
	return sanitizeSafeANSI(s)
}

// sanitizeSafeANSI preserves safe SGR (\x1b[...m) and OSC 8 (\x1b]8;...) sequences while stripping
// cursor moves, screen erases, mode switches, other OSC/DCS/APC strings, C0/C1 controls (except \t),
// and invalid UTF-8. Plain ASCII strings return unchanged with zero allocations.
func sanitizeSafeANSI(s string) string {
	return sanitizeANSI(s, true)
}

func sanitizeANSI(s string, keepSafe bool) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 0x20 && c != '\t') || c >= 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return s
	}

	var out strings.Builder
	out.Grow(len(s))
	inLink := false

	for i := 0; i < len(s); {
		b := s[i]
		if b == 0x1b {
			if i+1 >= len(s) {
				i++
				continue
			}
			switch s[i+1] {
			case '[':
				j := i + 2
				for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
					j++
				}
				paramEnd := j
				for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
					j++
				}
				if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
					if keepSafe && s[j] == 'm' && paramEnd == j && isSafeSGRParams(s[i+2:paramEnd]) {
						out.WriteString(s[i : j+1])
					}
					i = j + 1
				} else {
					i = j
				}
			case ']':
				payloadStart := i + 2
				j := payloadStart
				payloadEnd := -1
				termEnd := -1
				for j < len(s) {
					c := s[j]
					if c == 0x07 {
						payloadEnd = j
						termEnd = j + 1
						break
					}
					if c == 0x1b {
						if j+1 < len(s) && s[j+1] == '\\' {
							payloadEnd = j
							termEnd = j + 2
						}
						break
					}
					if c < 0x20 || c == 0x7f {
						break
					}
					j++
				}
				if termEnd > 0 {
					if keepSafe {
						if isClose, ok := isSafeOSC8Payload(s[payloadStart:payloadEnd]); ok {
							out.WriteString(s[i:termEnd])
							inLink = !isClose
						}
					}
					i = termEnd
				} else {
					i = j
				}
			case 'P', 'X', '^', '_':
				j := i + 2
				for j < len(s) {
					if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
						j += 2
						break
					}
					j++
				}
				i = j
			default:
				if s[i+1] >= 0x20 && s[i+1] <= 0x2f {
					j := i + 2
					for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
						j++
					}
					if j < len(s) && s[j] >= 0x30 && s[j] <= 0x7e {
						j++
					}
					i = j
				} else if s[i+1] >= 0x30 && s[i+1] <= 0x7e {
					i += 2
				} else {
					i++
				}
			}
			continue
		}

		if b < utf8.RuneSelf {
			if b == '\t' || (b >= 0x20 && b < 0x7f) {
				out.WriteByte(b)
			}
			i++
			continue
		}

		r, sz := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && sz == 1 {
			i++
			continue
		}
		if r >= 0x80 && r <= 0x9f {
			i += sz
			switch r {
			case 0x9b: // 8-bit CSI
				for i < len(s) && s[i] >= 0x20 && s[i] <= 0x3f {
					i++
				}
				if i < len(s) && s[i] >= 0x40 && s[i] <= 0x7e {
					i++
				}
			case 0x90, 0x98, 0x9d, 0x9e, 0x9f: // 8-bit DCS/SOS/OSC/PM/APC
				for i < len(s) {
					if r == 0x9d && s[i] == 0x07 {
						i++
						break
					}
					if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
						i += 2
						break
					}
					cr, csz := utf8.DecodeRuneInString(s[i:])
					i += csz
					if cr == 0x9c {
						break
					}
				}
			}
			continue
		}
		out.WriteString(s[i : i+sz])
		i += sz
	}

	if inLink {
		out.WriteString("\x1b]8;;\x1b\\")
	}
	return out.String()
}

func isSafeSGRParams(params string) bool {
	for i := 0; i < len(params); i++ {
		c := params[i]
		if !((c >= '0' && c <= '9') || c == ';' || c == ':') {
			return false
		}
	}
	return true
}

func isSafeOSC8Payload(payload string) (isClose bool, ok bool) {
	if !strings.HasPrefix(payload, "8;") {
		return false, false
	}
	rest := payload[2:]
	semi := strings.IndexByte(rest, ';')
	if semi < 0 {
		return false, false
	}
	for i := 0; i < len(rest); {
		if rest[i] < utf8.RuneSelf {
			if rest[i] < 0x20 || rest[i] == 0x7f {
				return false, false
			}
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(rest[i:])
		if (r == utf8.RuneError && sz == 1) || (r >= 0x80 && r <= 0x9f) {
			return false, false
		}
		i += sz
	}
	return rest[semi+1:] == "", true
}

func appendOSC8URI(buf []byte, uri string) []byte {
	const hex = "0123456789ABCDEF"
	for i := 0; i < len(uri); i++ {
		c := uri[i]
		if c > 0x20 && c < 0x7f {
			buf = append(buf, c)
		} else {
			buf = append(buf, '%', hex[c>>4], hex[c&0x0f])
		}
	}
	return buf
}

const staleLinkID = ^uint32(0)

func (d *diffRenderer) syncFrontLinks() {
	back, front := d.Back.links, d.Front.links
	if len(front) == len(back) && slices.Equal(front, back) {
		return
	}
	if len(front) > len(back) || !slices.Equal(front, back[:len(front)]) {
		for i := range d.Front.Cells {
			c := &d.Front.Cells[i]
			if c.linkID == 0 {
				continue
			}
			id, ok := uint32(0), false
			if int(c.linkID) <= len(front) {
				id, ok = d.Back.linkMap[front[c.linkID-1]]
			}
			if !ok {
				id = staleLinkID
			}
			c.linkID = id
		}
	}
	d.Front.links = append(d.Front.links[:0], back...)
	if d.Front.linkMap == nil {
		d.Front.linkMap = make(map[string]uint32, len(back))
	}
	clear(d.Front.linkMap)
	for i, url := range back {
		d.Front.linkMap[url] = uint32(i + 1)
	}
}

func (d *diffRenderer) bindsToNeighbor(c *Cell) bool {
	r := c.Rune
	if c.Grapheme != "" {
		r, _ = utf8.DecodeRuneInString(c.Grapheme)
	}
	return bindsToNeighbor(r, &d.binds)
}

type diffCursor struct {
	termX, termY int
	curFG        Color
	curBG        Color
	curUL        Color
	curAttrs     TextAttr
	curLink      uint32
	sgrKnown     bool
	changed      int

	// sgrFG, sgrBG and sgrAttrs are what the terminal was last sent for curFG, curBG and
	// curAttrs. They differ from them only on a 16-color terminal, where the colors are
	// palette entries and bold is withheld from text it would make unreadable.
	sgrFG    Color
	sgrBG    Color
	sgrAttrs TextAttr
}

// ansi16Colors holds the palette as cell colors, so mapped colors compare by value.
var ansi16Colors = func() (t [16]Color) {
	for i := range t {
		t[i] = ANSI16(uint8(i))
	}
	return t
}()

// isAreaGlyph reports whether r fills part of its cell with the foreground color the way a
// background does: block elements, sextants and other mosaics, and the pill end-caps. Their
// foreground must be the same palette entry the color maps to as a background, or a surface
// would change shade where its edge meets its interior.
func isAreaGlyph(r rune) bool {
	return (r >= 0x2580 && r <= 0x259F) || (r >= 0x1FB00 && r <= 0x1FBFF) || (r >= 0xE0B0 && r <= 0xE0BF)
}

type ansi16PairKey struct {
	fg, bg     Color
	text, bold bool
}

type ansi16PairColors struct {
	fg, bg Color
	plain  bool
}

// ansi16Pair maps a cell's colors to the 16-color palette. The background and the foreground
// of an area glyph each take their nearest entry. The foreground of text also keeps the
// contrast it had against its background, and plain reports that it must be sent without
// bold to do so; see [ansi16TextIndex].
func (d *diffRenderer) ansi16Pair(fg, bg Color, text, bold bool) (mfg, mbg Color, plain bool) {
	key := ansi16PairKey{fg: fg, bg: bg, text: text, bold: text && bold}
	if hit, ok := d.ansi16Cache[key]; ok {
		return hit.fg, hit.bg, hit.plain
	}
	mfg, mbg = fg, bg
	if isPaletteOrRGB(bg) {
		mbg = ansi16Colors[bg.toANSI16()]
	}
	if isPaletteOrRGB(fg) {
		fi := fg.toANSI16()
		if text && fg.kind != colorANSI16 && isPaletteOrRGB(bg) {
			fi, plain = ansi16TextIndex(fg, bg, fi, mbg.Index, bold)
		}
		mfg = ansi16Colors[fi]
	}
	if d.ansi16Cache == nil || len(d.ansi16Cache) >= 4096 {
		d.ansi16Cache = make(map[ansi16PairKey]ansi16PairColors, 256)
	}
	d.ansi16Cache[key] = ansi16PairColors{fg: mfg, bg: mbg, plain: plain}
	return mfg, mbg, plain
}

func (dc *diffCursor) emitCell(d *diffRenderer, buf []byte, y, x, idx int, back []Cell, nc *Cell, hasGraphics bool) []byte {
	dc.changed++
	bound := (nc.Grapheme != "" || !neverBinds(nc.Rune)) && d.bindsToNeighbor(nc)
	if dc.termX != x || dc.termY != y || bound {
		buf = dc.appendOptimalMove(d, buf, y, x, len(back), back, hasGraphics, bound)
		dc.termX, dc.termY = x, y
	}

	plainProfile := d.Profile == ProfilePlain
	if !plainProfile && nc.linkID != dc.curLink {
		if nc.linkID == 0 {
			buf = append(buf, "\x1b]8;;\x1b\\"...)
		} else {
			buf = append(buf, "\x1b]8;;"...)
			buf = appendOSC8URI(buf, d.Back.linkURL(nc.linkID))
			buf = append(buf, "\x1b\\"...)
		}
		dc.curLink = nc.linkID
	}

	emitRune := nc.Rune
	if !plainProfile {
		emitFG := nc.FG
		emitBG := nc.BG
		// A blank cell shows no foreground, so it keeps whichever one is current.
		blank := nc.Grapheme == "" && (emitRune == ' ' || emitRune == 0) && nc.Attrs&fgVisibleOnBlank == 0
		if dc.sgrKnown && nc.Grapheme == "" {
			if blank {
				emitFG = dc.curFG
			} else if emitRune == '▀' && nc.Attrs&^AttrReverse == 0 && nc.Attrs == dc.curAttrs &&
				nc.UnderlineColor == dc.curUL && d.Profile != ProfileNone &&
				isPaletteOrRGB(emitFG) && isPaletteOrRGB(emitBG) &&
				emitFG != dc.curFG && emitBG != dc.curBG && (emitFG == dc.curBG || emitBG == dc.curFG) {
				emitRune = '▄'
				emitFG, emitBG = emitBG, emitFG
			}
		}
		sgrFG, sgrBG, sgrAttrs := emitFG, emitBG, nc.Attrs
		if d.Profile == ProfileANSI16 {
			text := !blank && (nc.Grapheme != "" || !isAreaGlyph(emitRune))
			var plain bool
			sgrFG, sgrBG, plain = d.ansi16Pair(emitFG, emitBG, text, nc.Attrs.Has(AttrBold))
			if plain {
				sgrAttrs &^= AttrBold
			}
			if blank && dc.sgrKnown {
				sgrFG = dc.sgrFG
			}
		}
		if !dc.sgrKnown || nc.Attrs != dc.curAttrs || emitFG != dc.curFG || emitBG != dc.curBG || nc.UnderlineColor != dc.curUL ||
			sgrFG != dc.sgrFG || sgrAttrs != dc.sgrAttrs {
			buf = d.appendSGRDiff(buf, dc.sgrKnown, dc.sgrAttrs, dc.sgrFG, dc.sgrBG, dc.curUL, sgrAttrs, sgrFG, sgrBG, nc.UnderlineColor)
			dc.curAttrs = nc.Attrs
			dc.curFG = emitFG
			dc.curBG = emitBG
			dc.sgrAttrs = sgrAttrs
			dc.sgrFG = sgrFG
			dc.sgrBG = sgrBG
			dc.curUL = nc.UnderlineColor
			dc.sgrKnown = true
		}
	}

	substituted := false
	switch {
	case nc.Grapheme != "":
		if graphemePrintable(nc.Grapheme) {
			buf = d.appendCluster(buf, nc.Grapheme, int(nc.Width), x, idx-x, len(back))
		} else {
			buf = append(buf, "\uFFFD"...)
			substituted = true
		}
	case emitRune == 0:
		buf = append(buf, ' ')
	case emitRune >= 0x20 && emitRune < 0x7f:
		buf = append(buf, byte(emitRune))
	case emitRune < 0xa0 || !utf8.ValidRune(emitRune):
		buf = append(buf, "\uFFFD"...)
		substituted = true
	default:
		buf = utf8.AppendRune(buf, emitRune)
	}

	adv := int(nc.Width)
	if adv < 1 {
		adv = 1
	}
	if bound || substituted || nc.Width == 2 || nc.Grapheme != "" ||
		(nc.Rune >= 0x1F000 && (nc.Rune < 0x1FB00 || nc.Rune > 0x1FBFF)) ||
		(nc.Rune >= 0x2600 && nc.Rune <= 0x27BF) {
		dc.termX = -1
	} else {
		dc.termX += adv
	}
	d.Front.Cells[idx] = *nc
	if hasGraphics {
		if n := len(d.runs); n > d.rowStart[y] && d.runs[n-1].x1 == x {
			d.runs[n-1].x1 = x + adv
		} else {
			d.runs = append(d.runs, dirtyRun{x0: x, x1: x + adv})
		}
	}
	return buf
}

// appendCluster writes a multi-code-point grapheme cluster occupying width cells at column x.
// A terminal that does not join clusters draws each code point at its own width, so the cluster
// can come out narrower than its cells (VS16 emoji, keycaps) or wider (ZWJ sequences, skin tones,
// flags). Its cells are blanked first so a narrower drawing leaves no stale glyph, the cells a
// wider drawing runs over are drawn again after it, and a drawing that would run past the right
// margin is kept from wrapping the line or scrolling the screen.
func (d *diffRenderer) appendCluster(buf []byte, cluster string, width, x, rowBase, rowW int) []byte {
	drawn := codepointWidth(cluster)
	if drawn == width {
		return append(buf, cluster...)
	}
	if drawn < width {
		buf = appendCSI(buf, width, 0, 'X')
		return append(buf, cluster...)
	}
	if x+drawn > rowW {
		buf = append(buf, "\x1b[?7l"...)
		buf = append(buf, cluster...)
		buf = append(buf, "\x1b[?7h"...)
	} else {
		buf = append(buf, cluster...)
	}
	for i := x + width; i < min(x+drawn, rowW); i++ {
		d.Front.Cells[rowBase+i].Rune = -1
	}
	return buf
}

// codepointWidth is the width of s on a terminal that draws every code point on its own.
func codepointWidth(s string) int {
	n := 0
	for _, r := range s {
		if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) || (r >= 0x1160 && r < 0x1200) {
			continue
		}
		w := uniseg.StringWidth(string(r))
		switch {
		case r >= 0x1F3FB && r <= 0x1F3FF: // emoji skin tone modifiers are wide on their own
			w = 2
		case w == 0:
			w = 1
		}
		n += w
	}
	return n
}

const maxBridgedGap = 3

const fgVisibleOnBlank = underlineAttrs | AttrStrikethrough | AttrReverse

func bridgeable(gap []Cell, attrs TextAttr, fg, bg, ul Color, link uint32) bool {
	for i := range gap {
		c := &gap[i]
		if c.Width != 1 || c.Grapheme != "" || c.Attrs != attrs || c.BG != bg || c.UnderlineColor != ul || c.linkID != link {
			return false
		}
		switch {
		case c.Rune == ' ' || c.Rune == 0:
			if c.FG != fg && attrs&fgVisibleOnBlank != 0 {
				return false
			}
		case c.Rune > ' ' && c.Rune < 0x7f:
			if c.FG != fg {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// bridgeKeepsPalette reports whether reprinting gap leaves each of its cells in the colors
// it was drawn with. On a 16-color terminal those depend on the glyph as well as the cell's
// colors, so cells that share colors with the last one sent can still need different ones.
func (d *diffRenderer) bridgeKeepsPalette(gap []Cell, dc *diffCursor) bool {
	if d.Profile != ProfileANSI16 {
		return true
	}
	for i := range gap {
		c := &gap[i]
		blank := c.Rune == ' ' || c.Rune == 0
		if blank && c.Attrs&fgVisibleOnBlank == 0 {
			continue
		}
		fg, _, plain := d.ansi16Pair(c.FG, c.BG, !blank, c.Attrs.Has(AttrBold))
		attrs := c.Attrs
		if plain {
			attrs &^= AttrBold
		}
		if fg != dc.sgrFG || attrs != dc.sgrAttrs {
			return false
		}
	}
	return true
}

func appendBridge(buf []byte, gap []Cell) []byte {
	for i := range gap {
		if r := gap[i].Rune; r == 0 {
			buf = append(buf, ' ')
		} else {
			buf = append(buf, byte(r))
		}
	}
	return buf
}

func decimalDigits(n int) int {
	switch {
	case n < 10:
		return 1
	case n < 100:
		return 2
	case n < 1000:
		return 3
	default:
		d := 4
		for v := n / 10000; v > 0; v /= 10 {
			d++
		}
		return d
	}
}

func csiSingleLen(n int) int {
	if n <= 1 {
		return 3 // ESC [ X
	}
	return 3 + decimalDigits(n)
}

func cupLen(row, col int) int {
	switch {
	case row <= 1 && col <= 1:
		return 3 // ESC [ H
	case col <= 1:
		return 3 + decimalDigits(row) // ESC [ r H
	case row <= 1:
		return 4 + decimalDigits(col) // ESC [ ; c H
	default:
		return 4 + decimalDigits(row) + decimalDigits(col)
	}
}

func appendCSISingle(buf []byte, n int, final byte) []byte {
	buf = append(buf, '\x1b', '[')
	if n > 1 {
		buf = strconv.AppendInt(buf, int64(n), 10)
	}
	return append(buf, final)
}

func appendCursorForward(buf []byte, n int) []byte {
	return appendCSISingle(buf, n, 'C')
}

func appendCursorPos(buf []byte, row, col int) []byte {
	switch {
	case row <= 1 && col <= 1:
		return append(buf, "\x1b[H"...)
	case col <= 1:
		buf = append(buf, '\x1b', '[')
		buf = strconv.AppendInt(buf, int64(row), 10)
		return append(buf, 'H')
	case row <= 1:
		buf = append(buf, '\x1b', '[', ';')
		buf = strconv.AppendInt(buf, int64(col), 10)
		return append(buf, 'H')
	default:
		return appendCSI(buf, row, col, 'H')
	}
}

func (dc *diffCursor) appendOptimalMove(d *diffRenderer, buf []byte, y, x, width int, back []Cell, hasGraphics, bound bool) []byte {
	if bound || dc.termX < 0 || dc.termY < 0 {
		return d.appendMove(buf, y+1, x+1)
	}
	if dc.termY == y && dc.termX < x {
		gap := back[dc.termX:x]
		if !hasGraphics && len(gap) <= maxBridgedGap {
			if d.Profile == ProfilePlain {
				if bridgeablePlain(gap) {
					return appendBridge(buf, gap)
				}
			} else if dc.sgrKnown && bridgeable(gap, dc.curAttrs, dc.curFG, dc.curBG, dc.curUL, dc.curLink) && d.bridgeKeepsPalette(gap, dc) {
				return appendBridge(buf, gap)
			}
		}
		return appendCursorForward(buf, len(gap))
	}
	if d.Inline {
		return d.appendMove(buf, y+1, x+1)
	}

	cup := cupLen(y+1, x+1)
	if dc.termY == y {
		if x == 0 {
			return append(buf, '\r')
		}
		if dc.termX < width && x < dc.termX {
			dx := dc.termX - x
			cubLen := csiSingleLen(dx)
			chaLen := csiSingleLen(x + 1)
			if cubLen <= chaLen && cubLen < cup {
				return appendCSISingle(buf, dx, 'D')
			}
			if chaLen < cup {
				return appendCSISingle(buf, x+1, 'G')
			}
		}
		return appendCursorPos(buf, y+1, x+1)
	}
	if y > dc.termY {
		dy := y - dc.termY
		if x == 0 && 1+dy < cup {
			buf = append(buf, '\r')
			for range dy {
				buf = append(buf, '\n')
			}
			return buf
		}
		if x == dc.termX && dc.termX < width {
			if dy <= 3 && dy < cup {
				for range dy {
					buf = append(buf, '\n')
				}
				return buf
			}
			if csiSingleLen(dy) < cup {
				return appendCSISingle(buf, dy, 'B')
			}
		}
		return appendCursorPos(buf, y+1, x+1)
	}
	dy := dc.termY - y
	if x == dc.termX && dc.termX < width && csiSingleLen(dy) < cup {
		return appendCSISingle(buf, dy, 'A')
	}
	return appendCursorPos(buf, y+1, x+1)
}

func bridgeablePlain(gap []Cell) bool {
	for i := range gap {
		c := &gap[i]
		if c.Width != 1 || c.Grapheme != "" {
			return false
		}
		if c.Rune != 0 && (c.Rune < ' ' || c.Rune >= 0x7f) {
			return false
		}
	}
	return true
}

func isELBlank(c *Cell) bool {
	return c.Width == 1 && c.Grapheme == "" && (c.Rune == ' ' || c.Rune == 0) &&
		c.Attrs&fgVisibleOnBlank == 0 && c.linkID == 0
}

func trailingELRun(backTail, frontTail []Cell, forceFull bool, bg Color) int {
	diffN := 0
	for i := range backTail {
		c := &backTail[i]
		if !isELBlank(c) || c.BG != bg {
			return 0
		}
		if forceFull || !sameCell(c, &frontTail[i]) {
			diffN++
		}
	}
	return diffN
}

func (dc *diffCursor) emitEraseToEOL(d *diffRenderer, buf []byte, y, x, width int, back []Cell, bg Color, diffN int) []byte {
	dc.changed += diffN
	if dc.termX != x || dc.termY != y {
		buf = dc.appendOptimalMove(d, buf, y, x, width, back, false, false)
		dc.termX, dc.termY = x, y
	}
	if d.Profile != ProfilePlain {
		if dc.curLink != 0 {
			buf = append(buf, "\x1b]8;;\x1b\\"...)
			dc.curLink = 0
		}
		sgrBG := bg
		if d.Profile == ProfileANSI16 && isPaletteOrRGB(bg) {
			sgrBG = ansi16Colors[bg.toANSI16()]
		}
		emitFG, sgrFG := DefaultColor, DefaultColor
		sgrAttrs, curAttrs := TextAttr(0), TextAttr(0)
		ul := NoColor
		if dc.sgrKnown {
			emitFG, sgrFG = dc.curFG, dc.sgrFG
			if dc.sgrAttrs&fgVisibleOnBlank == 0 {
				sgrAttrs, curAttrs, ul = dc.sgrAttrs, dc.curAttrs, dc.curUL
			}
		}
		if !dc.sgrKnown || sgrBG != dc.sgrBG || bg != dc.curBG || sgrAttrs != dc.sgrAttrs {
			buf = d.appendSGRDiff(buf, dc.sgrKnown, dc.sgrAttrs, dc.sgrFG, dc.sgrBG, dc.curUL, sgrAttrs, sgrFG, sgrBG, ul)
			dc.curAttrs = curAttrs
			dc.curFG = emitFG
			dc.curBG = bg
			dc.sgrAttrs = sgrAttrs
			dc.sgrFG = sgrFG
			dc.sgrBG = sgrBG
			dc.curUL = ul
			dc.sgrKnown = true
		}
	}
	return append(buf, "\x1b[K"...)
}

func (d *diffRenderer) invalidateFrontRect(r Rect) {
	vis := r.Intersect(Rect{W: d.Front.Width, H: d.Front.Height})
	if vis.Empty() {
		return
	}
	for y := vis.Y; y < vis.Y+vis.H; y++ {
		rowBase := y * d.Front.Width
		for x := vis.X; x < vis.X+vis.W; x++ {
			d.Front.Cells[rowBase+x].Rune = -1
		}
		if y < len(d.Back.dirtyRows) {
			d.Back.dirtyRows[y] = true
		}
	}
}

func (d *diffRenderer) cellsTouched(r Rect) bool {
	if len(d.runs) == 0 {
		return false
	}
	y0 := max(r.Y, 0)
	y1 := min(r.Y+r.H, len(d.rowStart)-1)
	for y := y0; y < y1; y++ {
		for _, run := range d.runs[d.rowStart[y]:d.rowStart[y+1]] {
			if run.x0 < r.X+r.W && run.x1 > r.X {
				return true
			}
		}
	}
	return false
}

const underlineAttrs = AttrUnderline | AttrCurlyUnderline | AttrDottedUnderline | AttrDashedUnderline

func (d *diffRenderer) appendSGRDiff(
	buf []byte,
	known bool,
	oldAttrs TextAttr, oldFG, oldBG, oldUL Color,
	newAttrs TextAttr, newFG, newBG, newUL Color,
) []byte {
	if d.Profile == ProfilePlain {
		return buf
	}
	start := len(buf)
	buf = append(buf, '\x1b', '[')

	colors := d.Profile != ProfileNone
	removed := oldAttrs &^ newAttrs
	reset := !known
	if !reset && removed != 0 {
		reset = !colors || (!isPaletteOrRGB(newFG) && !isPaletteOrRGB(newBG) &&
			!(d.Profile == ProfileTrueColor && isPaletteOrRGB(newUL)))
	}
	if reset {
		buf = append(buf, '0')
		oldAttrs, removed = 0, 0
		oldFG, oldBG, oldUL = DefaultColor, DefaultColor, NoColor
	}

	if removed != 0 {
		if removed&(AttrBold|AttrDim) != 0 {
			buf = appendSGRParam(buf, start, "22")
			oldAttrs &^= AttrBold | AttrDim
		}
		if removed&AttrItalic != 0 {
			buf = appendSGRParam(buf, start, "23")
		}
		if removed&underlineAttrs != 0 {
			buf = appendSGRParam(buf, start, "24")
			oldAttrs &^= underlineAttrs
		}
		if removed&AttrBlink != 0 {
			buf = appendSGRParam(buf, start, "25")
		}
		if removed&AttrReverse != 0 {
			buf = appendSGRParam(buf, start, "27")
		}
		if removed&AttrStrikethrough != 0 {
			buf = appendSGRParam(buf, start, "29")
		}
		oldAttrs &^= removed
	}

	if added := newAttrs &^ oldAttrs; added != 0 {
		if added.Has(AttrBold) {
			buf = appendSGRParam(buf, start, "1")
		}
		if added.Has(AttrDim) {
			buf = appendSGRParam(buf, start, "2")
		}
		if added.Has(AttrItalic) {
			buf = appendSGRParam(buf, start, "3")
		}
		if added.Has(AttrUnderline) {
			buf = appendSGRParam(buf, start, "4")
		}
		if added.Has(AttrCurlyUnderline) {
			buf = appendSGRParam(buf, start, "4:3")
		}
		if added.Has(AttrDottedUnderline) {
			buf = appendSGRParam(buf, start, "4:4")
		}
		if added.Has(AttrDashedUnderline) {
			buf = appendSGRParam(buf, start, "4:5")
		}
		if added.Has(AttrBlink) {
			buf = appendSGRParam(buf, start, "5")
		}
		if added.Has(AttrReverse) {
			buf = appendSGRParam(buf, start, "7")
		}
		if added.Has(AttrStrikethrough) {
			buf = appendSGRParam(buf, start, "9")
		}
	}

	if colors {
		if !sameTerminalColor(newFG, oldFG) {
			buf = d.appendColor(appendSGRParam(buf, start, ""), newFG, false)
		}
		if !sameTerminalColor(newBG, oldBG) {
			buf = d.appendColor(appendSGRParam(buf, start, ""), newBG, true)
		}
		if d.Profile == ProfileTrueColor && !sameTerminalColor(newUL, oldUL) {
			if isPaletteOrRGB(newUL) {
				r, g, b := newUL.ResolveRGB()
				buf = appendSGRParam(buf, start, "58:2::")
				buf = strconv.AppendUint(buf, uint64(r), 10)
				buf = append(buf, ':')
				buf = strconv.AppendUint(buf, uint64(g), 10)
				buf = append(buf, ':')
				buf = strconv.AppendUint(buf, uint64(b), 10)
			} else {
				buf = appendSGRParam(buf, start, "59")
			}
		}
	}

	if len(buf) == start+2 {
		return buf[:start]
	}
	return append(buf, 'm')
}

func appendSGRParam(buf []byte, start int, param string) []byte {
	if len(buf) > start+2 {
		buf = append(buf, ';')
	}
	return append(buf, param...)
}

func sameTerminalColor(a, b Color) bool {
	return a == b || (!isPaletteOrRGB(a) && !isPaletteOrRGB(b))
}

func (d *diffRenderer) appendColor(buf []byte, c Color, isBG bool) []byte {
	if c.kind == colorNone || c.kind == colorDefault {
		if isBG {
			return append(buf, "49"...)
		}
		return append(buf, "39"...)
	}

	switch d.Profile {
	case ProfileTrueColor:
		if c.kind == colorRGB || c.kind == colorOKLCH {
			if isBG {
				buf = append(buf, "48;2;"...)
			} else {
				buf = append(buf, "38;2;"...)
			}
			buf = strconv.AppendUint(buf, uint64(c.R), 10)
			buf = append(buf, ';')
			buf = strconv.AppendUint(buf, uint64(c.G), 10)
			buf = append(buf, ';')
			return strconv.AppendUint(buf, uint64(c.B), 10)
		}
		fallthrough
	case ProfileANSI256:
		if isBG {
			buf = append(buf, "48;5;"...)
		} else {
			buf = append(buf, "38;5;"...)
		}
		return strconv.AppendUint(buf, uint64(c.toANSI256()), 10)
	default:
		idx := uint64(c.toANSI16())
		switch {
		case idx < 8 && isBG:
			idx += 40
		case idx < 8:
			idx += 30
		case isBG:
			idx += 100 - 8
		default:
			idx += 90 - 8
		}
		return strconv.AppendUint(buf, idx, 10)
	}
}

// encodeStaticRows serializes every row of src into a newline-delimited ANSI string using the
// exact same SGR, ANSI16 contrast-pair, and OSC 8 encoding primitives as live diff rendering.
// Each row resets active styling and closes any hyperlink before '\n' so rows are self-contained.
func (d *diffRenderer) encodeStaticRows(src *Buffer, profile ColorProfile) []byte {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return nil
	}
	prevProfile := d.Profile
	d.Profile = profile
	defer func() { d.Profile = prevProfile }()

	plainProfile := profile == ProfilePlain
	colors := profile != ProfileNone && !plainProfile
	w, h := src.Width, src.Height
	out := make([]byte, 0, w*h*2)

	for y := 0; y < h; y++ {
		if y > 0 {
			out = append(out, '\n')
		}
		row := src.Cells[y*w : (y+1)*w]
		rowEnd := w
		for rowEnd > 0 {
			c := &row[rowEnd-1]
			if c.Width == 0 {
				break
			}
			isBlank := c.Grapheme == "" && (c.Rune == ' ' || c.Rune == 0)
			if !isBlank {
				break
			}
			if !plainProfile {
				if c.Attrs&fgVisibleOnBlank != 0 || c.linkID != 0 {
					break
				}
				if colors && isPaletteOrRGB(c.BG) {
					break
				}
			}
			rowEnd--
		}

		curAttrs, curSGRAttrs := TextAttr(0), TextAttr(0)
		curFG, curBG := DefaultColor, DefaultColor
		curSGRFG, curSGRBG := DefaultColor, DefaultColor
		curUL := NoColor
		curLink := uint32(0)

		for x := 0; x < rowEnd; x++ {
			nc := &row[x]
			if nc.Width == 0 {
				continue
			}
			if !plainProfile && nc.linkID != curLink {
				if nc.linkID == 0 {
					out = append(out, "\x1b]8;;\x1b\\"...)
				} else {
					out = append(out, "\x1b]8;;"...)
					out = appendOSC8URI(out, src.linkURL(nc.linkID))
					out = append(out, "\x1b\\"...)
				}
				curLink = nc.linkID
			}

			emitRune := nc.Rune
			if !plainProfile {
				emitFG, emitBG := nc.FG, nc.BG
				blank := nc.Grapheme == "" && (emitRune == ' ' || emitRune == 0) && nc.Attrs&fgVisibleOnBlank == 0
				if blank {
					emitFG = curFG
				}
				sgrFG, sgrBG, sgrAttrs := emitFG, emitBG, nc.Attrs
				if profile == ProfileANSI16 {
					text := !blank && (nc.Grapheme != "" || !isAreaGlyph(emitRune))
					var plain bool
					sgrFG, sgrBG, plain = d.ansi16Pair(emitFG, emitBG, text, nc.Attrs.Has(AttrBold))
					if plain {
						sgrAttrs &^= AttrBold
					}
					if blank {
						sgrFG = curSGRFG
					}
				}
				if nc.Attrs != curAttrs || emitFG != curFG || emitBG != curBG || nc.UnderlineColor != curUL ||
					sgrFG != curSGRFG || sgrBG != curSGRBG || sgrAttrs != curSGRAttrs {
					out = d.appendSGRDiff(out, true, curSGRAttrs, curSGRFG, curSGRBG, curUL, sgrAttrs, sgrFG, sgrBG, nc.UnderlineColor)
					curAttrs, curSGRAttrs = nc.Attrs, sgrAttrs
					curFG, curBG = emitFG, emitBG
					curSGRFG, curSGRBG = sgrFG, sgrBG
					curUL = nc.UnderlineColor
				}
			}

			switch {
			case nc.Grapheme != "":
				if graphemePrintable(nc.Grapheme) {
					out = append(out, nc.Grapheme...)
				} else {
					out = append(out, "\uFFFD"...)
				}
			case emitRune == 0:
				out = append(out, ' ')
			case emitRune >= 0x20 && emitRune < 0x7f:
				out = append(out, byte(emitRune))
			case emitRune < 0xa0 || !utf8.ValidRune(emitRune):
				out = append(out, "\uFFFD"...)
			default:
				out = utf8.AppendRune(out, emitRune)
			}
		}

		if !plainProfile {
			if curLink != 0 {
				out = append(out, "\x1b]8;;\x1b\\"...)
			}
			dirtySGR := curSGRAttrs != 0 ||
				(colors && (isPaletteOrRGB(curSGRFG) || isPaletteOrRGB(curSGRBG) || (profile == ProfileTrueColor && isPaletteOrRGB(curUL))))
			if dirtySGR {
				out = append(out, seqResetSGR...)
			}
		}
	}
	return out
}
