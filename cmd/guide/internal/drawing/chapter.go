// Package drawing defines the Drawing chapter of the guide: canvases, images, shaders, and plots.
package drawing

import (
	"embed"

	"github.com/lotekrelay/matrix/cmd/guide/internal/guide"
)

//go:embed *.go
var sources embed.FS

// Chapter holds the Drawing chapter's pages and embedded example sources.
var Chapter = guide.Chapter{
	Title:   "Drawing",
	Sources: sources,
	Pages: []guide.Page{
		{
			ID: "canvas", Title: "Cell canvas",
			Prose: []string{
				"`component.Canvas` lets you draw custom graphics directly. `Cells` receives a `graphics.Buffer` cell " +
					"grid: `Write` draws text, `Fill` fills a rectangle with a cell, and `Border` draws a frame along " +
					"the inside edge of a rectangle.",
				"A canvas redraws automatically when its size or theme changes. For any other inputs, pass them in " +
					"`Deps` so it knows when to redraw (here, the tank level and the piece position).",
				"Canvases support focus and input events like any other element. Click the board, or press Tab to " +
					"focus it and move the piece with the arrow keys. `Local` gives the mouse coordinates relative to " +
					"the canvas.",
			},
			Examples: []guide.Example{
				{Title: "Tank", File: "canvas.go", Symbols: []string{"Tank"}, Preview: Tank()},
				{Title: "Board", File: "canvas.go", Symbols: []string{"Board"}, Preview: Board()},
			},
		},
		{
			ID: "canvas-pixels", Title: "Pixel canvas",
			Prose: []string{
				"`Pixels` receives a `graphics.Framebuffer` for pixel-level drawing. `Fill` and `Stroke` draw shapes " +
					"such as `Line`, `Rect`, `Circle`, and `Polygon`. A color with `Alpha` blends over shapes drawn " +
					"beneath it.",
				"In Text Mode, pixels are rendered with characters, and `Detail` chooses the tradeoff between full " +
					"color and finer shapes with fewer colors. The second example renders the same drawing at each " +
					"setting. Because the framebuffer dimensions depend on `Detail`, compute coordinates from the " +
					"framebuffer size. At `DetailBalanced` and `DetailASCII`, pixels are taller than they are wide, " +
					"making a `Circle` appear narrow.",
				"Supplying both `Cells` and `Pixels` gives each rendering mode its own drawing routine. Start with `Cells`.",
			},
			Examples: []guide.Example{
				{Title: "Shapes", File: "canvas_pixels.go", Symbols: []string{"Hills"}, Preview: Hills()},
				{Title: "Detail", File: "canvas_pixels.go", Symbols: []string{"Details"}, Preview: Details()},
				{Title: "Both modes", File: "canvas_pixels.go", Symbols: []string{"Signal"}, Preview: Signal()},
			},
		},
		{
			ID: "image", Title: "Image",
			Prose: []string{
				"`component.Image` displays any standard `image.Image`, such as one read with `image.Decode`. The " +
					"examples below generate their images in code.",
				"`Fit` controls how an image fits a container with a different aspect ratio: contain the whole image " +
					"with letterboxing, fill the box by cropping, or stretch to fill. If you omit dimensions, the image " +
					"uses its intrinsic size; if you set only `Height`, the width scales proportionally.",
				"`Label` provides an accessible description of the image and also renders as a placeholder when " +
					"`Source` is nil: uncheck `Loaded` in the second example.",
			},
			Examples: []guide.Example{
				{Title: "Fit", File: "image.go", Symbols: []string{"Fits"}, Preview: Fits()},
				{Title: "Label and detail", File: "image.go", Symbols: []string{"Picture"}, Preview: Picture()},
			},
		},
		{
			ID: "shader", Title: "Shader",
			Prose: []string{
				"`component.Shader` generates an image pixel by pixel. `Sample` returns the color for each " +
					"normalized point from (0, 0) at the top-left corner to (1, 1) at the bottom-right corner.",
				"Set `Every` to animate at a fixed frame interval; `Sample` receives the elapsed running time. A " +
					"zero interval renders a single frame, so the second example pauses by setting `Every` to zero and " +
					"resumes where it left off. Watch the renders under Behavior.",
				"Under a theme with `style.MotionReduced`, animated shaders stay still. Keep `Sample` fast because " +
					"it runs for every pixel of every frame.",
			},
			Examples: []guide.Example{
				{Title: "Gradient", File: "shader.go", Symbols: []string{"Dawn"}, Preview: Dawn()},
				{Title: "Plasma", File: "shader.go", Symbols: []string{"Plasma"}, Preview: Plasma()},
			},
		},
		{
			ID: "plot", Title: "Plot",
			Prose: []string{
				"`component.Plot` draws a line chart from `Values` with a cursor for inspecting individual points. " +
					"Hover over the chart, or focus it and navigate with the left and right arrow keys, Home, and End; " +
					"hold Shift to move in larger steps.",
				"`math.NaN()` leaves a gap in the series. `Color` sets the line color (defaulting to the `Tone` " +
					"color), and `Fill` shades the area beneath the line.",
				"`Selected` binds the index under the cursor. The first example binds it to display the active value " +
					"above the plot, keeping the cursor always visible. The second appends a value four times per second " +
					"and retains the last 60 samples.",
			},
			Examples: []guide.Example{
				{Title: "Daily temperatures", File: "plot.go", Symbols: []string{"Temperatures"}, Preview: Temperatures()},
				{Title: "Live plot", File: "plot.go", Symbols: []string{"Load"}, Preview: Load()},
			},
		},
	},
}
