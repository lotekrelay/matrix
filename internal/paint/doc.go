// Package paint draws the tree of nodes into the cells of a frame, and in Pixel Mode into
// the images that go with them.
//
// A [Painter] belongs to one [dom.Tree] and one screen. It keeps the cells of the last frame and paints again only what
// has changed since then, so [Painter.Paint] comes after [dom.Tree.Layout] and before the frame goes to a
// screen.Writer. The result is the same as if everything had been painted anew. [Print] paints a tree once, for output
// that nothing is drawn over again.
//
// A node is drawn from the back to the front: its shadow, its surface with the border, its text or drawing, and then
// its children in the order of [dom.Node.Stacked]. All that Text Mode knows about surfaces is in brush.drawSurface. It
// takes a surface with its colors settled, and knows nothing about nodes.
//
// Under a theme in Pixel Mode, brush.drawPicturedSurface takes its place for a surface with a fill of its own, if the
// terminal can show images, and drawings with pixels are images as well. The layout and the text stay the same. Images
// are a part of the frame like the cells: what is painted in front of one cuts it or tints it, and an image is always
// painted as a whole, so the part of the screen to paint again grows until it cuts none.
//
// Every color in the cells is opaque and does not depend on a scheme. A cell on which nothing is painted has the page
// of the [Options], or none, which is the terminal's own background.
package paint
