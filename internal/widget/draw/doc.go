// Package draw is behind the components of package component that draw: Canvas, Image, Shader and Plot.
//
// Each of them is a node of the kind [dom.Drawing], for which the painter calls a function with the cells or the pixels
// of its final size. So nothing here has to know its size to render, and what is drawn stays until its Revision
// changes. Other components of the kit show an image with [Image].
//
// A [Plot] keeps its values in a series, which finds the extremes of any range of them without looking at them all. In
// Text Mode a single drawing has all of it, with the axis and the cursor. Where the line is made of pixels, these two
// are elements next to it and over it, so that moving the cursor leaves the pixels as they are.
package draw
