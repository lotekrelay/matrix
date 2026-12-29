package style

// Border is a frame of box-drawing characters around an element.
//
// Half cells on the inside of a frame are a part of what the element is filled with, and have its color, unless the
// border is given one. So a background can end half a cell in, as that of [FramePad] does.
type Border struct {
	Frame          Frame    // Characters it is drawn with. An element without one has no border.
	Sides          Side     // Sides that have it; not set, it is all four.
	Color          Color    // Color of the lines; not set, it is the theme's.
	Colors         [4]Color // Colors of the top, right, bottom and left side, where they differ from Color.
	Gradient       []Color  // Colors to run through clockwise from the top left corner, in place of Color.
	GradientOffset int      // Cells to turn the gradient by.
	Title          string   // Text set into the top side.
	TitleAlign     Align    // Where along the top the title is.

	// TitleInset is how many cells the title keeps from the side of the frame that it is aligned to. Not set, that is
	// the padding of the side, so the title starts in the column of what the frame is around.
	TitleInset Dimension
}

// Frame is the eight characters that a box is drawn with, or the branches of a tree. They read from the top left to the
// bottom right, so any eight characters make one: Frame("+-+||+-+").
type Frame string

// Built-in frames.
const (
	FrameNone           Frame = "none"     // No border, over a style that has one.
	FrameRounded        Frame = "╭─╮││╰─╯" // Single line with round corners.
	FrameSingle         Frame = "┌─┐││└─┘" // Single line.
	FrameDouble         Frame = "╔═╗║║╚═╝" // Double line.
	FrameHeavy          Frame = "┏━┓┃┃┗━┛" // Thick line.
	FrameDashed         Frame = "┌┄┐┆┆└┄┘" // Dashed line.
	FrameHalfBlock      Frame = "▛▀▜▌▐▙▄▟" // Half cells on the outside.
	FrameInnerHalfBlock Frame = "▗▄▖▐▌▝▀▘" // Half cells on the inside.
	FrameBar            Frame = "▁▁▁▎▕▔▔▔" // Bars flush with a filled background.
	FrameHairline       Frame = "▁▁▁▏▕▔▔▔" // Hairlines flush with a filled background.
	FramePad            Frame = "▄▄▄  ▀▀▀" // No lines: a filled background that begins and ends half a row in.
	FrameHidden         Frame = "        " // The space of a border with nothing in it.
	FrameASCII          Frame = "+-+||+-+" // Plain ASCII.
	FrameMarkdown       Frame = "|-||||-|" // The lines of a Markdown table.
)
