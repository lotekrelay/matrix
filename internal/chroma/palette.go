package chroma

// systemColors holds the default xterm RGB values for the 16 ANSI system colors.
// Terminals may override these, so they are used only as estimates for color math.
var systemColors = [16][3]uint8{
	{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0},
	{0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
	{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
	{92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
}

// cubeSteps holds the six sRGB channel levels of the 6x6x6 xterm color cube.
var cubeSteps = [6]uint8{0, 95, 135, 175, 215, 255}

// Starting indices of the 6x6x6 color cube and 24-step grayscale ramp in the 256-color palette.
const (
	paletteCube = 16
	paletteGrey = 232
)

// paletteRGB returns the sRGB channels for an xterm 256-color palette index.
func paletteRGB(index uint8) (r, g, b uint8) {
	switch {
	case index < paletteCube:
		c := systemColors[index]
		return c[0], c[1], c[2]
	case index >= paletteGrey:
		v := 8 + 10*(index-paletteGrey)
		return v, v, v
	}
	i := index - paletteCube
	return cubeSteps[i/36], cubeSteps[i/6%6], cubeSteps[i%6]
}
