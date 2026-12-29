// Package paint renders a laid-out [dom.Tree] into frame cells, and in Pixel Mode
// into accompanying terminal images.
//
// A [Painter] pairs with one [dom.Tree] and one screen. It retains the previous
// frame's cells and repaints only damaged regions, so [Painter.Paint] runs after
// [dom.Tree.Layout] and before the frame is sent to a screen.Writer. The output
// matches a full repaint. [Print] renders a tree once into a standalone frame for
// non-interactive output.
//
// Nodes render back to front: surface (fill, border, and in Pixel Mode shadow and
// rim), content (text or drawing), and children in [dom.Node.Stacked] order.
// Text Mode surface rendering lives in brush.drawSurface, which operates on
// resolved surface colors independently of DOM nodes.
//
// Under a Pixel Mode theme on an image-capable terminal, brush.drawPicturedSurface
// renders filled surfaces as pixel images, and pixel drawings also emit images.
// Layout and text remain cell-based. Images participate in frame composition
// alongside cells: foreground fills cut or tint underlying images, and dirty
// regions expand so every intersecting image is repainted whole.
//
// All output cell colors are opaque and scheme-resolved. Unpainted cells carry
// [Options.Page], or [style.NoColor] to leave the terminal's default background.
package paint
