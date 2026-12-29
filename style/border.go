package style

// Border configures a box-drawing border around an element.
//
// Inner half-block cells (such as [FramePad]) adopt the element's fill color unless a border color is explicitly set,
// allowing backgrounds to terminate half a cell inward.
type Border struct {
	Frame          Frame    // Box-drawing characters; empty disables the border.
	Sides          Side     // Sides to draw; zero draws all four sides.
	Color          Color    // Border line color; zero uses the theme default.
	Colors         [4]Color // Per-side color overrides in top, right, bottom, left order.
	Gradient       []Color  // Colors interpolated clockwise from the top-left corner, overriding Color.
	GradientOffset int      // Clockwise cell offset applied to Gradient.
	Title          string   // Title text embedded in the top border.
	TitleAlign     Align    // Horizontal alignment of Title along the top border.

	// TitleInset sets the gap in cells between Title and its aligned border edge. When unset, it defaults to the
	// corresponding side's padding so Title aligns with the content column.
	TitleInset Dimension
}

// Frame defines the eight runes used to draw a box border (or tree branches), ordered top-left to bottom-right, for
// example Frame("+-+||+-+").
type Frame string

// Built-in border frames.
const (
	FrameNone           Frame = "none"     // Explicitly removes a border inherited from another style.
	FrameRounded        Frame = "╭─╮││╰─╯" // Single line with rounded corners.
	FrameSingle         Frame = "┌─┐││└─┘" // Single line.
	FrameDouble         Frame = "╔═╗║║╚═╝" // Double line.
	FrameHeavy          Frame = "┏━┓┃┃┗━┛" // Heavy line.
	FrameDashed         Frame = "┌┄┐┆┆└┄┘" // Dashed line.
	FrameHalfBlock      Frame = "▛▀▜▌▐▙▄▟" // Outer half-block frame.
	FrameInnerHalfBlock Frame = "▗▄▖▐▌▝▀▘" // Inner half-block frame.
	FrameBar            Frame = "▁▁▁▎▕▔▔▔" // Bars flush with a filled background.
	FrameHairline       Frame = "▁▁▁▏▕▔▔▔" // Hairlines flush with a filled background.
	FramePad            Frame = "▄▄▄  ▀▀▀" // Invisible border that insets a filled background by half a row.
	FrameHidden         Frame = "        " // Blank cells that reserve border space without drawing lines.
	FrameASCII          Frame = "+-+||+-+" // Plain ASCII characters.
	FrameMarkdown       Frame = "|-||||-|" // Markdown table border characters.
)
