// Package draw implements the drawing components exposed by package component:
// [Canvas], [Image], [Shader], and [Plot].
//
// Each component emits a [dom.Drawing] node whose callback receives a cell
// buffer or pixel framebuffer at the node's final laid-out size. Because
// painting runs after layout, components do not need their final size during
// render, and painted output is reused until its Revision changes. Other
// internal widgets also use [Image] to display images.
//
// [Plot] stores its data in an indexed series that queries range extrema
// without scanning every value. In Text Mode, a single drawing renders the
// line, axis, and cursor together. When the line is drawn as pixels (such as in
// Pixel Mode), the axis and cursor render as separate elements beside and over
// the line so moving the cursor does not redraw the pixel buffer.
package draw
