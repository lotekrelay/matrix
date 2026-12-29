// Package vt implements a virtual terminal emulator and screen differ for tests.
package vt

import (
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Screen holds the terminal state pointers updated by a [Machine].
// All fields must be non-nil and may be inspected between calls.
type Screen struct {
	*graphics.Buffer
	Cursor        *style.Point
	CursorVisible *bool
	CursorShape   *int
	WrapPending   *bool
	Pen           *style.Ink
	MarginTop     *int
	MarginBottom  *int
	Title         *string
	History       *[]string
	Controls      *[]rune
	OSCs          *[]string
	UsedCUP       *bool
	UsedAlt       *bool
	KeepBottom    *bool
}

// Machine interprets ANSI/VT escape sequences and applies them to a [Screen].
type Machine struct {
	Screen
	partial   string            // Incomplete escape sequence carried over to the next Feed call.
	last      string            // Most recently printed grapheme, used by CSI b (REP).
	noWrap    bool              // Auto-wrap disabled (DECAWM off); characters overwrite the last column.
	alt       bool              // Alternate screen buffer is active.
	main      []graphics.Cell   // Saved main screen cells while the alternate screen is active.
	saved     cursorState       // Cursor state saved by DECSC.
	savedMain cursorState       // Main screen cursor state saved while the alternate screen is active.
	past      [][]graphics.Cell // Scrollback cell rows matching History, recalled on vertical growth when KeepBottom is set.
	damage    style.Rect
}

// New returns a [Machine] backed by screen, initializing its buffer to a blank screen of the given size.
func New(size style.Size, screen Screen) *Machine {
	size = atLeastOneCell(size)
	*screen.Buffer = *graphics.NewBuffer(size)
	*screen.CursorVisible, *screen.CursorShape = true, -1
	*screen.MarginBottom = size.H - 1
	return &Machine{Screen: screen}
}

// Feed parses terminal output raw and applies it to v.
func (v *Machine) Feed(raw string) {
	rest := v.partial + raw
	for rest != "" {
		seq, n := sim.Next(rest)
		if n == 0 {
			break
		}
		rest = rest[n:]
		switch seq.Kind {
		case sim.Text:
			v.print(seq.Body)
		case sim.Control:
			v.control([]rune(seq.Body)[0])
		case sim.Escape:
			v.escape(seq.Body, seq.Final)
		case sim.CSI:
			v.csi(seq.Body, seq.Final)
		case sim.String:
			if seq.Final == ']' {
				v.osc(seq.Body)
			}
		}
	}
	v.partial = rest
}

// TypeLine feeds s followed by CRLF to simulate a prior shell output line.
func (v *Machine) TypeLine(s string) {
	v.Feed(s + "\r\n")
}

// Resize changes v's terminal dimensions, updating scrollback and clamping the cursor.
func (v *Machine) Resize(size style.Size) {
	size = atLeastOneCell(size)
	cursor := v.Cursor
	if v.alt {
		// Alternate screen rows are clipped directly; only the main screen uses scrollback history.
		v.Cells = fit(v.Cells, v.Size, size, max(v.Cursor.Y-(size.H-1), 0))
		v.Cursor.Y = min(v.Cursor.Y, size.H-1)
		cursor = &v.savedMain.at
	}
	screen := &v.Cells
	if v.alt {
		screen = &v.main
	}
	if *v.KeepBottom {
		pulled := min(max(size.H-v.H, 0), len(v.past), len(*v.History))
		if pulled > 0 {
			*screen = append(v.recall(pulled), *screen...)
		}
		cut := max(v.H+pulled-size.H, 0)
		v.keep((*screen)[:cut*v.W])
		*screen = fit(*screen, style.Size{W: v.W, H: v.H + pulled}, size, cut)
		cursor.Y += pulled - cut
	} else {
		cut := max(cursor.Y-(size.H-1), 0)
		v.keep((*screen)[:cut*v.W])
		*screen = fit(*screen, v.Size, size, cut)
		cursor.Y -= cut
	}
	cursor.X, cursor.Y = min(cursor.X, size.W-1), min(max(cursor.Y, 0), size.H-1)
	v.Cursor.X = min(v.Cursor.X, size.W-1)
	*v.WrapPending, v.savedMain.wrapPending = false, false
	v.Size = size
	*v.MarginTop, *v.MarginBottom = 0, size.H-1
	v.damage = style.Rect{Size: size}
}

// Damage returns the bounding rectangle of all cells modified since the last call and resets it.
func (v *Machine) Damage() style.Rect {
	damage := v.damage
	v.damage = style.Rect{}
	return damage
}

// cursorState holds the terminal cursor state saved by DECSC.
type cursorState struct {
	at          style.Point
	wrapPending bool
	pen         style.Ink
}

func atLeastOneCell(size style.Size) style.Size {
	return style.Size{W: max(size.W, 1), H: max(size.H, 1)}
}

// put writes cell at (x, y) and expands v.damage if the cell changed.
func (v *Machine) put(x, y int, cell graphics.Cell) {
	at := &v.Cells[y*v.W+x]
	if *at == cell {
		return
	}
	*at = cell
	v.damage = v.damage.Union(style.Rect{Point: style.Point{X: x, Y: y}, Size: style.Size{W: 1, H: 1}})
}

// split clears both halves of a double-width character spanning columns x-1 and x.
// Because terminals disagree on the resulting background color, split leaves the default
// background so tests fail if output relies on a preserved background.
func (v *Machine) split(x, y int) {
	if x > 0 && x < v.W && v.Cells[y*v.W+x-1].Width == 2 {
		v.put(x-1, y, graphics.Cell{})
		v.put(x, y, graphics.Cell{})
	}
}

// erase clears cells in row y over [from, to) using the current pen background.
func (v *Machine) erase(y, from, to int) {
	from, to = max(from, 0), min(to, v.W)
	if from >= to {
		return
	}
	v.split(from, y)
	v.split(to, y)
	for x := from; x < to; x++ {
		v.put(x, y, v.erased())
	}
}

func (v *Machine) erased() graphics.Cell {
	return graphics.Cell{Ink: style.Ink{BG: v.Pen.BG}}
}

// shift scrolls rows in [top, bottom] up by n lines (or down if n is negative), filling vacated rows with erased cells.
func (v *Machine) shift(top, bottom, n int) {
	for i := range bottom - top + 1 {
		y := top + i
		if n < 0 {
			y = bottom - i // Copy bottom-up when shifting down to avoid overwriting unread rows.
		}
		for x := range v.W {
			cell := v.erased()
			if from := y + n; from >= top && from <= bottom {
				cell = v.Cells[from*v.W+x]
			}
			v.put(x, y, cell)
		}
	}
}

// scroll shifts rows within the scroll margins, recording lines scrolled off the top of the main screen in History.
func (v *Machine) scroll(n int) {
	n = min(n, *v.MarginBottom-*v.MarginTop+1)
	if n > 0 && *v.MarginTop == 0 && !v.alt {
		v.keep(v.Cells[:n*v.W])
	}
	v.shift(*v.MarginTop, *v.MarginBottom, n)
}

// keep appends full-width cell rows to scrollback history.
func (v *Machine) keep(cells []graphics.Cell) {
	rows := graphics.Buffer{Size: style.Size{W: v.W, H: len(cells) / v.W}, Cells: cells}
	for y := range rows.H {
		*v.History = append(*v.History, rows.Row(y))
		v.past = append(v.past, append([]graphics.Cell(nil), cells[y*v.W:(y+1)*v.W]...))
	}
}

// recall pops the last n rows from scrollback history, resized to the current screen width.
func (v *Machine) recall(n int) []graphics.Cell {
	var cells []graphics.Cell
	for _, row := range v.past[len(v.past)-n:] {
		cells = append(cells, fit(row, style.Size{W: len(row), H: 1}, style.Size{W: v.W, H: 1}, 0)...)
	}
	v.past = v.past[:len(v.past)-n]
	*v.History = (*v.History)[:len(*v.History)-n]
	return cells
}

// fit resizes a cell grid starting at row top to size to, truncating or blank-padding as needed.
func fit(cells []graphics.Cell, from, to style.Size, top int) []graphics.Cell {
	out := make([]graphics.Cell, to.W*to.H)
	for y := range min(from.H-top, to.H) {
		row := out[y*to.W : (y+1)*to.W]
		start := (top + y) * from.W
		copy(row, cells[start:start+from.W])
		if row[to.W-1].Width == 2 {
			row[to.W-1] = graphics.Cell{}
		}
	}
	return out
}

func (v *Machine) lineFeed() {
	*v.WrapPending = false
	switch v.Cursor.Y {
	case *v.MarginBottom:
		v.scroll(1)
	case v.H - 1:
	default:
		v.Cursor.Y++
	}
}

func (v *Machine) reverseLineFeed() {
	*v.WrapPending = false
	switch v.Cursor.Y {
	case *v.MarginTop:
		v.scroll(-1)
	case 0:
	default:
		v.Cursor.Y--
	}
}

// moveTo moves the cursor to (x, y), clamped to the screen bounds, and clears WrapPending.
func (v *Machine) moveTo(x, y int) {
	*v.Cursor = style.Point{X: min(max(x, 0), v.W-1), Y: min(max(y, 0), v.H-1)}
	*v.WrapPending = false
}

// moveRows moves the cursor vertically by n rows, clamped to the scroll margins when inside them.
func (v *Machine) moveRows(n int) {
	first, last := 0, v.H-1
	if v.Cursor.Y >= *v.MarginTop {
		first = *v.MarginTop
	}
	if v.Cursor.Y <= *v.MarginBottom {
		last = *v.MarginBottom
	}
	v.moveTo(v.Cursor.X, min(max(v.Cursor.Y+n, first), last))
}

func (v *Machine) print(text string) {
	if !utf8.ValidString(text) {
		text = string([]rune(text)) // Replace invalid UTF-8 bytes with U+FFFD.
	}
	for state := -1; text != ""; {
		var cluster string
		var width int
		cluster, text, width, state = uni.NextCluster(text, state)
		if width <= 0 {
			v.combine(cluster)
			continue
		}
		v.printCluster(cluster, min(width, 2))
	}
}

func (v *Machine) printCluster(cluster string, width int) {
	if width > v.W {
		return
	}
	if *v.WrapPending || v.Cursor.X+width > v.W && !v.noWrap {
		v.Cursor.X = 0
		v.lineFeed()
	}
	x, y := min(v.Cursor.X, v.W-width), v.Cursor.Y
	v.split(x, y)
	v.split(x+width, y)
	cell := graphics.Cell{Ink: *v.Pen}
	if width == 2 {
		v.put(x+1, y, cell)
	}
	if cluster != " " {
		cell.Text, cell.Width = cluster, width
	}
	v.put(x, y, cell)
	v.last = cluster
	v.Cursor.X = x + width
	if v.Cursor.X == v.W {
		v.Cursor.X--
		*v.WrapPending = !v.noWrap
	}
}

// combine appends a zero-width mark to the preceding cell if the result forms a single grapheme of the same width.
func (v *Machine) combine(mark string) {
	x, y := v.Cursor.X, v.Cursor.Y
	if !*v.WrapPending {
		x--
	}
	if x > 0 && v.Cells[y*v.W+x-1].Width == 2 {
		x--
	}
	if x < 0 {
		return
	}
	cell := v.Cells[y*v.W+x]
	if cell.Text == "" {
		cell.Text, cell.Width = " ", 1
	}
	cell.Text += mark
	if _, rest, width, _ := uni.NextCluster(cell.Text, -1); rest != "" || min(width, 2) != cell.Width {
		return
	}
	v.put(x, y, cell)
	v.last = cell.Text
}

func (v *Machine) control(c rune) {
	switch c {
	case '\b':
		v.moveTo(v.Cursor.X-1, v.Cursor.Y)
	case '\t':
		v.moveTo((v.Cursor.X/sim.TabWidth+1)*sim.TabWidth, v.Cursor.Y)
	case '\n':
		v.lineFeed()
	case '\r':
		v.moveTo(0, v.Cursor.Y)
	default:
		*v.Controls = append(*v.Controls, c)
	}
}

func (v *Machine) escape(intermediates string, final byte) {
	if intermediates != "" {
		return
	}
	switch final {
	case '7':
		v.saved = v.cursor()
	case '8':
		v.restore(v.saved)
	case 'D':
		v.lineFeed()
	case 'E':
		v.Cursor.X = 0
		v.lineFeed()
	case 'M':
		v.reverseLineFeed()
	case 'c':
		v.setAlt(false)
		v.reset()
		v.Pen.Link = ""
		*v.CursorShape = -1
		v.moveTo(0, 0)
		for y := range v.H {
			v.erase(y, 0, v.W)
		}
	}
}

// reset restores default pen attributes (preserving hyperlinks), cursor visibility, auto-wrap, margins, and saved cursor state.
func (v *Machine) reset() {
	*v.Pen = style.Ink{Link: v.Pen.Link}
	*v.CursorVisible, v.noWrap = true, false
	*v.MarginTop, *v.MarginBottom = 0, v.H-1
	v.saved = cursorState{}
}

func (v *Machine) cursor() cursorState {
	return cursorState{at: *v.Cursor, wrapPending: *v.WrapPending, pen: *v.Pen}
}

func (v *Machine) restore(c cursorState) {
	v.moveTo(c.at.X, c.at.Y)
	*v.WrapPending = c.wrapPending && v.Cursor.X == v.W-1
	*v.Pen = c.pen
}

// setAlt switches between the main screen and a fresh blank alternate screen.
func (v *Machine) setAlt(on bool) {
	if on == v.alt {
		return
	}
	v.alt = on
	if on {
		*v.UsedAlt = true
		v.savedMain = v.cursor()
		v.main, v.Cells = v.Cells, make([]graphics.Cell, len(v.Cells))
	} else {
		v.Cells, v.main = v.main, nil
	}
	v.damage = style.Rect{Size: v.Size}
}

func (v *Machine) osc(body string) {
	*v.OSCs = append(*v.OSCs, body)
	if title, ok := sim.TitleOf(body); ok {
		*v.Title = title
		return
	}
	if link, ok := strings.CutPrefix(body, "8;"); ok {
		if _, url, ok := strings.Cut(link, ";"); ok {
			v.Pen.Link = url
		}
	}
}

func (v *Machine) csi(body string, final byte) {
	params := strings.TrimRight(body, " !\"#$%&'()*+,-./")
	intermediates := body[len(params):]
	if params != "" && params[0] >= '<' && params[0] <= '?' {
		if params[0] == '?' && intermediates == "" && (final == 'h' || final == 'l') {
			for mode := range strings.SplitSeq(params[1:], ";") {
				v.setMode(mode, final == 'h')
			}
		}
		return
	}
	args := sim.ParamsOf(params)
	switch {
	case intermediates == " " && final == 'q':
		*v.CursorShape = args.At(0, 0)
	case intermediates == "!" && final == 'p':
		v.reset()
	case intermediates == "":
		v.command(params, args, final)
	}
}

func (v *Machine) setMode(mode string, on bool) {
	switch mode {
	case "7":
		v.noWrap = !on
		*v.WrapPending = *v.WrapPending && on
	case "25":
		*v.CursorVisible = on
	case "47", "1047":
		v.setAlt(on)
	case "1049":
		leaves := v.alt && !on
		v.setAlt(on)
		if leaves {
			v.restore(v.savedMain)
		}
	}
}

// command executes a standard CSI sequence with no private prefix or intermediate bytes.
func (v *Machine) command(params string, args sim.Params, final byte) {
	x, y := v.Cursor.X, v.Cursor.Y
	n := max(args.At(0, 1), 1)
	switch final {
	case 'A':
		v.moveRows(-n)
	case 'B', 'e':
		v.moveRows(n)
	case 'C', 'a':
		v.moveTo(x+n, y)
	case 'D':
		v.moveTo(x-n, y)
	case 'E':
		v.moveRows(n)
		v.Cursor.X = 0
	case 'F':
		v.moveRows(-n)
		v.Cursor.X = 0
	case 'G', '`':
		v.moveTo(n-1, y)
	case 'H', 'f':
		*v.UsedCUP = true
		v.moveTo(args.At(1, 1)-1, n-1)
	case 'd':
		*v.UsedCUP = true
		v.moveTo(x, n-1)
	case 'J':
		v.eraseDisplay(args.At(0, 0))
	case 'K':
		switch args.At(0, 0) {
		case 0:
			v.erase(y, x, v.W)
		case 1:
			v.erase(y, 0, x+1)
		case 2:
			v.erase(y, 0, v.W)
		}
	case 'X':
		v.erase(y, x, x+n)
		*v.WrapPending = false
	case '@':
		v.shiftCells(-n)
	case 'P':
		v.shiftCells(n)
	case 'L', 'M':
		if y < *v.MarginTop || y > *v.MarginBottom {
			return
		}
		if final == 'L' {
			n = -n
		}
		v.shift(y, *v.MarginBottom, n)
		v.moveTo(0, y)
	case 'S':
		v.scroll(n)
	case 'T':
		v.scroll(-n)
	case 'b':
		if v.last != "" {
			_, _, width, _ := uni.NextCluster(v.last, -1)
			for range n {
				v.printCluster(v.last, min(width, 2))
			}
		}
	case 'm':
		v.selectGraphics(params)
	case 'r':
		top, bottom := n-1, args.At(1, v.H)-1
		if bottom < 0 {
			bottom = v.H - 1
		}
		if bottom = min(bottom, v.H-1); top < bottom {
			*v.MarginTop, *v.MarginBottom = top, bottom
			v.moveTo(0, 0)
		}
	case 's':
		v.saved = v.cursor()
	case 'u':
		v.restore(v.saved)
	}
}

func (v *Machine) eraseDisplay(part int) {
	from, to := 0, v.H
	switch part {
	case 0:
		v.erase(v.Cursor.Y, v.Cursor.X, v.W)
		from = v.Cursor.Y + 1
	case 1:
		v.erase(v.Cursor.Y, 0, v.Cursor.X+1)
		to = v.Cursor.Y
	case 2:
	case 3:
		*v.History, v.past = nil, nil
		return
	default:
		return
	}
	for y := from; y < to; y++ {
		v.erase(y, 0, v.W)
	}
}

// shiftCells shifts cells from the cursor to the end of the row left by n columns (or right if n is negative).
func (v *Machine) shiftCells(n int) {
	x, y := v.Cursor.X, v.Cursor.Y
	v.split(x, y)
	v.split(x+max(n, 0), y)
	row := append([]graphics.Cell(nil), v.Cells[y*v.W:(y+1)*v.W]...)
	for to := x; to < v.W; to++ {
		cell := v.erased()
		if from := to + n; from >= x && from < v.W {
			cell = row[from]
		}
		if to == v.W-1 && cell.Width == 2 {
			cell = v.erased()
		}
		v.put(to, y, cell)
	}
	*v.WrapPending = false
}

// selectGraphics parses SGR parameters and updates the pen.
func (v *Machine) selectGraphics(params string) {
	list := strings.Split(params, ";")
	for len(list) > 0 {
		param := list[0]
		list = list[1:]
		if code, sub, ok := strings.Cut(param, ":"); ok {
			args := strings.Split(sub, ":")
			switch code {
			case "4":
				v.Pen.Underline = underlineOf(sim.Number(args[0], 1))
			case "38", "48", "58":
				if args[0] == "2" && len(args) > 4 {
					args = append(args[:1], args[2:]...) // Drop optional ITU T.416 color-space ID.
				}
				v.setColor(code, args)
			}
			continue
		}
		switch param {
		case "38", "48", "58":
			list = list[v.setColor(param, list):]
		default:
			v.setAttribute(sim.Number(param, 0))
		}
	}
}

// setAttribute applies a single SGR parameter to the pen.
func (v *Machine) setAttribute(n int) {
	pen := v.Pen
	switch {
	case n == 0:
		*pen = style.Ink{Link: pen.Link} // SGR 0 does not clear OSC 8 hyperlinks.
	case n == 1:
		pen.Attrs |= style.Bold
	case n == 2:
		pen.Attrs |= style.Dim
	case n == 3:
		pen.Attrs |= style.Italic
	case n == 4:
		pen.Underline = style.UnderlineSingle
	case n == 5 || n == 6:
		pen.Attrs |= style.Blink
	case n == 7:
		pen.Attrs |= style.Reverse
	case n == 9:
		pen.Attrs |= style.Strikethrough
	case n == 21:
		pen.Underline = style.UnderlineDouble
	case n == 22:
		pen.Attrs &^= style.Bold | style.Dim
	case n == 23:
		pen.Attrs &^= style.Italic
	case n == 24:
		pen.Underline = style.UnderlineAuto
	case n == 25:
		pen.Attrs &^= style.Blink
	case n == 27:
		pen.Attrs &^= style.Reverse
	case n == 29:
		pen.Attrs &^= style.Strikethrough
	case n >= 30 && n <= 37:
		pen.FG = style.ANSI(uint8(n - 30))
	case n == 39:
		pen.FG = style.NoColor
	case n >= 40 && n <= 47:
		pen.BG = style.ANSI(uint8(n - 40))
	case n == 49:
		pen.BG = style.NoColor
	case n == 59:
		pen.UnderlineColor = style.NoColor
	case n >= 90 && n <= 97:
		pen.FG = style.ANSI(uint8(n - 90 + 8))
	case n >= 100 && n <= 107:
		pen.BG = style.ANSI(uint8(n - 100 + 8))
	}
}

// setColor applies an extended SGR color (38, 48, or 58) from args and returns the number of arguments consumed.
func (v *Machine) setColor(code string, args []string) int {
	var c style.Color
	var used int
	switch {
	case len(args) >= 2 && args[0] == "5":
		c, used = style.ANSI(channel(args[1])), 2
	case len(args) >= 4 && args[0] == "2":
		c, used = style.RGB(channel(args[1]), channel(args[2]), channel(args[3])), 4
	default:
		return len(args)
	}
	switch code {
	case "38":
		v.Pen.FG = c
	case "48":
		v.Pen.BG = c
	case "58":
		v.Pen.UnderlineColor = c
	}
	return used
}

func channel(param string) uint8 {
	return uint8(min(sim.Number(param, 0), 255))
}

// underlineOf maps an SGR 4 sub-parameter to a [style.Underline] style.
func underlineOf(n int) style.Underline {
	switch n {
	case 1:
		return style.UnderlineSingle
	case 2:
		return style.UnderlineDouble
	case 3:
		return style.UnderlineCurly
	case 4:
		return style.UnderlineDotted
	case 5:
		return style.UnderlineDashed
	}
	return style.UnderlineAuto
}
