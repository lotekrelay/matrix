package chroma

// systemColors are the 16 colors of a terminal's own as xterm has them. Most terminals let the user change them, so
// they are only what color math goes by.
var systemColors = [16][3]uint8{
	{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0},
	{0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
	{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0},
	{92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
}

// cubeSteps are the levels of a channel in the color cube of the palette.
var cubeSteps = [6]uint8{0, 95, 135, 175, 215, 255}

// Where the parts of the palette begin after the system colors.
const (
	paletteCube = 16
	paletteGrey = 232
)

// paletteRGB returns the sRGB channels of the palette entry at index.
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
