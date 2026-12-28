// Package vt is a terminal emulator, and compares screens.
package vt

import (
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// Screen is where a [Machine] keeps what a terminal shows. All of it has to be set, and can be read at any time.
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

// Machine reads output and does to a [Screen] what a terminal does.
type Machine struct {
	Screen
	partial   string            // Start of an escape sequence that the next Feed goes on with.
	last      string            // Grapheme that was printed last, for REP.
	noWrap    bool              // Whether characters pile up in the last column.
	alt       bool              // Whether the alternate screen is on.
	main      []graphics.Cell   // The main screen while the alternate one is on.
	saved     cursorState       // What DECSC has saved.
	savedMain cursorState       // The cursor of the main screen while the alternate one is on.
	past      [][]graphics.Cell // Cells of the last lines in History, which a larger size can bring back.
	damage    style.Rect
}

// New returns a machine for screen, which it makes a blank one of the given size.
func New(size style.Size, screen Screen) *Machine {
	size = atLeastOneCell(size)
	*screen.Buffer = *graphics.NewBuffer(size)
	*screen.CursorVisible, *screen.CursorShape = true, -1
	*screen.MarginBottom = size.H - 1
	return &Machine{Screen: screen}
}

// Feed has v show raw.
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

// TypeLine has v show a line that a shell has written before.
func (v *Machine) TypeLine(s string) {
	v.Feed(s + "\r\n")
}

// Resize gives v another size.
func (v *Machine) Resize(size style.Size) {
	size = atLeastOneCell(size)
	cursor := v.Cursor
	if v.alt {
		// Only the main screen has a history to keep rows in.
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

// Damage returns the smallest box around everything that has changed since the last call.
func (v *Machine) Damage() style.Rect {
	damage := v.damage
	v.damage = style.Rect{}
	return damage
}

// cursorState is what DECSC saves.
type cursorState struct {
	at          style.Point
	wrapPending bool
	pen         style.Ink
}

func atLeastOneCell(size style.Size) style.Size {
	return style.Size{W: max(size.W, 1), H: max(size.H, 1)}
}

// put sets one cell, and notes whether that has changed it.
func (v *Machine) put(x, y int, cell graphics.Cell) {
	at := &v.Cells[y*v.W+x]
	if *at == cell {
		return
	}
	*at = cell
	v.damage = v.damage.Union(style.Rect{Point: style.Point{X: x, Y: y}, Size: style.Size{W: 1, H: 1}})
}

// split blanks both halves of a wide character that reaches across the left side of column x. Terminals do not agree
// on the background that is left behind. This one leaves none, so that output which counts on it does not pass.
func (v *Machine) split(x, y int) {
	if x > 0 && x < v.W && v.Cells[y*v.W+x-1].Width == 2 {
		v.put(x-1, y, graphics.Cell{})
		v.put(x, y, graphics.Cell{})
	}
}

// erase blanks the cells of row y between two columns in the background of the pen.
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

// shift moves the rows from top to bottom up by n, or down if n is negative.
func (v *Machine) shift(top, bottom, n int) {
	for i := range bottom - top + 1 {
		y := top + i
		if n < 0 {
			y = bottom - i // From the end that the rows move to, so that none is overwritten before it is read.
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

// scroll is [Machine.shift] within the margins. What leaves the top of the main screen goes to the history.
func (v *Machine) scroll(n int) {
	n = min(n, *v.MarginBottom-*v.MarginTop+1)
	if n > 0 && *v.MarginTop == 0 && !v.alt {
		v.keep(v.Cells[:n*v.W])
	}
	v.shift(*v.MarginTop, *v.MarginBottom, n)
}

// keep adds rows as wide as the screen to the history.
func (v *Machine) keep(cells []graphics.Cell) {
	rows := graphics.Buffer{Size: style.Size{W: v.W, H: len(cells) / v.W}, Cells: cells}
	for y := range rows.H {
		*v.History = append(*v.History, rows.Row(y))
		v.past = append(v.past, append([]graphics.Cell(nil), cells[y*v.W:(y+1)*v.W]...))
	}
}

// recall takes the last n lines out of the history, as rows as wide as the screen.
func (v *Machine) recall(n int) []graphics.Cell {
	var cells []graphics.Cell
	for _, row := range v.past[len(v.past)-n:] {
		cells = append(cells, fit(row, style.Size{W: len(row), H: 1}, style.Size{W: v.W, H: 1}, 0)...)
	}
	v.past = v.past[:len(v.past)-n]
	*v.History = (*v.History)[:len(*v.History)-n]
	return cells
}

// fit returns the cells of a screen from row top on, cut off or filled up with blanks to the size to.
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

// moveTo moves the cursor to a cell, or to the closest one on the screen.
func (v *Machine) moveTo(x, y int) {
	*v.Cursor = style.Point{X: min(max(x, 0), v.W-1), Y: min(max(y, 0), v.H-1)}
	*v.WrapPending = false
}

// moveRows moves the cursor down by n rows, or up if n is negative. It does not leave the margins.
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
		text = string([]rune(text)) // Turns every byte that is not a part of a character into U+FFFD.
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

// combine adds a character without a width to the one before the cursor, if the two are one grapheme.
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

// reset undoes everything that changes how output is shown.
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

// setAlt turns the alternate screen on, which is blank then, or off.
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

// setMode turns a private mode on or off.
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

// command does what a control sequence without a prefix and intermediates says.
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

// shiftCells moves what is from the cursor on n cells to the left, or to the right if n is negative.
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

// selectGraphics applies the parameters of an SGR sequence to the pen.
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
					args = append(args[:1], args[2:]...) // Without the color space.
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

// setAttribute applies an SGR parameter that stands on its own.
func (v *Machine) setAttribute(n int) {
	pen := v.Pen
	switch {
	case n == 0:
		*pen = style.Ink{Link: pen.Link} // A link is not a part of SGR.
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

// setColor sets the color that code stands for to the one that args begins with, and returns how many of args it takes.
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

// underlineOf returns the kind of underline that a sub-parameter of SGR 4 asks for.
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
