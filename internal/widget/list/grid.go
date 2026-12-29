package list

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// leastColumn is the minimum content width in cells reserved for each column.
const leastColumn = 4

// noMark reserves a 1-cell left gutter with no visible border.
var noMark = style.Border{Frame: style.FrameHidden, Sides: style.Left}

// lines holds box-drawing glyphs for table separators and frame junctions.
type lines struct {
	across, down             string
	cross                    string
	top, bottom, left, right string // Junction glyphs for the outer frame; empty when incompatible.
}

// linesOf returns the separator glyphs matching frame, or the zero value for frameless styles.
func linesOf(frame style.Frame) lines {
	single := lines{"─", "│", "┼", "┬", "┴", "├", "┤"}
	switch frame {
	case "", style.FrameNone, style.FrameHidden:
		return lines{}
	case style.FrameRounded, style.FrameSingle:
		return single
	case style.FrameDashed:
		single.across, single.down = "┄", "┆"
		return single
	case style.FrameDouble:
		return lines{"═", "║", "╬", "╦", "╩", "╠", "╣"}
	case style.FrameHeavy:
		return lines{"━", "┃", "╋", "┳", "┻", "┣", "┫"}
	case style.FrameASCII:
		return lines{"-", "|", "+", "+", "+", "+", "+"}
	case style.FrameMarkdown:
		return lines{"-", "|", "|", "-", "-", "|", "|"}
	}
	single.top, single.bottom, single.left, single.right = "", "", "", ""
	return single
}

// frame builds a [style.Frame] using l's horizontal and vertical line glyphs.
func (l *lines) frame() style.Frame {
	return style.Frame(l.across + l.across + l.across + l.down + l.down + l.across + l.across + l.across)
}

// grid defines the shared column tracks and border chrome for a table. Each row
// renders as its own grid with identical tracks; every column reserves a 1-cell
// left gutter for a vertical rule or selection marker.
type grid struct {
	lines
	color  style.Color // Separator line color.
	space  int         // Trailing padding cells per column.
	tracks []style.Dimension
}

func gridOf(th *style.Theme, border *style.Border) *grid {
	g := &grid{lines: linesOf(border.Frame), color: th.Border, space: widget.Spaced(th, 0, 1, 2)}
	if border.Color != style.NoColor {
		g.color = border.Color
	}
	if g.lines != (lines{}) {
		g.space = 1 // Keep 1 cell of padding around borders regardless of density.
	}
	return g
}

// before returns the leading padding cells between a column's left rule and its content.
func (g *grid) before(column int) int {
	if column > 0 && g.lines != (lines{}) {
		return g.space
	}
	return 0
}

// add appends a column track sized for content width plus gutter and padding.
func (g *grid) add(width style.Dimension, last bool) {
	extra := 1 + g.before(len(g.tracks)) + g.space
	if width == style.Auto {
		width = style.Fr(1)
	}
	switch d := pack.UnpackDim(int64(width)); {
	case d.Kind == pack.DimFr:
		width = style.MinMax(style.Cells(leastColumn+extra), width)
	case d.Kind == pack.DimLength && d.Percent == 0:
		width = style.MinMax(style.Cells(min(d.Cells, leastColumn)+extra), style.Cells(d.Cells+extra))
	}
	g.tracks = append(g.tracks, width)
}

// style returns the grid layout style shared by table rows and headers.
func (g *grid) style() style.Style {
	return style.Style{Display: style.DisplayGrid, GridTemplateColumns: g.tracks}
}

// cell returns the style for a cell in column with mark as its left border.
func (g *grid) cell(column int, align style.Align, mark style.Border) style.Style {
	look := style.Style{
		Border:   mark,
		Padding:  style.Edges{Left: style.Cells(g.before(column)), Right: style.Cells(g.space)},
		Overflow: style.OverflowHidden, MinWidth: style.Zero, TextAlign: align,
	}
	if align == style.Center || align == style.End {
		look.AlignItems = align
	}
	return look
}

// over renders a pointer-transparent overlay aligned to column boundaries,
// drawing vertical rules (or glyph when non-empty) before every column after the first.
func (g *grid) over(at style.Style, glyph string, color style.Color) element.Node {
	marks := make([]element.Node, len(g.tracks))
	for i := range marks {
		p, mark := widget.Props{Style: style.Style{MinWidth: style.Zero}}, element.Node(nil)
		switch {
		case i == 0:
		case glyph != "":
			mark = widget.Fixed(glyph, style.Ink{FG: color})
		default:
			p.Border = style.Border{Frame: g.frame(), Sides: style.Left, Color: color}
		}
		marks[i] = widget.Host("Line", p, mark)
	}
	return widget.Host("Lines", widget.Props{Style: style.Merge(g.style(), overlay, at)}, marks...)
}

// overlay positions table chrome above cells without intercepting pointer events.
var overlay = style.Style{
	Position: style.PositionAbsolute, PointerEvents: style.PointerNone, Ornament: style.On, ZIndex: 1,
}

// rule renders the horizontal divider separating the header from body rows.
func (g *grid) rule() element.Node {
	return widget.Host("Rule", widget.Props{Style: style.Style{
		Height: 1, FlexShrink: style.Off, Ornament: style.On,
		Border: style.Border{Frame: g.frame(), Sides: style.Top, Color: g.color},
	}})
}

// around wraps v with column rule overlays and frame junction glyphs so vertical
// lines extend through the outer border and across empty space below the rows.
func (g *grid) around(c *state.Ctx, v *pane) element.Node {
	outer, inner := widget.SplitOuter(v.Style)
	inner.FlexGrow = 1
	small, ok := inner.Height.Resolve(0)
	if large, _ := inner.Height.Resolve(1000); ok && small != large {
		outer.Height, inner.Height = inner.Height, style.Auto // Move percentage heights to the outer wrapper.
	}
	v.Style = inner

	border, pad := v.Border, v.Padding
	edge := func(side style.Side) int { // Border thickness (0 or 1) on side.
		if border.Sides == 0 || border.Sides.Has(side) {
			return 1
		}
		return 0
	}
	open := func(side style.Side, pad style.Dimension) bool { // True when inner lines flush-meet the outer border.
		return edge(side) > 0 && (pad == style.Auto || pad == style.Zero)
	}
	head := edge(style.Top)
	if v.filter.Show {
		head++
	}
	columns := style.Style{
		Left:  style.Cells(edge(style.Left)) + pad.Left,
		Right: style.Cells(edge(style.Right)+1) + pad.Right, // Reserve 1 cell for the scrollbar.
	}
	at := func(top, bottom style.Dimension) style.Style {
		place := columns
		place.Top, place.Bottom = top, bottom
		return place
	}
	headTop, ruleTop := style.Cells(head)+pad.Top, style.Cells(head+1)+pad.Top

	body, cross := at(headTop, style.Cells(edge(style.Bottom))), g.cross
	if v.rows == 0 {
		body, cross = at(headTop, style.Auto), g.bottom
		body.Height = 1
	}
	inside := []element.Node{v.render(c), g.over(body, "", g.color)}
	if cross != "" {
		inside = append(inside, g.over(at(ruleTop, style.Auto), cross, g.color))
	}
	ends := func(color style.Color) (all []element.Node) {
		end := func(glyphs string, place style.Style) {
			place.Top = ruleTop
			all = append(all, widget.Host("Line", widget.Props{Style: style.Merge(overlay, place)},
				widget.Fixed(glyphs, style.Ink{FG: color})))
		}
		if g.top != "" && !v.filter.Show && border.Title == "" && open(style.Top, pad.Top) {
			all = append(all, g.over(at(style.Zero, style.Auto), g.top, color))
		}
		if g.bottom != "" && v.rows > 0 && open(style.Bottom, pad.Bottom) {
			all = append(all, g.over(at(style.Auto, style.Zero), g.bottom, color))
		}
		if g.left != "" && open(style.Left, pad.Left) {
			end(g.left, style.Style{Left: style.Zero})
		}
		if g.right != "" && open(style.Right, pad.Right) {
			end(g.right, style.Style{Right: style.Zero})
		}
		return all
	}
	// Extend the header divider across the scrollbar gutter.
	gutter := widget.Host("Line", widget.Props{Style: style.Merge(overlay, style.Style{
		Top: ruleTop, Right: style.Cells(edge(style.Right)) + pad.Right,
	})}, widget.Fixed(g.across, style.Ink{FG: g.color}))
	return widget.Host("Table", widget.Props{Style: outer}, append(inside, gutter,
		widget.Render("Edges", "", renderEdges, edges{host: v.mem.host, color: border.Color, at: ends}))...)
}

// edges renders frame junction glyphs, updating their color when the table focus state changes.
type edges struct {
	host  *state.RefObject[*element.Host]
	color style.Color // Explicit border color override, or style.NoColor to follow theme focus state.
	at    func(color style.Color) []element.Node
}

func renderEdges(c *state.Ctx, e edges) element.Node {
	color := e.color
	if color == style.NoColor {
		th := widget.UseTheme(c)
		color = th.Border
		if state.Use(c, state.Select(element.WatchState(e.host), isFocused)) {
			color = th.BorderFocused
		}
	}
	return element.Fragment(e.at(color)...)
}

func isFocused(s style.State) bool { return s.Has(style.FocusVisible) }
