package surface

import (
	"image"
	"math"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// iconShare is the fraction of the framebuffer's shorter dimension occupied by an icon.
const iconShare = 0.65

// iconGrid is the width and height of the centered coordinate grid for icon SDFs.
const iconGrid = 16

// Half-stroke widths in iconGrid units for regular and bold icons.
const (
	iconLine     = 0.85
	iconLineBold = 1.02
)

// icons maps built-in icon names (matching package component) to signed distance
// functions on the iconGrid, where negative values lie inside the shape and
// half is the half-stroke width.
var icons = map[string]func(x, y, half float64) float64{
	":plus:": func(x, y, half float64) float64 {
		return min(line(x, y, -4.5, 0, 4.5, 0), line(x, y, 0, -4.5, 0, 4.5)) - half
	},
	":minus:": func(x, y, half float64) float64 {
		return line(x, y, -4.5, 0, 4.5, 0) - half
	},
	":reset:": func(x, y, half float64) float64 {
		circle := arc(x, y, 4.5, -3*math.Pi/4, math.Pi)
		tail := line(x, y, -3.18, -3.18, -4.9, -1.6)
		head := min(line(x, y, -4.9, -4.8, -4.9, -1.6), line(x, y, -4.9, -1.6, -1.7, -1.6))
		return min(circle, tail, head) - half*0.84
	},
	":theme:": func(x, y, half float64) float64 {
		r := math.Hypot(x, y) - 5
		return min(math.Abs(r)-half*0.84, max(r, -x))
	},
	":close:": func(x, y, half float64) float64 {
		return min(line(x, y, -4, -4, 4, 4), line(x, y, -4, 4, 4, -4)) - half
	},
	":check:": func(x, y, half float64) float64 {
		return min(line(x, y, -4.6, 0.4, -1.4, 3.6), line(x, y, -1.4, 3.6, 4.8, -3.4)) - half
	},
	":search:": func(x, y, half float64) float64 {
		return min(math.Abs(math.Hypot(x+1.2, y+1.2)-3.8), line(x, y, 1.5, 1.5, 5.2, 5.2)) - half
	},
	":play:": func(x, y, _ float64) float64 {
		// Right-pointing triangle with rounded corners, extending to x = 4.6.
		slanted := (4.5*x + 7.8*math.Abs(y) - 20.7) / math.Hypot(4.5, 7.8)
		return max(-x-3.2, slanted) - 0.55
	},
	":pause:": func(x, y, _ float64) float64 {
		return line(math.Abs(x), y, 2.5, -4.2, 2.5, 4.2) - 1.25
	},
	":chevron-left:": func(x, y, half float64) float64 {
		return chevron(-x, y, half)
	},
	":chevron-right:": chevron,
	":chevron-up:": func(x, y, half float64) float64 {
		return chevron(-y, x, half)
	},
	":chevron-down:": func(x, y, half float64) float64 {
		return chevron(y, x, half)
	},
}

// DrawIcon composites the named built-in icon (such as ":plus:") centered in fb
// using color c, with heavier strokes when bold is true. It reports false if
// name is not a built-in icon.
func DrawIcon(fb *graphics.Framebuffer, name string, c style.Color, bold bool) bool {
	distance, ok := icons[name]
	if !ok {
		return false
	}
	half := iconLine
	if bold {
		half = iconLineBold
	}
	w, h := float64(fb.Rect.Dx()), float64(fb.Rect.Dy())
	size := min(w, h) * iconShare
	if size <= 1 {
		return true
	}
	scale := size / iconGrid
	cx, cy := float64(fb.Rect.Min.X)+w/2, float64(fb.Rect.Min.Y)+h/2
	reach := math.Ceil(size/2 + 2*scale)
	around := image.Rect(int(cx-reach), int(cy-reach), int(cx+reach)+1, int(cy+reach)+1).Intersect(fb.Rect)
	r, g, b, alpha := channels(c)
	for y := around.Min.Y; y < around.Max.Y; y++ {
		row := fb.Pix[fb.PixOffset(around.Min.X, y):]
		for x := range around.Dx() {
			px := (float64(around.Min.X+x) + 0.5 - cx) / scale
			py := (float64(y) + 0.5 - cy) / scale
			share := unit(0.5-distance(px, py, half)*scale) * alpha
			if share <= 0 {
				continue
			}
			pix := row[x*4:][:4:4]
			under := float64(pix[3]) / 255
			k := ink{
				float64(pix[0]) / 255 * under, float64(pix[1]) / 255 * under, float64(pix[2]) / 255 * under, 1 - under,
			}
			k.over([3]float64{r, g, b}, share)
			k.put(pix, nil)
		}
	}
	return true
}

// chevron returns the signed distance to a right-pointing chevron.
func chevron(x, y, half float64) float64 {
	return line(x, math.Abs(y), 2.2, 0, -2.2, 4.2) - half
}

// line returns the distance from (x, y) to the segment from (ax, ay) to (bx, by).
func line(x, y, ax, ay, bx, by float64) float64 {
	x, y, bx, by = x-ax, y-ay, bx-ax, by-ay
	along := unit((x*bx + y*by) / (bx*bx + by*by))
	return math.Hypot(x-bx*along, y-by*along)
}

// arc returns the distance from (x, y) to the origin-centered circular arc
// of the given radius from angle from to angle to (in radians).
func arc(x, y, radius, from, to float64) float64 {
	angle := math.Atan2(y, x)
	if angle < from {
		angle += 2 * math.Pi
	}
	if angle <= to {
		return math.Abs(math.Hypot(x, y) - radius)
	}
	sin0, cos0 := math.Sincos(from)
	sin1, cos1 := math.Sincos(to)
	return min(math.Hypot(x-radius*cos0, y-radius*sin0), math.Hypot(x-radius*cos1, y-radius*sin1))
}
