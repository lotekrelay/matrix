// Package graphics provides custom drawing surfaces: a cell [Buffer] for Text
// Mode and a pixel [Framebuffer] for Pixel Mode.
//
// [Framebuffer] embeds [image.NRGBA] and [style.Color] implements
// [image/color.Color], so standard library image packages operate on them
// directly.
package graphics
