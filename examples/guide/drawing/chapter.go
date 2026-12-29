// Package drawing is the chapter "Drawing" of the guide: canvases, images, shaders and plots.
package drawing

import (
	"embed"

	"github.com/lotekrelay/matrix/examples/guide/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter is the table of contents.
var Chapter = guide.Chapter{
	Title:   "Drawing",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "canvas", Title: "Canvas in cells",
			Prose: []string{
				"`component.Canvas` is an element to draw on by hand. `Cells` gets a `graphics.Buffer`, which is a grid " +
					"of cells: `Write` puts text into it, `Fill` a cell everywhere in a rectangle, and `Border` a frame " +
					"along the inside of one.",
				"It draws again for a new size or theme. For anything else `Deps` has to say so: here the level of the " +
					"tank, and the place of the piece.",
				"A canvas takes the focus and events like any other element. Click on the board, or press Tab until it " +
					"has the focus, and use the arrow keys. `Local` is where on the canvas the mouse is.",
			},
			Examples: []guide.Example{
				{Title: "A tank", File: "gauge.go", Preview: Tank()},
				{Title: "A board", File: "board.go", Preview: Board()},
			},
		},
		{
			ID: "canvas-pixels", Title: "Canvas in pixels",
			Prose: []string{
				"`Pixels` gets a `graphics.Framebuffer`, an image to draw on. `Fill` and `Stroke` take a shape: a " +
					"`Line`, a `Rect`, a `Circle` or a `Polygon`. A color with an `Alpha` lets what is below it through.",
				"Text Mode shows the pixels with characters, and `Detail` is what it favors: every color, or finer " +
					"shapes with fewer colors. The second example has the same drawing at each. How many pixels there " +
					"are depends on it, so compute with the size of the framebuffer. At `DetailBalanced` and " +
					"`DetailASCII` they are higher than wide, and a `Circle` comes out narrow.",
				"With both `Cells` and `Pixels`, each mode has a drawing of its own. Start with `Cells`.",
			},
			Examples: []guide.Example{
				{Title: "Shapes", File: "pixels.go", Preview: Hills()},
				{Title: "Detail", File: "details.go", Preview: Details()},
				{Title: "Both modes", File: "bothmodes.go", Preview: Signal()},
			},
		},
		{
			ID: "image", Title: "Image",
			Prose: []string{
				"`component.Image` shows any `image.Image`, such as one that `image.Decode` has read. The ones here are " +
					"made in code.",
				"`Fit` is for a place of another shape: all of the image with space left over, or the place filled, with " +
					"the image cut off or stretched. Without a size the image has its own, and with only a `Height` the " +
					"width that goes with it.",
				"The `Label` describes the image to those who cannot see it. It also shows as long as there is no " +
					"`Source`: turn `Loaded` off in the second example.",
			},
			Examples: []guide.Example{
				{Title: "Fit", File: "fits.go", Preview: Fits()},
				{Title: "Label and detail", File: "imagelabel.go", Preview: Picture()},
			},
		},
		{
			ID: "shader", Title: "Shader",
			Prose: []string{
				"`component.Shader` computes an image point by point. `Sample` returns the color at a point between " +
					"(0, 0) in the top left corner and (1, 1) in the bottom right one.",
				"With `Every` it draws a frame each time that long has passed, and `Sample` gets the time that it has " +
					"been running. Zero draws a single frame, so the second example pauses by it, and goes on from " +
					"where it was. Watch the renders under Behavior.",
				"Under a theme with `style.MotionReduced` a shader stands still. Keep `Sample` quick: it is called for " +
					"every point of every frame.",
			},
			Examples: []guide.Example{
				{Title: "A gradient", File: "gradient.go", Preview: Dawn()},
				{Title: "A plasma", File: "plasma.go", Preview: Plasma()},
			},
		},
		{
			ID: "plot", Title: "Plot",
			Prose: []string{
				"`component.Plot` is a line chart of `Values`, with a cursor to read them by. Move the mouse over it, or " +
					"give it the focus and use the left and right arrow keys, Home and End. Shift goes further at a time.",
				"`math.NaN()` leaves a gap. `Color` is that of the line, which otherwise goes by the `Tone`, and `Fill` " +
					"that of the area below it.",
				"`Selected` is the index under the cursor. The first example binds it and writes the value above the " +
					"plot; the cursor then always shows. The second adds a value four times a second and keeps the last 60.",
			},
			Examples: []guide.Example{
				{Title: "A day", File: "temperatures.go", Preview: Temperatures()},
				{Title: "A growing plot", File: "load.go", Preview: Load()},
			},
		},
	},
}
