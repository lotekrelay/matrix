// Package graphics has the surfaces that a component draws on by hand: a [Buffer] of cells for Text Mode, and a
// [Framebuffer] of pixels for Pixel Mode.
//
// A Framebuffer is an [image.NRGBA], and a [style.Color] is a [image/color.Color], so the standard library's image
// packages work on both.
package graphics
