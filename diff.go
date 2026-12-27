package matrix

import (
	"io"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

type prevSixelState struct {
	Rect   Rect
	Hash   uint64
	Src    pixelRect
	Opaque bool
}

type dirtyRun struct {
	x0, x1 int
}

type diffRenderer struct {
	frontMu         sync.Mutex // Held to change Front, or to read it off the loop.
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
	sixelStale           bool

	inlineRows  int
	inlineRow   int
	inlineErase bool
	aboveLines  []string

	runs     []dirtyRun
	rowStart []int
	gfxSpans [][]dirtyRun // By row, the columns of the images in this frame and of those it replaces.

	scrollVotes []uint8
	scrollCost  []int32
	skipScroll  bool

	binds [1024]uint32

	// eraseBlanks is set while encoding for a terminal whose glyph cache is keyed by cell
	// colors; see [Capabilities.ColorKeyedGlyphs]. glyphs rations the cells that cache has
	// yet to draw.
	eraseBlanks bool
	glyphs      glyphBudget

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

// screen returns a copy of the cells of Front.
func (d *diffRenderer) screen() *Buffer {
	d.frontMu.Lock()
	defer d.frontMu.Unlock()
	return &Buffer{Width: d.Front.Width, Height: d.Front.Height, Cells: slices.Clone(d.Front.Cells), Caps: d.Front.Caps}
}

func (d *diffRenderer) resizeBuffers(w, h int) {
	d.frontMu.Lock()
	d.Front.resize(w, h)
	d.frontMu.Unlock()
	d.Back.resize(w, h)
	d.hasRender = false
}

func (d *diffRenderer) resize(w, h int) {
	d.resizeBuffers(w, h)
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
	d.resizeBuffers(d.Back.Width, h)
}

// resume starts over on a terminal another program has had: the cursor has its own color again and is
// below whatever that program left.
func (d *diffRenderer) resume() {
	d.cursorColored, d.cursorColor = false, NoColor
	if d.Inline {
		d.resetInline()
	}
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
		buf = appendCSI(buf, -dy, 0, 'A')
	}
	d.inlineRow = row - 1
	if col <= 1 {
		return append(buf, '\r')
	}
	return appendCSI(buf, col, 0, 'G')
}

func (d *diffRenderer) appendInlineLayout(buf []byte, height int) []byte {
	if d.inlineErase {
		buf = append(buf, seqResetSGR...)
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
		buf = append(buf, seqResetSGR...)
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
			if img.zIndex >= 0 {
				d.Back.recoverPlacement(img)
			}
			continue
		}
		kept = append(kept, img)
	}
	clear(d.Back.images[len(kept):])
	d.Back.images = kept
	d.Back.imgIdx.n = -1
}

// keepSixelOffLastRow turns what Sixel images show in the last row into cells. The cursor ends up below
// an image, which would scroll the screen there.
func (d *diffRenderer) keepSixelOffLastRow() {
	last := d.Back.Height - 1
	if last < 0 {
		return
	}
	for i := range d.Back.images {
		if img := &d.Back.images[i]; img.protocol == GraphicsSixel && img.rect.Y+img.rect.H > last {
			d.Back.occludeProtocolImagesInRect(Rect{X: 0, Y: last, W: d.Back.Width, H: 1}, GraphicsSixel)
			d.Back.settleImages()
			return
		}
	}
}

func (d *diffRenderer) clearGraphics(w io.Writer) error {
	clear(d.prevSixel)
	if d.Profile == ProfilePlain {
		d.kitty.reset()
		d.syncHeld = false
		d.cursorColored = false
		d.cursorColor = NoColor
		d.cursorStyled = false
		d.inlineRows, d.inlineRow = 0, 0
		d.hasRender = false
		return nil
	}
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
		from := len(buf)
		buf = frameGraphics(d.kitty.free(buf), from, d.Back.Caps)
	}
	if d.Inline && d.inlineRows > 0 && w != nil {
		buf = append(buf, seqResetSGR...)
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

func (d *diffRenderer) diffEncodePlain(forceFull bool) []byte {
	width := d.Back.Width
	height := d.Back.Height
	changed := 0
	for y := 0; y < height; y++ {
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
			front[x] = *nc
			if nc.Width != 0 {
				changed++
			}
		}
		d.Back.dirtyRows[y] = false
	}

	buf := d.out[:0]
	aboveEmitted := false
	if len(d.aboveLines) > 0 {
		lines := d.aboveLines
		d.aboveLines = nil
		if d.Inline {
			for _, raw := range lines {
				for _, seg := range strings.Split(raw, "\n") {
					seg = strings.TrimSuffix(seg, "\r")
					buf = append(buf, scrubText(seg, "\t", "")...)
					buf = append(buf, '\n')
				}
			}
			aboveEmitted = true
		}
	}

	if forceFull || changed > 0 || aboveEmitted {
		rows := d.encodeStaticRows(d.Back, ProfilePlain)
		buf = append(buf, rows...)
		if len(rows) > 0 {
			buf = append(buf, '\n')
		}
	}

	d.out = buf
	d.hasRender = true
	d.syncHeld = false

	var out []byte
	if len(buf) > 0 {
		out = buf
	}
	return out
}

func (d *diffRenderer) appendAboveRaw(buf []byte, raw string) []byte {
	var st ansiState
	var cleared sgrResets
	for li, seg := range strings.Split(raw, "\n") {
		if li > 0 {
			if st.link != "" {
				buf = appendOSC8(buf, "", st.link)
			}
			buf = d.appendSGRTransition(buf, ansiState{}, st)
		}
		for rest := strings.TrimSuffix(seg, "\r"); rest != ""; {
			var tok ansiToken
			tok, rest = nextANSI(rest)
			switch tok.kind {
			case ansiText:
				buf = append(buf, tok.raw...)
			case ansiControl:
				if tok.raw == "\t" {
					buf = append(buf, '\t')
				}
			case ansiSGR:
				prev := st
				applySGR(&st, tok.arg, &cleared)
				if d.Profile == ProfileTrueColor {
					buf = append(append(append(buf, "\x1b["...), tok.arg...), 'm')
				} else {
					buf = d.appendSGRTransition(buf, prev, st)
				}
			case ansiOSC8:
				if d.Back.Caps.OSC8 {
					st.link = tok.arg
					buf = appendOSC8(buf, tok.params, tok.arg)
				}
			}
		}
		if st.link != "" {
			buf = appendOSC8(buf, "", "")
		}
		buf = append(buf, seqResetSGR...)
		buf = append(buf, "\r\n"...)
	}
	return buf
}

func (d *diffRenderer) diffEncode(forceFull bool) ([]byte, bool) {
	d.frontMu.Lock()
	defer d.frontMu.Unlock()
	skipScroll := d.skipScroll
	d.skipScroll = false
	if !d.hasRender {
		forceFull = true
	}

	d.syncFrontLinks()

	if d.Profile == ProfilePlain {
		return d.diffEncodePlain(forceFull), false
	}

	buf := d.out[:0]
	width := d.Back.Width
	height := d.Back.Height
	d.eraseBlanks = d.Back.Caps.ColorKeyedGlyphs && !d.Back.Caps.InScreen

	hold := d.SyncOutput && d.SyncHold
	if d.SyncOutput && !hold {
		buf = append(buf, seqBeginSyncOutput...)
	}
	if forceFull || d.cursorShown {
		buf = append(buf, seqHideCursor...)
	}

	aboveEmitted := false
	if len(d.aboveLines) > 0 {
		lines := d.aboveLines
		d.aboveLines = nil
		if d.Inline {
			if d.inlineRows > 0 {
				buf = d.appendMove(buf, 1, 1)
				buf = append(buf, seqResetSGR...)
				buf = append(buf, "\x1b[J"...)
			} else {
				buf = append(buf, '\r')
			}
			if d.kitty.active() {
				buf = d.kitty.free(buf)
			}
			for _, raw := range lines {
				buf = d.appendAboveRaw(buf, raw)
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
			buf = append(buf, seqResetSGR...)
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
		buf = append(buf, seqResetSGR...)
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
			d.nextSixel[img.id] = prevSixelState{Rect: img.rect, Hash: img.hash, Src: normalizeSourceRect(img.pixels, img.src), Opaque: img.opaque}
		}
		if !forceFull {
			for id, old := range d.prevSixel {
				// An opaque image that takes the place of another leaves none of it to erase.
				if next := d.nextSixel[id]; next != old && !(next.Opaque && next.Rect == old.Rect) {
					d.invalidateFrontRect(old.Rect)
				}
			}
		}
		if cap(d.rowStart) < height+1 {
			d.rowStart = make([]int, height+1)
		}
		d.rowStart = d.rowStart[:height+1]
		d.runs = d.runs[:0]
		d.buildGfxSpans(width, height)
	} else {
		d.gfxSpans = d.gfxSpans[:0]
	}

	rowsScrolled := 0
	if !forceFull && !d.Inline && !d.NoScrollRegions && !scrollRegionsOff && !skipScroll {
		buf, rowsScrolled = d.appendScrolls(buf)
	}

	ration := d.eraseBlanks && d.Profile == ProfileTrueColor
	if ration {
		d.glyphs.begin(now)
	}
	deferred := 0

	dc := diffCursor{termX: -1, termY: -1}
	if !d.Inline && forceFull {
		dc.termX, dc.termY = 0, 0
		dc.curFG, dc.curBG = DefaultColor, DefaultColor
		dc.sgrFG, dc.sgrBG = DefaultColor, DefaultColor
		dc.sgrKnown = true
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
		rowGfxMaxX := 0
		if hasGraphics {
			for _, span := range d.gfxSpans[y] {
				rowGfxMaxX = max(rowGfxMaxX, span.x1)
			}
		}
		rowDeferred := false
		for x := 0; x < width; x++ {
			nc := &back[x]
			if !forceFull && sameCell(nc, &front[x]) {
				continue
			}
			if nc.Width == 0 {
				front[x] = *nc
				continue
			}
			if !d.Inline && width-x >= 4 && x >= rowGfxMaxX && isELBlank(nc) &&
				(!d.Back.Caps.InScreen || !isPaletteOrRGB(nc.BG)) {
				if diffN := trailingELRun(back[x:], front[x:], forceFull, nc.BG); diffN >= 4 {
					buf = dc.emitEraseToEOL(d, buf, y, x, width, back, nc.BG, diffN, hasGraphics)
					copy(front[x:width], back[x:width])
					break
				}
			}
			if d.eraseBlanks && isELBlank(nc) {
				n := 1
				for x+n < width && isELBlank(&back[x+n]) && back[x+n].BG == nc.BG &&
					(forceFull || !sameCell(&back[x+n], &front[x+n])) {
					n++
				}
				buf = dc.emitEraseRun(d, buf, y, x, n, width, back, nc.BG, hasGraphics)
				copy(front[x:x+n], back[x:x+n])
				x += n - 1
				continue
			}
			if ration {
				if key, ok := rationed(nc); ok && !d.glyphs.known(key) {
					if alt, exact := d.glyphs.place(nc, key, x, y); !exact {
						switch {
						case !forceFull && sameCell(&alt, &front[x]):
						case isELBlank(&alt):
							buf = dc.emitEraseRun(d, buf, y, x, 1, width, back, alt.BG, hasGraphics)
							front[x] = alt
						default:
							buf = dc.emitCell(d, buf, y, x, rowBase+x, back, &alt, hasGraphics)
						}
						rowDeferred = true
						deferred++
						continue
					}
				}
			}
			buf = dc.emitCell(d, buf, y, x, rowBase+x, back, nc, hasGraphics)
		}
		// A row with cells still to send stays dirty so the next frame returns to it.
		d.Back.dirtyRows[y] = rowDeferred
	}
	changed := dc.changed

	buf = appendOSC8Transition(buf, d.Back, &dc.curLink, 0)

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
		from := len(buf)
		buf, kittyEmitted = d.kitty.encode(buf, d.Back.images, now, d.cellsTouched)
		buf = frameGraphics(buf, from, d.Back.Caps)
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
	if wantCursor && d.Profile != ProfileNone {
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

	return out, deferred > 0
}

func isPaletteOrRGB(c Color) bool {
	return c.kind == colorRGB || c.kind == colorOKLCH || c.kind == colorANSI256 || c.kind == colorANSI16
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

func appendOSC8Transition(buf []byte, src *Buffer, curLink *uint32, newLink uint32) []byte {
	if newLink == *curLink {
		return buf
	}
	*curLink = newLink
	return appendOSC8(buf, "", src.linkURL(newLink))
}

func appendCellRune(buf []byte, emitRune rune) ([]byte, bool) {
	switch {
	case emitRune == 0:
		return append(buf, ' '), false
	case emitRune >= 0x20 && emitRune < 0x7f:
		return append(buf, byte(emitRune)), false
	case emitRune < 0xa0 || !utf8.ValidRune(emitRune):
		return append(buf, "\uFFFD"...), true
	default:
		return utf8.AppendRune(buf, emitRune), false
	}
}

func (dc *diffCursor) appendCellStyle(d *diffRenderer, buf []byte, src *Buffer, nc *Cell, allowHalfBlockSwap bool) ([]byte, rune) {
	emitRune := nc.Rune
	if d.Profile == ProfilePlain {
		return buf, emitRune
	}
	if src.Caps.OSC8 {
		buf = appendOSC8Transition(buf, src, &dc.curLink, nc.linkID)
	}

	emitFG := nc.FG
	emitBG := nc.BG
	// A blank cell shows no foreground, so it keeps whichever one is current.
	blank := nc.Grapheme == "" && (emitRune == ' ' || emitRune == 0) && nc.Attrs&fgVisibleOnBlank == 0
	if dc.sgrKnown && nc.Grapheme == "" {
		if blank {
			emitFG = dc.curFG
		} else if allowHalfBlockSwap && emitRune == '▀' && nc.Attrs&^AttrReverse == 0 && nc.Attrs == dc.curAttrs &&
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
		sgrFG != dc.sgrFG || sgrBG != dc.sgrBG || sgrAttrs != dc.sgrAttrs {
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
	return buf, emitRune
}

func (dc *diffCursor) emitCell(d *diffRenderer, buf []byte, y, x, idx int, back []Cell, nc *Cell, hasGraphics bool) []byte {
	dc.changed++
	bound := (nc.Grapheme != "" || !neverBinds(nc.Rune)) && d.bindsToNeighbor(nc)
	if dc.termX != x || dc.termY != y || bound {
		buf = dc.appendOptimalMove(d, buf, y, x, len(back), back, hasGraphics, bound)
		dc.termX, dc.termY = x, y
	}

	// Swapping the half block trades its colors, which a color-keyed glyph cache counts as
	// a second glyph.
	buf, emitRune := dc.appendCellStyle(d, buf, d.Back, nc, !d.eraseBlanks)

	substituted := false
	if nc.Grapheme != "" {
		if isPlainText(nc.Grapheme) {
			buf = d.appendCluster(buf, nc.Grapheme, int(nc.Width), x, idx-x, len(back))
		} else {
			buf = append(buf, "\uFFFD"...)
			substituted = true
		}
	} else {
		buf, substituted = appendCellRune(buf, emitRune)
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

// bridgeable reports whether reprinting gap in the current style leaves it as it is drawn.
// keepErased refuses a gap that holds blanks, which were erased rather than printed.
func bridgeable(gap []Cell, attrs TextAttr, fg, bg, ul Color, link uint32, keepErased bool) bool {
	for i := range gap {
		c := &gap[i]
		if c.Width != 1 || c.Grapheme != "" || c.Attrs != attrs || c.BG != bg || c.UnderlineColor != ul || c.linkID != link {
			return false
		}
		switch {
		case c.Rune == ' ' || c.Rune == 0:
			if keepErased || (c.FG != fg && attrs&fgVisibleOnBlank != 0) {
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
		fg, _, plain := d.ansi16Pair(c.FG, c.BG, true, c.Attrs.Has(AttrBold))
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

func appendCursorPos(buf []byte, row, col int) []byte {
	return appendCSI(buf, omitOne(row), omitOne(col), 'H')
}

func (d *diffRenderer) buildGfxSpans(width, height int) {
	d.gfxSpans = slices.Grow(d.gfxSpans[:0], height)[:height]
	for y := range d.gfxSpans {
		d.gfxSpans[y] = d.gfxSpans[y][:0]
	}
	mark := func(r Rect) {
		r = r.Intersect(Rect{W: width, H: height})
		for y := r.Y; y < r.Y+r.H; y++ {
			d.gfxSpans[y] = append(d.gfxSpans[y], dirtyRun{x0: r.X, x1: r.X + r.W})
		}
	}
	for i := range d.Back.images {
		mark(d.Back.images[i].rect)
	}
	for i := range d.Front.images {
		mark(d.Front.images[i].rect)
	}
	for _, old := range d.prevSixel {
		mark(old.Rect)
	}
	for _, slot := range d.kitty.order {
		mark(slot.rect)
	}
}

func (d *diffRenderer) spanOverlapsGraphics(y, x0, x1 int) bool {
	return slices.ContainsFunc(d.gfxSpans[y], func(s dirtyRun) bool { return s.x0 < x1 && s.x1 > x0 })
}

func (dc *diffCursor) appendOptimalMove(d *diffRenderer, buf []byte, y, x, width int, back []Cell, hasGraphics, bound bool) []byte {
	if bound || dc.termX < 0 || dc.termY < 0 {
		return d.appendMove(buf, y+1, x+1)
	}
	if dc.termY == y && dc.termX < x {
		gap := back[dc.termX:x]
		if len(gap) <= maxBridgedGap && (!hasGraphics || !d.spanOverlapsGraphics(y, dc.termX, x)) &&
			dc.sgrKnown && bridgeable(gap, dc.curAttrs, dc.curFG, dc.curBG, dc.curUL, dc.curLink, d.eraseBlanks) && d.bridgeKeepsPalette(gap, dc) {
			return appendBridge(buf, gap)
		}
		return appendCSI(buf, omitOne(len(gap)), 0, 'C')
	}
	if d.Inline {
		return d.appendMove(buf, y+1, x+1)
	}

	start := len(buf)
	buf = appendCursorPos(buf, y+1, x+1)
	if y > dc.termY {
		dy, cup := y-dc.termY, len(buf)-start
		if x == 0 && 1+dy < cup {
			buf = append(buf[:start], '\r')
			for range dy {
				buf = append(buf, '\n')
			}
			return buf
		}
		if x == dc.termX && dc.termX < width {
			if dy <= 3 && dy < cup {
				buf = buf[:start]
				for range dy {
					buf = append(buf, '\n')
				}
				return buf
			}
			if down := appendCSI(buf, omitOne(dy), 0, 'B')[len(buf):]; len(down) < cup {
				return append(buf[:start], down...)
			}
		}
	}
	return buf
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

func (dc *diffCursor) emitEraseToEOL(d *diffRenderer, buf []byte, y, x, width int, back []Cell, bg Color, diffN int, hasGraphics bool) []byte {
	dc.changed += diffN
	buf = dc.appendEraseStyle(d, buf, y, x, width, back, bg, hasGraphics)
	return append(buf, "\x1b[K"...)
}

// emitEraseRun blanks n cells from column x with ECH instead of printing spaces. A terminal
// whose glyph cache is keyed by cell colors looks up a printed space under its background
// and whichever foreground was current, so a field of blanks that changes color costs one
// lookup per cell and a rasterization for every pair not seen before. An erased cell holds
// no character and skips the cache. ECH leaves the cursor at x.
func (dc *diffCursor) emitEraseRun(d *diffRenderer, buf []byte, y, x, n, width int, back []Cell, bg Color, hasGraphics bool) []byte {
	dc.changed += n
	buf = dc.appendEraseStyle(d, buf, y, x, width, back, bg, hasGraphics)
	buf = appendCSI(buf, omitOne(n), 0, 'X')
	if hasGraphics {
		if last := len(d.runs); last > d.rowStart[y] && d.runs[last-1].x1 == x {
			d.runs[last-1].x1 = x + n
		} else {
			d.runs = append(d.runs, dirtyRun{x0: x, x1: x + n})
		}
	}
	return buf
}

// appendEraseStyle moves to (x, y) and selects the background an erase sequence fills with,
// keeping the foreground and, where a blank would not show them, the attributes.
func (dc *diffCursor) appendEraseStyle(d *diffRenderer, buf []byte, y, x, width int, back []Cell, bg Color, hasGraphics bool) []byte {
	if dc.termX != x || dc.termY != y {
		buf = dc.appendOptimalMove(d, buf, y, x, width, back, hasGraphics, false)
		dc.termX, dc.termY = x, y
	}
	buf = appendOSC8Transition(buf, d.Back, &dc.curLink, 0)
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
	return buf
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

const (
	underlineAttrs = AttrUnderline | AttrCurlyUnderline | AttrDottedUnderline | AttrDashedUnderline
	weightAttrs    = AttrBold | AttrDim
)

// sgrAttrs has the SGR parameters that turn an attribute on and off, and all the attributes that the latter
// turns off. The index is the number of the attribute's bit.
var sgrAttrs = [...]struct {
	on, off string
	cleared TextAttr
}{
	1:                        {"1", "22", weightAttrs}, // AttrBold
	{"2", "22", weightAttrs}, // AttrDim, and on in the order of the constants
	{"3", "23", AttrItalic},
	{"4", "24", underlineAttrs},
	{"4:3", "24", underlineAttrs},
	{"4:4", "24", underlineAttrs},
	{"4:5", "24", underlineAttrs},
	{"5", "25", AttrBlink},
	{"7", "27", AttrReverse},
	{"9", "29", AttrStrikethrough},
}

// appendSGRTransition turns the colors and attributes of from into those of to.
func (d *diffRenderer) appendSGRTransition(buf []byte, from, to ansiState) []byte {
	to.link = from.link
	if from == to {
		return buf
	}
	if !to.hasSGR() {
		return append(buf, seqResetSGR...)
	}
	return d.appendSGRDiff(buf, true, from.attrs, from.fg, from.bg, from.ul, to.attrs, to.fg, to.bg, to.ul)
}

func (d *diffRenderer) appendSGRDiff(
	buf []byte,
	known bool,
	oldAttrs TextAttr, oldFG, oldBG, oldUL Color,
	newAttrs TextAttr, newFG, newBG, newUL Color,
) []byte {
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

	for removed != 0 {
		a := &sgrAttrs[bits.TrailingZeros(uint(removed))]
		buf = appendSGRParam(buf, start, a.off)
		removed &^= a.cleared
		oldAttrs &^= a.cleared
	}
	for added := newAttrs &^ oldAttrs; added != 0; added &= added - 1 {
		buf = appendSGRParam(buf, start, sgrAttrs[bits.TrailingZeros(uint(added))].on)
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
				buf = appendSGRParam(buf, start, "58:2::")
				buf = strconv.AppendUint(buf, uint64(newUL.R), 10)
				buf = append(buf, ':')
				buf = strconv.AppendUint(buf, uint64(newUL.G), 10)
				buf = append(buf, ':')
				buf = strconv.AppendUint(buf, uint64(newUL.B), 10)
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
	if c.kind == colorANSI16 {
		return appendANSI16(buf, c.toANSI16(), isBG)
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
		return appendANSI16(buf, c.toANSI16(), isBG)
	}
}

// appendANSI16 appends the SGR parameter that selects palette entry idx, 0 to 15.
func appendANSI16(buf []byte, idx uint8, isBG bool) []byte {
	code := 30 + uint64(idx)
	if idx >= 8 {
		code += 60 - 8 // The bright colors start at 90.
	}
	if isBG {
		code += 10
	}
	return strconv.AppendUint(buf, code, 10)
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
	osc8 := !plainProfile && src.Caps.OSC8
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
				if c.Attrs&fgVisibleOnBlank != 0 || (osc8 && c.linkID != 0) {
					break
				}
				if colors && isPaletteOrRGB(c.BG) {
					break
				}
			}
			rowEnd--
		}

		dc := diffCursor{
			curFG:    DefaultColor,
			curBG:    DefaultColor,
			sgrFG:    DefaultColor,
			sgrBG:    DefaultColor,
			sgrKnown: true,
		}

		for x := 0; x < rowEnd; x++ {
			nc := &row[x]
			if nc.Width == 0 {
				continue
			}
			var emitRune rune
			out, emitRune = dc.appendCellStyle(d, out, src, nc, false)
			if nc.Grapheme != "" {
				if isPlainText(nc.Grapheme) {
					out = append(out, nc.Grapheme...)
				} else {
					out = append(out, "\uFFFD"...)
				}
			} else {
				out, _ = appendCellRune(out, emitRune)
			}
		}

		if !plainProfile {
			out = appendOSC8Transition(out, src, &dc.curLink, 0)
			dirtySGR := dc.sgrAttrs != 0 ||
				(colors && (isPaletteOrRGB(dc.sgrFG) || isPaletteOrRGB(dc.sgrBG) || (profile == ProfileTrueColor && isPaletteOrRGB(dc.curUL))))
			if dirtySGR {
				out = append(out, seqResetSGR...)
			}
		}
	}
	return out
}
